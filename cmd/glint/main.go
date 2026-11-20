package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"glint/internal/domain"
	"glint/internal/preview"
	"glint/internal/profilelock"
	"glint/internal/settings"
	"glint/internal/workflow"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type appWindow struct {
	model           *preview.Model
	settings        *mygo.Window
	translate       *mygo.Window
	ocrResult       *mygo.Window
	tray            *mygo.Tray
	profile         string
	runtime         *runtimeServices
	workflow        *workflow.Coordinator
	settingsManager *settings.Manager
	settingsCancel  func()

	shutdownMu       sync.Mutex
	shutdownStarted  bool
	shutdownComplete bool
	shutdownPrepare  sync.Once
	shutdownWait     sync.Once
	shutdownFinish   sync.Once
	runOnMain        func(func())
	quitApplication  func()

	shortcutChords  []string
	shortcutCapture bool
	menuInput       *mygo.MenuItem
	menuSelection   *mygo.MenuItem
	menuScreenshot  *mygo.MenuItem
	menuOCR         *mygo.MenuItem
	trayInput       *mygo.MenuItem
	traySelection   *mygo.MenuItem
	trayScreenshot  *mygo.MenuItem
	trayOCR         *mygo.MenuItem

	resizeMu          sync.Mutex
	resizeAnimator    *preview.WindowHeightAnimator
	resizeRunning     bool
	resizeStop        chan struct{}
	resizeHeight      int
	resizeFrameHeight int
	resizeOrigin      windowResizeOrigin
}

type windowResizeOrigin struct {
	x, y int
	set  bool
}

func (o *windowResizeOrigin) Apply(bounds mygo.Rectangle, width, height int) mygo.Rectangle {
	if !o.set {
		o.x, o.y, o.set = bounds.X, bounds.Y, true
	}
	return mygo.Rectangle{X: o.x, Y: o.y, Width: width, Height: height}
}

func (o *windowResizeOrigin) Reset() {
	*o = windowResizeOrigin{}
}

func main() {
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
	a := &appWindow{
		model:           preview.NewModel(),
		profile:         profileDir,
		runOnMain:       mygo.RunOnMain,
		quitApplication: mygo.App.Quit,
	}
	if !acquireSingleInstance(mygo.App, a.showSettings) {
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

	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.WhenReady(a.ready)
	mygo.App.OnActivate(func(bool) {
		translateHidden := a.translate == nil || !a.translate.IsVisible()
		ocrResultHidden := a.ocrResult == nil || !a.ocrResult.IsVisible()
		if translateHidden && ocrResultHidden {
			a.showSettings()
		}
	})
	mygo.App.OnDidResignActive(func() {
		if a.translate != nil {
			hideUnpinnedWindow(a.translate, a.model.Pinned)
		}
		if a.ocrResult != nil {
			hideUnpinnedWindow(a.ocrResult, a.model.OCRResultPinned)
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(a.beforeQuit)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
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
		for _, chord := range a.shortcutChords {
			mygo.GlobalShortcut.Unregister(chord)
		}
		a.shortcutChords = nil
		if a.settingsCancel != nil {
			a.settingsCancel()
			a.settingsCancel = nil
		}
	})
}

func (a *appWindow) waitForShutdown() {
	a.shutdownWait.Do(func() {
		if a.workflow != nil {
			a.workflow.Close()
		}
		if a.settingsManager != nil {
			a.settingsManager.Close()
		}
	})
}

func (a *appWindow) finishShutdown() {
	a.shutdownFinish.Do(func() {
		if a.runtime != nil && a.runtime.Close != nil {
			a.runtime.Close()
		}
		if a.tray != nil {
			a.tray.Destroy()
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
		managerOptions.Credentials = runtimeCredentialStore{runtime: runtimeServices}
		managerOptions.Validate = settings.ServiceValidator(runtimeServices.ValidateService)
	}
	a.settingsManager = settings.NewManager(managerOptions)
	a.settingsCancel = a.settingsManager.Subscribe(a.handleSettingsChanged)

	if a.runtime != nil {
		a.runtime.bindSettings(a.settingsManager)
		if a.runtime.Start != nil {
			a.runtime.Start()
		}
		a.workflow = workflow.New(workflow.Config{
			Options:     a.runtime.Options,
			Selection:   a.runtime.Selection,
			Capture:     a.runtime.Capture,
			Translators: a.runtime.Translators,
			Detector:    a.runtime.Detector,
			Output:      a.runtime.Output,
			Emit:        a.handleWorkflowEvent,
		})
	}
	a.model.OnSubmit = a.submitInput
	a.model.OnLayoutResize = a.startTranslationResizeAnimation
	a.model.SetConfig(a.settingsManager.Current())
	a.model.OnSavePreferences = a.settingsManager.SavePreferences
	a.model.OnSaveService = a.settingsManager.SaveService
	a.model.OnDeleteService = a.settingsManager.DeleteService
	a.model.OnLoadServiceSecrets = a.loadServiceSecrets
	a.model.OnValidateService = a.startServiceValidation
	a.model.OnShortcutCapture = a.setShortcutCapture
	a.model.OnShortcutCaptureReady = a.scheduleShortcutCommit

	a.settings = mygo.NewWindow(mygo.WindowOptions{
		Title:                "Glint",
		Width:                preview.SettingsWidth,
		Height:               preview.SettingsHeight,
		UseContentSize:       true,
		MinWidth:             620,
		MinHeight:            440,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 16},
		BackgroundColor:      "#131416",
		Content: ui.View(func(c *ui.Context) {
			if c.Shortcut(ui.Cmd, ui.KeyComma) {
				a.showSettings()
			}
			a.model.SettingsView(c)
		}),
	})
	a.settings.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		a.settings.Hide()
	})

	a.translate = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Glint",
		Width:             preview.TranslationWidth,
		Height:            preview.TranslationHeight,
		UseContentSize:    true,
		Hidden:            true,
		Frameless:         true,
		Panel:             true,
		CornerRadius:      14,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		BackgroundColor:   "#131416",
		Content:           ui.View(a.renderTranslation),
	})
	a.model.OnPinChange = a.translate.SetAlwaysOnTop
	a.translate.OnBlur(func() {
		if !a.model.Pinned {
			a.translate.Hide()
		}
	})
	a.translate.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		a.translate.Hide()
	})

	a.ocrResult = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Glint OCR",
		Width:             preview.OCRResultWidth,
		Height:            preview.OCRResultHeight,
		UseContentSize:    true,
		Hidden:            true,
		Frameless:         true,
		Panel:             true,
		CornerRadius:      14,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		BackgroundColor:   "#131416",
		Content: ui.View(func(c *ui.Context) {
			if c.Shortcut(0, ui.KeyEscape) {
				a.ocrResult.Hide()
			}
			a.model.OCRResultView(c)
		}),
	})
	a.ocrResult.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		a.ocrResult.Hide()
	})
	a.ocrResult.OnBlur(func() {
		hideUnpinnedWindow(a.ocrResult, a.model.OCRResultPinned)
	})
	a.model.OnOCRResultPinChange = a.ocrResult.SetAlwaysOnTop
	a.installMenu()
	a.installTray()
	a.registerShortcuts()

	if os.Getenv("GLINT_PREVIEW") == "translation" {
		a.model.ShowTranslationDemo()
		a.showTranslation()
		return
	}
	a.showSettings()
}

func (a *appWindow) renderTranslation(c *ui.Context) {
	_, height := c.Size()
	a.resizeFrameHeight = int(math.Round(float64(height)))
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		a.translate.Hide()
		a.showSettings()
	}
	if c.Shortcut(0, ui.KeyEscape) {
		if a.workflow != nil {
			a.workflow.Cancel()
		}
		a.translate.Hide()
	}
	a.model.TranslationView(c)
}

func (a *appWindow) installMenu() {
	hotkeys := a.currentConfig().Hotkeys
	input := &mygo.MenuItem{
		Label:       "输入翻译",
		Accelerator: hotkeys.Input,
		Click:       func(*mygo.MenuItem, *mygo.Window) { a.openInputTranslation() },
	}
	selection := &mygo.MenuItem{
		Label:       "划词翻译",
		Accelerator: hotkeys.Selection,
		Click:       func(*mygo.MenuItem, *mygo.Window) { a.openSelectionTranslation() },
	}
	screenshot := &mygo.MenuItem{
		Label:       "截图翻译",
		Accelerator: hotkeys.Screenshot,
		Click:       func(*mygo.MenuItem, *mygo.Window) { a.openScreenshotTranslation() },
	}
	ocr := &mygo.MenuItem{
		Label:       "截图 OCR",
		Accelerator: hotkeys.OCR,
		Click:       func(*mygo.MenuItem, *mygo.Window) { a.openScreenshotOCR() },
	}
	a.menuInput = input
	a.menuSelection = selection
	a.menuScreenshot = screenshot
	a.menuOCR = ocr
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Glint", Submenu: []*mygo.MenuItem{
			{Label: "设置…", Accelerator: "Cmd+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
			input,
			selection,
			screenshot,
			ocr,
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleWindowMenu},
	}))
}

func (a *appWindow) installTray() {
	hotkeys := a.currentConfig().Hotkeys
	input := &mygo.MenuItem{
		Label:       "输入翻译",
		Accelerator: hotkeys.Input,
		Click:       func(*mygo.MenuItem, *mygo.Window) { a.openInputTranslation() },
	}
	selection := &mygo.MenuItem{
		Label:       "划词翻译",
		Accelerator: hotkeys.Selection,
		Click:       func(*mygo.MenuItem, *mygo.Window) { a.openSelectionTranslation() },
	}
	screenshot := &mygo.MenuItem{
		Label:       "截图翻译",
		Accelerator: hotkeys.Screenshot,
		Click:       func(*mygo.MenuItem, *mygo.Window) { a.openScreenshotTranslation() },
	}
	ocr := &mygo.MenuItem{
		Label:       "截图 OCR",
		Accelerator: hotkeys.OCR,
		Click:       func(*mygo.MenuItem, *mygo.Window) { a.openScreenshotOCR() },
	}
	a.trayInput = input
	a.traySelection = selection
	a.trayScreenshot = screenshot
	a.trayOCR = ocr
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "glint",
		Icon:           trayIcon(),
		IconIsTemplate: true,
		ToolTip:        "Glint",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "设置…", Click: func(*mygo.MenuItem, *mygo.Window) { a.showSettings() }},
			input,
			selection,
			screenshot,
			ocr,
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}),
	})
	if err != nil {
		log.Printf("tray: %v", err)
		return
	}
	a.tray = tray
}

func (a *appWindow) registerShortcuts() {
	if a.workflow == nil || a.shortcutCapture {
		return
	}
	cfg := a.currentConfig()
	shortcuts := []struct {
		key   string
		label string
		open  func()
	}{
		{cfg.Hotkeys.Selection, "划词翻译", a.openSelectionTranslation},
		{cfg.Hotkeys.Screenshot, "截图翻译", a.openScreenshotTranslation},
		{cfg.Hotkeys.Input, "输入翻译", a.openInputTranslation},
		{cfg.Hotkeys.OCR, "截图 OCR", a.openScreenshotOCR},
	}
	for _, shortcut := range shortcuts {
		if shortcut.key == "" {
			continue
		}
		shortcut := shortcut
		if err := mygo.GlobalShortcut.Register(shortcut.key, shortcut.open); err != nil {
			log.Printf("%s shortcut (%s): %v", shortcut.label, shortcut.key, err)
			continue
		}
		a.shortcutChords = append(a.shortcutChords, shortcut.key)
	}
}

func (a *appWindow) reloadShortcuts() {
	a.unregisterShortcuts()
	a.registerShortcuts()
}

func (a *appWindow) unregisterShortcuts() {
	for _, chord := range a.shortcutChords {
		mygo.GlobalShortcut.Unregister(chord)
	}
	a.shortcutChords = nil
}

func (a *appWindow) setShortcutCapture(active bool) {
	a.shortcutCapture = active
	if active {
		a.unregisterShortcuts()
		return
	}
	a.reloadShortcuts()
}

func (a *appWindow) scheduleShortcutCommit(readyAt time.Time) {
	delay := time.Until(readyAt)
	if delay < 0 {
		delay = 0
	}
	time.AfterFunc(delay, func() {
		a.settings.Update(func() {
			a.model.FinishShortcutCaptureIfReady(time.Now())
		})
	})
}

func (a *appWindow) refreshShortcutLabels(hotkeys settings.Hotkeys) {
	for _, item := range []struct {
		menu *mygo.MenuItem
		tray *mygo.MenuItem
		key  string
	}{
		{a.menuInput, a.trayInput, hotkeys.Input},
		{a.menuSelection, a.traySelection, hotkeys.Selection},
		{a.menuScreenshot, a.trayScreenshot, hotkeys.Screenshot},
		{a.menuOCR, a.trayOCR, hotkeys.OCR},
	} {
		if item.menu != nil {
			item.menu.SetAccelerator(item.key)
		}
		if item.tray != nil {
			item.tray.SetAccelerator(item.key)
		}
	}
}

func (a *appWindow) showSettings() {
	if a.settings == nil {
		return
	}
	if a.translate != nil {
		a.translate.Hide()
	}
	a.settings.Show()
}

func (a *appWindow) showTranslation() {
	if a.translate == nil {
		return
	}
	if a.settings != nil {
		a.settings.Hide()
	}
	presentTranslation(a.translate, a.model.Pinned)
}

type translationPresenter interface {
	IsVisible() bool
	Center()
	Show()
}

func presentTranslation(w translationPresenter, pinned bool) {
	if !pinned && !w.IsVisible() {
		w.Center()
	}
	w.Show()
}

type hideableWindow interface {
	Hide()
}

func hideUnpinnedWindow(w hideableWindow, pinned bool) {
	if !pinned {
		w.Hide()
	}
}

func (a *appWindow) openInputTranslation() {
	a.model.PrepareInputTranslation()
	a.resetTranslationSize()
	a.showTranslation()
	a.begin(workflow.BeginCommand{Intent: domain.Intent{Action: domain.InputTranslate}})
	a.startTranslationResizeAnimation()
}

func (a *appWindow) openSelectionTranslation() {
	if a.workflow == nil || a.runtime == nil {
		return
	}
	target := strconv.FormatInt(int64(a.runtimeFrontmostPID()), 10)
	a.settings.Hide()
	a.translate.Hide()
	a.model.ShowDemo = false
	a.model.ResetTask()
	a.resetTranslationSize()
	a.begin(workflow.BeginCommand{
		Intent:          domain.Intent{Action: domain.SelectionTranslate},
		SelectionTarget: target,
	})
}

func (a *appWindow) openScreenshotTranslation() {
	a.startScreenshot(domain.ScreenshotTranslate)
}

func (a *appWindow) openScreenshotOCR() {
	a.startScreenshot(domain.ScreenshotOCR)
}

func (a *appWindow) startScreenshot(action domain.Action) {
	if a.workflow == nil {
		return
	}
	a.settings.Hide()
	a.translate.Hide()
	if action == domain.ScreenshotOCR {
		a.model.ClearOCRResult()
		if a.ocrResult != nil {
			a.ocrResult.Hide()
		}
	}
	a.model.ShowDemo = false
	a.model.ResetTask()
	a.resetTranslationSize()
	a.begin(workflow.BeginCommand{Intent: domain.Intent{Action: action}})
}

func (a *appWindow) begin(command workflow.BeginCommand) {
	if a.workflow == nil {
		return
	}
	if command.Intent.Action != domain.ScreenshotOCR {
		command.Intent.Languages = a.model.TranslationLanguages()
	}
	a.workflow.Begin(command)
}

func (a *appWindow) submitInput(text string) {
	a.model.ShowDemo = false
	a.model.ResetTask()
	a.resetTranslationSize()
	a.begin(workflow.BeginCommand{Intent: domain.Intent{Action: domain.InputTranslate, Text: text}})
}

func (a *appWindow) handleWorkflowEvent(event domain.Event) {
	if a.workflow == nil {
		return
	}
	switch event.Kind {
	case "phase", "delta", "service_done", "task_done":
	default:
		return
	}
	a.translate.Update(func() {
		now := time.Now()
		if a.model.Task != nil && a.model.Task.Ref == event.Ref {
			switch event.Kind {
			case "delta":
				if a.model.ApplyDelta(event.ServiceID, event.Delta, event.Attempt, now) {
					a.startTranslationResizeAnimation()
					return
				}
			case "service_done":
				if event.Result != nil && a.model.ApplyServiceResult(*event.Result, now) {
					a.startTranslationResizeAnimation()
					return
				}
			}
		}

		task := event.Task
		if task == nil {
			task = a.workflow.Snapshot()
		}
		if task == nil || task.Ref != event.Ref {
			return
		}
		a.model.SetTask(task, now)
		if task.Action != domain.InputTranslate && task.SourceText != "" && (event.Phase == "translate" || event.Kind == "task_done") {
			a.model.Draft = task.SourceText
		}
		if shouldPresentOCRResult(event.Kind, task) {
			a.showOCRResult(*task.OCR)
		}
		a.startTranslationResizeAnimation()
		if task.Action == domain.SelectionTranslate || task.Action == domain.ScreenshotTranslate {
			if event.Phase == "translate" || event.Kind == "task_done" && len(task.Results) == 0 && task.Error != nil {
				a.showTranslation()
			}
		}
	})
}

func shouldPresentOCRResult(kind string, task *domain.TaskSnapshot) bool {
	return kind == "task_done" &&
		task.Action == domain.ScreenshotOCR &&
		task.State == "succeeded" &&
		task.OCR != nil &&
		len(task.OCR.Image.PNG) > 0
}

func (a *appWindow) showOCRResult(result domain.OCRResult) {
	if a.ocrResult == nil {
		return
	}
	if err := a.model.SetOCRResult(result); err != nil {
		return
	}
	if !a.model.OCRResultPinned && !a.ocrResult.IsVisible() {
		a.ocrResult.Center()
	}
	a.ocrResult.Show()
}

func (a *appWindow) resetTranslationSize() {
	height := a.translationResetHeight(time.Now())
	a.resizeMu.Lock()
	if a.resizeStop != nil {
		close(a.resizeStop)
		a.resizeStop = nil
	}
	a.resizeRunning = false
	a.resizeAnimator = nil
	a.resizeHeight = height
	a.resizeOrigin.Reset()
	a.resizeMu.Unlock()
	if a.translate != nil {
		anchorTranslationSurface(a.translate)
		a.translate.SetContentSize(preview.TranslationWidth, height)
	}
}

func (a *appWindow) translationResetHeight(now time.Time) int {
	if a.model == nil {
		return preview.TranslationHeight
	}
	return a.model.TranslationWindowHeight(now)
}

func (a *appWindow) startTranslationResizeAnimation() {
	a.resizeMu.Lock()
	if a.translate == nil || a.resizeRunning {
		a.resizeMu.Unlock()
		return
	}
	stop := make(chan struct{})
	a.resizeStop = stop
	a.resizeRunning = true
	a.resizeMu.Unlock()
	go a.animateTranslationSize(stop)
}

func (a *appWindow) animateTranslationSize(stop <-chan struct{}) {
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-ticker.C:
			done := false
			mygo.RunOnMain(func() {
				a.resizeMu.Lock()
				if a.resizeStop != stop || a.translate == nil {
					a.resizeMu.Unlock()
					done = true
					return
				}
				bounds := a.translate.ContentBounds()
				if a.resizeFrameHeight > 0 && a.resizeFrameHeight != bounds.Height && a.translate.IsVisible() {
					a.resizeMu.Unlock()
					return
				}
				if a.resizeAnimator == nil {
					a.resizeAnimator = preview.NewWindowHeightAnimator(a.resizeHeight, now)
				}
				target := a.model.TranslationWindowHeight(now)
				a.resizeAnimator.SetTarget(target, now)
				height := min(preview.TranslationMaxHeight, int(math.Round(a.resizeAnimator.Current())))
				resizing := height != a.resizeHeight
				if resizing {
					a.resizeHeight = height
					bounds = a.resizeOrigin.Apply(bounds, preview.TranslationWidth, height)
				}
				done = !a.model.StreamingActive(now) && a.resizeAnimator.Settled()
				if done {
					a.resizeStop = nil
					a.resizeRunning = false
				}
				a.resizeMu.Unlock()
				if resizing {
					anchorTranslationSurface(a.translate)
					a.translate.SetContentBounds(bounds)
				}
			})
			if done {
				return
			}
		}
	}
}

func (a *appWindow) runtimeFrontmostPID() int32 {
	if d, ok := a.runtime.Selection.(interface{ FrontmostPID() int32 }); ok {
		return d.FrontmostPID()
	}
	return 0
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

func (a *appWindow) currentConfig() settings.Config {
	return a.settingsManager.Current()
}

func (a *appWindow) handleSettingsChanged(previous, saved settings.Config) {
	if a.model != nil {
		a.model.SetConfig(saved)
	}
	if previous.Hotkeys != saved.Hotkeys {
		a.refreshShortcutLabels(saved.Hotkeys)
		if !a.shortcutCapture {
			a.reloadShortcuts()
		}
	}
}

func (a *appWindow) loadServiceSecrets(service domain.ServiceInstance) (domain.CredentialValues, error) {
	if a.settingsManager == nil {
		return nil, errors.New("系统凭据服务不可用")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return a.settingsManager.LoadServiceSecrets(ctx, service)
}

func (a *appWindow) startServiceValidation(
	service domain.ServiceInstance,
	secrets domain.CredentialValues,
	token int,
) {
	finish := func(err error) {
		a.settings.Update(func() {
			a.model.FinishServiceValidation(token, err)
		})
	}
	if a.settingsManager == nil {
		finish(errors.New("服务验证不可用"))
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		finish(a.settingsManager.ValidateService(ctx, service, secrets))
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

func trayIcon() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{A: 255}
	line := func(points ...[2]int) {
		for i := 1; i < len(points); i++ {
			drawLine(img, points[i-1], points[i], 2.4, ink)
		}
	}
	line([2]int{3, 27}, [2]int{12, 5}, [2]int{20, 18}, [2]int{27, 8}, [2]int{30, 27})
	line([2]int{20, 18}, [2]int{18, 23}, [2]int{16, 20})

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil
	}
	return out.Bytes()
}

func drawLine(img *image.NRGBA, from, to [2]int, width float32, ink color.NRGBA) {
	dx, dy := to[0]-from[0], to[1]-from[1]
	steps := max(abs(dx), abs(dy)) * 3
	if steps == 0 {
		steps = 1
	}
	radius := int(width)
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		x := int(float32(from[0]) + float32(dx)*t)
		y := int(float32(from[1]) + float32(dy)*t)
		for py := y - radius; py <= y+radius; py++ {
			for px := x - radius; px <= x+radius; px++ {
				if image.Pt(px, py).In(img.Bounds()) {
					img.SetNRGBA(px, py, ink)
				}
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
