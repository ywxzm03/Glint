package main

import (
	"context"
	"errors"
	"flag"
	"image"
	"image/png"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"glint/internal/domain"
	"glint/internal/favorites"
	"glint/internal/i18n"
	"glint/internal/preview"
	"glint/internal/profilelock"
	"glint/internal/providers/translate"
	"glint/internal/settings"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/plugins/updater"
)

type appWindow struct {
	model                  *preview.Model
	host                   *windowHost
	profile                string
	runtime                *runtimeServices
	translation            *translationController
	settingsManager        *settings.Manager
	settingsCancel         func()
	updaterCancel          func()
	updaterInstalledCancel func()
	updateInstalled        atomic.Bool

	shutdownMu       sync.Mutex
	shutdownStarted  bool
	shutdownComplete bool
	shutdownPrepare  sync.Once
	shutdownWait     sync.Once
	shutdownFinish   sync.Once
	runOnMain        func(func())
	quitApplication  func()

	operationsMu      sync.Mutex
	operationsCtx     context.Context
	operationsCancel  context.CancelFunc
	operationsStopped bool
	operations        sync.WaitGroup
	speechCancel      context.CancelFunc
}

func main() {
	configureMemoryTuning()
	renderDir := flag.String("render-preview", "", "write static preview images to this directory")
	flag.Parse()
	if *renderDir != "" {
		if err := writePreviews(*renderDir); err != nil {
			log.Fatal(err)
		}
		return
	}

	profileDir, err := profileDirectory()
	if err != nil {
		log.Printf("profile directory: %v", err)
		return
	}
	mygo.App.SetName("Glint")
	model := preview.NewModel()
	operationsCtx, operationsCancel := context.WithCancel(context.Background())
	defer operationsCancel()
	a := &appWindow{
		model:            model,
		host:             newWindowHost(model),
		profile:          profileDir,
		runOnMain:        mygo.RunOnMain,
		quitApplication:  mygo.App.Quit,
		operationsCtx:    operationsCtx,
		operationsCancel: operationsCancel,
	}
	if !acquireSingleInstance(mygo.App, a.host.showSettings) {
		return
	}
	instanceLock, err := profilelock.Acquire(filepath.Join(profileDir, "app.lock"))
	if err != nil {
		log.Printf("profile lock: %v", err)
		return
	}
	if instanceLock == nil {
		log.Printf("Glint is already running with this profile")
		return
	}
	defer instanceLock.Close()

	configureApplicationChrome()
	mygo.App.SetLanguages(i18n.LangEN, i18n.LangZH)
	mygo.Use(updater.Plugin)
	mygo.App.WhenReady(a.ready)
	mygo.App.OnActivate(func(bool) {
		if a.host.isIdle() {
			if !mygo.App.WasOpenedAtLogin() {
		a.host.showSettings()
	}
		}
	})
	mygo.App.OnDidResignActive(func() {
		a.host.cancelSettingsShortcutCapture()
		a.host.hideUnpinned()
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(a.beforeQuit)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func configureMemoryTuning() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
}

func profileDirectory() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Glint", "profiles", "default"), nil
}

type singleInstanceApplication interface {
	RequestSingleInstanceLock() bool
	OnSecondInstance(func(args []string, workingDir string)) func()
}

func acquireSingleInstance(application singleInstanceApplication, show func()) bool {
	if !application.RequestSingleInstanceLock() {
		return false
	}
	application.OnSecondInstance(func([]string, string) {
		show()
	})
	return true
}

func (a *appWindow) beforeQuit(event *mygo.QuitEvent) {
	if event.SessionEnding {
		a.prepareShutdown()
		a.waitForShutdown()
		a.finishShutdown()
		return
	}
	a.shutdownMu.Lock()
	if a.shutdownComplete {
		a.shutdownMu.Unlock()
		return
	}
	if a.shutdownStarted {
		event.PreventDefault()
		a.shutdownMu.Unlock()
		return
	}
	a.shutdownStarted = true
	a.shutdownMu.Unlock()

	event.PreventDefault()
	a.prepareShutdown()
	go func() {
		a.waitForShutdown()
		a.runOnMain(func() {
			a.finishShutdown()
			a.shutdownMu.Lock()
			a.shutdownComplete = true
			a.shutdownMu.Unlock()
			a.quitApplication()
		})
	}()
}

func (a *appWindow) prepareShutdown() {
	a.shutdownPrepare.Do(func() {
		if a.host != nil {
			a.host.stopInteractions()
		}
		a.operationsMu.Lock()
		a.operationsStopped = true
		if a.operationsCancel != nil {
			a.operationsCancel()
		}
		a.operationsMu.Unlock()
		if a.settingsCancel != nil {
			a.settingsCancel()
			a.settingsCancel = nil
		}
		if a.updaterCancel != nil {
			a.updaterCancel()
			a.updaterCancel = nil
		}
		if a.updaterInstalledCancel != nil {
			a.updaterInstalledCancel()
			a.updaterInstalledCancel = nil
		}
	})
}

func (a *appWindow) waitForShutdown() {
	a.shutdownWait.Do(func() {
		if a.translation != nil {
			a.translation.Close()
		}
		a.operations.Wait()
		if a.settingsManager != nil {
			a.settingsManager.Close()
		}
	})
}

func (a *appWindow) finishShutdown() {
	a.shutdownFinish.Do(func() {
		if a.runtime != nil {
			if err := a.runtime.Lifecycle.Close(); err != nil {
				log.Printf("close platform runtime: %v", err)
			}
		}
		if a.host != nil {
			a.host.closeTray()
		}
		// Reusable windows hide on close. Destroy them before asking MyGo to quit again.
		for _, window := range mygo.Windows() {
			window.Destroy()
		}
	})
}

func (a *appWindow) ready() {
	store, cfg := a.loadSettings()
	runtimeServices, err := newRuntime(a.profile)
	if err != nil {
		log.Printf("platform runtime: %v", err)
	}

	managerOptions := settings.ManagerOptions{
		Store:   store,
		Initial: cfg,
		OnCredentialDelete: func(err error) {
			log.Printf("delete credential: %v", err)
		},
	}
	if runtimeServices != nil {
		a.runtime = runtimeServices
		managerOptions.Credentials = runtimeServices.Credentials
		managerOptions.Validate = runtimeServices.Validator
	}
	a.settingsManager = settings.NewManager(managerOptions)
	a.settingsCancel = a.settingsManager.Subscribe(a.handleSettingsChanged)

	if a.runtime != nil {
		a.runtime.Lifecycle.Start()
		ports := a.runtime.Ports
		ports.Options = queryOptionsFromSettings(a.settingsManager)
		a.translation = newTranslationController(
			a.model,
			a.host,
			a.runtime.SelectionTarget,
			ports,
		)
		a.model.OnOCRTranslate = a.startOCRTranslation
		if a.runtime.Speech != nil {
			a.model.OnSpeak = a.startSpeech
		}
	}
	a.model.SetConfig(a.settingsManager.Current())
	favStore, favs := a.loadFavorites()
	a.model.SetFavorites(favs)
	if favStore != nil {
		a.model.OnAddFavorite = func(item domain.Favorite) ([]domain.Favorite, error) {
			items, err := favStore.Add(item)
			if err != nil {
				log.Printf("add favorite: %v", err)
			}
			return items, err
		}
		a.model.OnDeleteFavorite = func(id string) ([]domain.Favorite, error) {
			items, err := favStore.Delete(id)
			if err != nil {
				log.Printf("delete favorite: %v", err)
			}
			return items, err
		}
	}
	a.model.SetAppVersion(mygo.App.Version())
	a.model.SetUpdateState(a.currentUpdateState())
	a.model.SetLaunchAtLogin(mygo.App.OpenAtLogin())
	a.host.openAtLogin = mygo.App.OpenAtLogin
	a.model.SettingsCommands = preview.SettingsCommands{
		SavePreferences:       a.settingsManager.SavePreferences,
		SaveService:           a.settingsManager.SaveService,
		DeleteService:         a.settingsManager.DeleteService,
		LoadSecrets:           a.startServiceSecrets,
		ValidateService:       a.startServiceValidation,
		FetchModels:           a.startServiceModels,
		SetShortcutEvent:      a.host.setShortcutCapture,
		CommitShortcut:        a.host.scheduleShortcutCommit,
		SetLaunchAtLogin:      mygo.App.SetOpenAtLogin,
		SetAutomaticChecks:    updater.SetAutomaticChecks,
		SetAutomaticDownloads: updater.SetAutomaticDownloads,
		CheckForUpdates:       updater.CheckForUpdates,
		RelaunchForUpdate:     func() { mygo.App.Relaunch() },
	}
	a.host.install(a.translation, func() settings.Hotkeys {
		return a.settingsManager.Current().Hotkeys
	})
	a.updaterCancel = updater.OnChange(a.syncUpdateState)
	a.updaterInstalledCancel = updater.OnInstalled(func() {
		a.updateInstalled.Store(true)
		a.syncUpdateState()
	})

	if os.Getenv("GLINT_PREVIEW") == "translation" {
		a.model.ShowTranslationDemo()
		a.host.showTranslation()
		return
	}
	if !mygo.App.WasOpenedAtLogin() {
		a.host.showSettings()
	}
}

func (a *appWindow) loadSettings() (*settings.Store, settings.Config) {
	if a.profile == "" {
		log.Printf("settings directory: profile is empty")
		return nil, settings.DefaultConfig()
	}
	store, err := settings.OpenStore(a.profile)
	if err != nil {
		log.Printf("open settings: %v", err)
		return nil, settings.DefaultConfig()
	}
	cfg, err := store.Load()
	if err != nil {
		log.Printf("load settings: %v", err)
		cfg = settings.DefaultConfig()
	}
	return store, cfg
}

func (a *appWindow) loadFavorites() (*favorites.Store, []domain.Favorite) {
	if a.profile == "" {
		return nil, nil
	}
	store, err := favorites.OpenStore(a.profile)
	if err != nil {
		log.Printf("open favorites: %v", err)
		return nil, nil
	}
	items, err := store.Load()
	if err != nil {
		log.Printf("load favorites: %v", err)
		return store, nil
	}
	return store, items
}

func (a *appWindow) currentUpdateState() preview.UpdateState {
	return preview.UpdateState{
		AutomaticChecks:    updater.AutomaticChecks(),
		AutomaticDownloads: updater.AutomaticDownloads(),
		LastCheck:          updater.LastCheck(),
		AvailableVersion:   updater.AvailableVersion(),
		Installed:          a.updateInstalled.Load(),
	}
}

func (a *appWindow) syncUpdateState() {
	a.operationsMu.Lock()
	if !a.operationsStopped && a.host != nil {
		state := a.currentUpdateState()
		a.host.updateSettings(func() {
			a.model.SetUpdateState(state)
		})
	}
	a.operationsMu.Unlock()
}

func (a *appWindow) handleSettingsChanged(previous, saved settings.Config) {
	a.host.applySettings(previous, saved)
}

func (a *appWindow) beginOperation(timeout time.Duration) (context.Context, func(), bool) {
	a.operationsMu.Lock()
	defer a.operationsMu.Unlock()
	if a.operationsStopped || a.operationsCtx == nil {
		return nil, nil, false
	}
	a.operations.Add(1)
	var ctx context.Context
	var cancel context.CancelFunc
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(a.operationsCtx, timeout)
	} else {
		ctx, cancel = context.WithCancel(a.operationsCtx)
	}
	return ctx, func() {
		cancel()
		a.operations.Done()
	}, true
}

func (a *appWindow) finishOperation(update func(), release func()) {
	a.operationsMu.Lock()
	if !a.operationsStopped && a.host != nil {
		a.host.updateSettings(update)
	}
	a.operationsMu.Unlock()
	release()
}

func (a *appWindow) startServiceSecrets(service domain.ServiceInstance, token int) {
	ctx, release, ok := a.beginOperation(10 * time.Second)
	if !ok {
		return
	}
	finish := func(values domain.CredentialValues, err error) {
		a.finishOperation(func() {
			a.model.FinishServiceSecrets(token, values, err)
		}, release)
	}
	if a.settingsManager == nil {
		finish(nil, errors.New("系统凭据服务不可用"))
		return
	}
	go func() {
		values, err := a.settingsManager.LoadServiceSecrets(ctx, service)
		finish(values, err)
	}()
}

func (a *appWindow) startServiceValidation(
	service domain.ServiceInstance,
	secrets domain.CredentialValues,
	token int,
) {
	ctx, release, ok := a.beginOperation(30 * time.Second)
	if !ok {
		return
	}
	finish := func(err error) {
		a.finishOperation(func() {
			a.model.FinishServiceValidation(token, err)
		}, release)
	}
	if a.settingsManager == nil {
		finish(errors.New("服务验证不可用"))
		return
	}
	go func() {
		finish(a.settingsManager.ValidateService(ctx, service, secrets))
	}()
}

func (a *appWindow) startServiceModels(
	service domain.ServiceInstance,
	secrets domain.CredentialValues,
	token int,
) {
	ctx, release, ok := a.beginOperation(20 * time.Second)
	if !ok {
		return
	}
	finish := func(models []string, err error) {
		a.finishOperation(func() {
			a.model.FinishServiceModels(token, models, err)
		}, release)
	}
	var client *http.Client
	if a.runtime != nil {
		client = a.runtime.HTTPClient
	}
	var fetchModels func(context.Context) ([]string, error)
	switch service.ProviderID {
	case domain.ProviderOpenAI:
		fetchModels = func(ctx context.Context) ([]string, error) {
			return translate.ListOpenAIModels(
				ctx,
				client,
				service.Options[domain.FieldBaseURL],
				secrets[domain.FieldAPIKey],
			)
		}
	case domain.ProviderSiliconFlow:
		fetchModels = func(ctx context.Context) ([]string, error) {
			return translate.ListSiliconFlowModels(ctx, client, secrets[domain.FieldAPIKey])
		}
	default:
		finish(nil, errors.New("当前服务商不支持获取模型"))
		return
	}
	go func() {
		models, err := fetchModels(ctx)
		finish(models, err)
	}()
}

func writePreviews(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	model := preview.NewModel()
	if err := writePNG(filepath.Join(dir, "settings.png"), model.RenderScaled(preview.ModeSettings, 2)); err != nil {
		return err
	}
	model.Section = preview.SectionServices
	if err := writePNG(filepath.Join(dir, "services.png"), model.RenderScaled(preview.ModeSettings, 2)); err != nil {
		return err
	}
	model.Section = preview.SectionAbout
	if err := writePNG(filepath.Join(dir, "about.png"), model.RenderScaled(preview.ModeSettings, 2)); err != nil {
		return err
	}
	model.ShowTranslationDemo()
	return writePNG(filepath.Join(dir, "translation.png"), model.RenderScaled(preview.ModeTranslation, 2))
}

func writePNG(path string, img image.Image) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, img)
}
