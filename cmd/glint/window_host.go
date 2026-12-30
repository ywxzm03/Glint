package main

import (
	_ "embed"
	"log"
	"math"
	"runtime/debug"
	"sync"
	"time"

	"glint/internal/desktop"
	"glint/internal/domain"
	"glint/internal/globalhotkey"
	"glint/internal/i18n"
	"glint/internal/preview"
	"glint/internal/settings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	settingsMenuShortcut   = "CmdOrCtrl+,"
	shortcutRecoveryDelay  = 500 * time.Millisecond
	defaultTranslationTTL  = 60 * time.Second
	defaultMemoryTrimDelay = 1500 * time.Millisecond
)

//go:embed tray_icon.png
var trayIconPNG []byte

type translationActions interface {
	OpenInput()
	OpenSelection()
	OpenScreenshotTranslation()
	OpenScreenshotOCR()
	Cancel()
}

type windowHost struct {
	model       *preview.Model
	controller  translationActions
	hotkeys     func() settings.Hotkeys
	openAtLogin func() bool
	shortcuts   globalhotkey.Registrar
	runOnMain  func(func())
	installed  bool
	stopping   bool

	settingsWindow            *mygo.Window
	settingsBounds            mygo.Rectangle
	translationWindow         *mygo.Window
	ocrWindow                 *mygo.Window
	ocrWindowReady            bool
	ocrRetainedForTranslation bool
	tray                      *mygo.Tray
	settingsRequested         bool
	themeSource               mygo.ThemeSource
	themeUnsub                func()
	localeSetting             string
	localeSynced              bool
	localeUnsub               func()

	shortcutChords         []string
	shortcutCapture        bool
	shortcutMu             sync.Mutex
	shortcutTimer          *time.Timer
	shortcutSeq            uint64
	shortcutRecoveryDelay  time.Duration
	shortcutReloadTimer    *time.Timer
	shortcutReloadSeq      uint64
	shortcutRecoveryUnsubs []func()
	menuSettings           *mygo.MenuItem
	menuCheckUpdates       *mygo.MenuItem
	menuInput              *mygo.MenuItem
	menuSelection          *mygo.MenuItem
	menuScreenshot         *mygo.MenuItem
	menuOCR                *mygo.MenuItem
	traySettings           *mygo.MenuItem
	trayCheckUpdates       *mygo.MenuItem
	trayInput              *mygo.MenuItem
	traySelection          *mygo.MenuItem
	trayScreenshot         *mygo.MenuItem
	trayOCR                *mygo.MenuItem

	resizeMu          sync.Mutex
	resizeAnimator    *preview.WindowHeightAnimator
	resizeRunning     bool
	resizeStop        chan struct{}
	resizeHeight      int
	resizeFrameHeight int
	resizeOrigin      windowResizeOrigin

	memoryMu             sync.Mutex
	translationIdleTTL   time.Duration
	translationIdleTimer *time.Timer
	translationIdleSeq   uint64
	memoryTrimDelay      time.Duration
	memoryTrimTimer      *time.Timer
	memoryTrimSeq        uint64
	trimMemory           func()
}

var _ translationUI = (*windowHost)(nil)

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

func newWindowHost(model *preview.Model) *windowHost {
	return &windowHost{
		model:      model,
		shortcuts:  globalhotkey.New(),
		runOnMain:  mygo.RunOnMain,
		trimMemory: debug.FreeOSMemory,
	}
}

func (h *windowHost) dispatchMain(fn func()) {
	if h.runOnMain != nil {
		h.runOnMain(fn)
		return
	}
	mygo.RunOnMain(fn)
}

func (h *windowHost) windowButtonsTheme() mygo.ThemeSource {
	if h.model.Dark {
		return mygo.ThemeDark
	}
	return mygo.ThemeLight
}

func (h *windowHost) install(
	controller translationActions,
	hotkeys func() settings.Hotkeys,
) {
	h.controller = controller
	h.hotkeys = hotkeys
	h.installed = true
	h.model.SetTranslationVisible(false)
	h.model.OnLayoutResize = h.startTranslationResizeAnimation
	h.model.OnOpenSettings = h.openSettingsSection
	h.model.SetSystemDark(mygo.Theme.IsDark())
	h.themeUnsub = mygo.Theme.OnUpdated(func() {
		if h.stopping {
			return
		}
		if h.themeSource == mygo.ThemeSystem {
			h.model.SetSystemDark(mygo.Theme.IsDark())
			h.syncWindowAppearance()
		}
	})
	h.localeUnsub = mygo.App.OnLocaleChanged(func(locale string) {
		if h.stopping {
			return
		}
		h.applyResolvedLocale(locale)
	})
	h.syncLanguage()
	h.syncWindowAppearance()
	if usesApplicationMenu() {
		h.installMenu()
	}
	h.installTray()
	h.registerShortcuts()
	h.installShortcutRecovery()
	h.finishSettingsInstallation(h.presentSettings)
}

func (h *windowHost) ensureSettingsWindow() *mygo.Window {
	if h.stopping {
		return nil
	}
	if h.settingsWindow != nil && !h.settingsWindow.IsDestroyed() {
		return h.settingsWindow
	}
	width := preview.SettingsWidth
	height := preview.SettingsHeight
	if h.settingsBounds.Width >= 620 && h.settingsBounds.Height >= 440 {
		width = h.settingsBounds.Width
		height = h.settingsBounds.Height
	}
	settingsOptions := mygo.WindowOptions{
		Title:           "Glint",
		Width:           width,
		Height:          height,
		UseContentSize:  true,
		Hidden:          true,
		MinWidth:        620,
		MinHeight:       440,
		BackgroundColor: preview.WindowBackgroundHex(h.model.Dark),
		Content: ui.View(func() {
			ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
				h.showSettings()
			})
			h.model.SettingsView()
		}),
	}
	applySettingsWindowChrome(&settingsOptions)
	w := mygo.NewWindow(settingsOptions)
	w.SetWindowButtonsTheme(h.windowButtonsTheme())
	w.OnBlur(h.cancelSettingsShortcutCapture)
	w.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		h.destroySettingsWindow(w)
	})
	h.settingsWindow = w
	return w
}

func (h *windowHost) cleanupSettingsBeforeDestroy() {
	h.cancelSettingsShortcutCapture()
	h.stopShortcutCommit()
	if h.shortcutCapture {
		h.setShortcutCapture(false)
	}
}

func (h *windowHost) destroySettingsWindow(w *mygo.Window) {
	if w == nil || h.settingsWindow != w {
		return
	}
	if !w.IsDestroyed() {
		h.settingsBounds = w.ContentBounds()
	}
	h.cleanupSettingsBeforeDestroy()
	h.settingsWindow = nil
	if !w.IsDestroyed() {
		w.Hide()
		h.dispatchMain(func() {
			if !w.IsDestroyed() {
				w.Destroy()
			}
		})
	}
	h.scheduleMemoryTrim()
}

func (h *windowHost) destroyTranslationWindow(w *mygo.Window) {
	if w == nil || h.translationWindow != w {
		return
	}
	h.stopTranslationResize()
	h.cancelTranslationIdleDestroy()
	h.model.SetTranslationVisible(false)
	h.model.OnPinChange = nil
	h.translationWindow = nil
	if !w.IsDestroyed() {
		w.Hide()
		h.dispatchMain(func() {
			if !w.IsDestroyed() {
				w.Destroy()
			}
		})
	}
	h.scheduleMemoryTrim()
}

func (h *windowHost) ensureTranslationWindow() *mygo.Window {
	if h.stopping {
		return nil
	}
	if h.translationWindow != nil && !h.translationWindow.IsDestroyed() {
		return h.translationWindow
	}
	w := mygo.NewWindow(mygo.WindowOptions{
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
		BackgroundColor:   preview.WindowBackgroundHex(h.model.Dark),
		Content:           ui.View(h.renderTranslation),
	})
	w.SetWindowButtonsTheme(h.windowButtonsTheme())
	h.model.OnPinChange = func(pinned bool) {
		if h.translationWindow == w && !w.IsDestroyed() {
			w.SetAlwaysOnTop(pinned)
		}
	}
	if h.model.Pinned {
		w.SetAlwaysOnTop(true)
	}
	w.OnBlur(func() {
		if !h.model.Pinned {
			if h.model.IsScreenshotRecognizing() {
				h.runController(func(controller translationActions) { controller.Cancel() })
			}
			h.hideTranslation()
		}
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		if h.model.IsScreenshotRecognizing() {
			h.runController(func(controller translationActions) { controller.Cancel() })
		}
		h.hideTranslation()
	})
	h.translationWindow = w
	return w
}

func (h *windowHost) createOCRWindow() {
	if h.stopping {
		return
	}
	var w *mygo.Window
	w = mygo.NewWindow(mygo.WindowOptions{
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
		BackgroundColor:   preview.WindowBackgroundHex(h.model.Dark),
		Content: ui.View(func() {
			ui.Shortcut(0, ui.KeyEscape, func() {
				h.dismissOCRWindow(w)
			})
			h.model.OCRResultView()
		}),
	})
	w.SetWindowButtonsTheme(h.windowButtonsTheme())
	if h.model.OCRResultPinned {
		w.SetAlwaysOnTop(true)
	}
	w.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		h.dismissOCRWindow(w)
	})
	w.OnFocus(func() {
		h.ocrRetainedForTranslation = false
	})
	w.OnBlur(func() {
		if !h.model.OCRResultPinned && !h.ocrRetainedForTranslation {
			h.dismissOCRWindow(w)
		}
	})
	h.model.OnOCRResultPinChange = func(pinned bool) {
		if h.ocrWindow == w && !w.IsDestroyed() {
			w.SetAlwaysOnTop(pinned)
		}
	}
	h.ocrWindow = w
	h.ocrWindowReady = false
	w.OnReadyToShow(func() {
		if h.ocrWindow != w || w.IsDestroyed() {
			return
		}
		h.ocrWindowReady = true
		if !h.stopping && h.model.HasOCRResult() {
			h.presentOCRWindow()
		}
	})
}

func (h *windowHost) dismissOCRWindow(w *mygo.Window) {
	if w == nil || h.ocrWindow != w {
		return
	}
	recognizing := h.model.IsOCRRecognizing()
	h.ocrWindow = nil
	h.ocrWindowReady = false
	h.ocrRetainedForTranslation = false
	h.model.OnOCRResultPinChange = nil
	h.model.ClearOCRResult()
	if !w.IsDestroyed() {
		w.Hide()
		h.dispatchMain(func() {
			if !w.IsDestroyed() {
				w.Destroy()
			}
		})
	}
	if recognizing {
		h.runController(func(controller translationActions) { controller.Cancel() })
	}
	h.scheduleMemoryTrim()
}

func (h *windowHost) renderTranslation() {
	c := ui.Current()

	size := c.Size()
	ui.Watch(func() float32 { return size.Get().Height }, func(height, _ float32) {
		h.resizeMu.Lock()
		h.resizeFrameHeight = int(math.Round(float64(height)))
		h.resizeMu.Unlock()
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		h.hideTranslation()
		h.showSettings()
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		h.runController(func(controller translationActions) { controller.Cancel() })
		h.hideTranslation()
	})
	h.model.TranslationView()
}

func (h *windowHost) installMenu() {
	t := i18n.Current()
	items := h.newTranslationMenuItems(h.hotkeys())
	h.menuSettings = &mygo.MenuItem{
		Label:       t.MenuSettings,
		Accelerator: settingsMenuShortcut,
		Click:       func(*mygo.MenuItem, *mygo.Window) { h.showSettings() },
	}
	h.menuCheckUpdates = &mygo.MenuItem{
		Label: t.MenuCheckUpdates,
		Click: func(*mygo.MenuItem, *mygo.Window) { h.checkForUpdates() },
	}
	h.menuInput = items.input
	h.menuSelection = items.selection
	h.menuScreenshot = items.screenshot
	h.menuOCR = items.ocr
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Glint", Submenu: []*mygo.MenuItem{
			h.menuSettings,
			h.menuCheckUpdates,
			mygo.Separator(),
			items.input,
			items.selection,
			items.screenshot,
			items.ocr,
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleWindowMenu},
	}))
}

func (h *windowHost) installTray() {
	t := i18n.Current()
	items := h.newTranslationMenuItems(h.hotkeys())
	h.traySettings = &mygo.MenuItem{
		Label: t.MenuSettings,
		Click: func(*mygo.MenuItem, *mygo.Window) { h.showSettings() },
	}
	h.trayCheckUpdates = &mygo.MenuItem{
		Label: t.MenuCheckUpdates,
		Click: func(*mygo.MenuItem, *mygo.Window) { h.checkForUpdates() },
	}
	h.trayInput = items.input
	h.traySelection = items.selection
	h.trayScreenshot = items.screenshot
	h.trayOCR = items.ocr
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "glint",
		Icon:           trayIcon(),
		IconIsTemplate: true,
		ToolTip:        "Glint",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			h.traySettings,
			h.trayCheckUpdates,
			mygo.Separator(),
			items.input,
			items.selection,
			items.screenshot,
			items.ocr,
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}),
	})
	if err != nil {
		log.Printf("tray: %v", err)
		return
	}
	tray.OnClick(h.showSettings)
	h.tray = tray
}

type translationMenuItems struct {
	input      *mygo.MenuItem
	selection  *mygo.MenuItem
	screenshot *mygo.MenuItem
	ocr        *mygo.MenuItem
}

func (h *windowHost) newTranslationMenuItems(hotkeys settings.Hotkeys) translationMenuItems {
	t := i18n.Current()
	return translationMenuItems{
		input: &mygo.MenuItem{
			Label:       t.MenuInput,
			Accelerator: hotkeys.Input,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				h.runController(func(controller translationActions) { controller.OpenInput() })
			},
		},
		selection: &mygo.MenuItem{
			Label:       t.MenuSelection,
			Accelerator: hotkeys.Selection,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				h.runController(func(controller translationActions) { controller.OpenSelection() })
			},
		},
		screenshot: &mygo.MenuItem{
			Label:       t.MenuScreenshot,
			Accelerator: hotkeys.Screenshot,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				h.runController(func(controller translationActions) {
					controller.OpenScreenshotTranslation()
				})
			},
		},
		ocr: &mygo.MenuItem{
			Label:       t.MenuOCR,
			Accelerator: hotkeys.OCR,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				h.runController(func(controller translationActions) {
					controller.OpenScreenshotOCR()
				})
			},
		},
	}
}

func (h *windowHost) runController(action func(translationActions)) {
	if h.controller != nil {
		action(h.controller)
	}
}

func (h *windowHost) registerShortcuts() {
	if h.controller == nil || h.shortcutCapture || h.stopping {
		return
	}
	hotkeys := h.hotkeys()
	shortcuts := []struct {
		key   string
		label string
		open  func()
	}{
		{hotkeys.Selection, "划词翻译", h.controller.OpenSelection},
		{hotkeys.Screenshot, "截图翻译", h.controller.OpenScreenshotTranslation},
		{hotkeys.Input, "输入翻译", h.controller.OpenInput},
		{hotkeys.OCR, "截图 OCR", h.controller.OpenScreenshotOCR},
	}
	for _, shortcut := range shortcuts {
		if shortcut.key == "" {
			continue
		}
		if err := h.shortcuts.Register(shortcut.key, shortcut.open); err != nil {
			log.Printf("%s shortcut (%s): %v", shortcut.label, shortcut.key, err)
			continue
		}
		h.shortcutChords = append(h.shortcutChords, shortcut.key)
	}
}

func (h *windowHost) reloadShortcuts() {
	h.unregisterShortcuts()
	h.registerShortcuts()
}

func (h *windowHost) unregisterShortcuts() {
	for _, chord := range h.shortcutChords {
		if err := h.shortcuts.Unregister(chord); err != nil {
			log.Printf("shortcut (%s): %v", chord, err)
		}
	}
	h.shortcutChords = nil
}

func (h *windowHost) setShortcutCapture(active bool) {
	h.shortcutCapture = active
	h.stopShortcutRecovery()
	if active {
		h.unregisterShortcuts()
		return
	}
	h.stopShortcutCommit()
	h.reloadShortcuts()
}

func (h *windowHost) installShortcutRecovery() {
	if !reloadsShortcutsOnSessionRecovery() {
		return
	}
	h.shortcutRecoveryUnsubs = []func(){
		mygo.Power.OnResume(h.scheduleShortcutRecovery),
		mygo.Power.OnUnlockScreen(h.scheduleShortcutRecovery),
		mygo.Screen.OnDisplaysChanged(h.scheduleShortcutRecovery),
	}
	h.scheduleShortcutRecovery()
}

func (h *windowHost) scheduleShortcutRecovery() {
	if h.stopping || h.controller == nil {
		return
	}
	delay := h.shortcutRecoveryDelay
	if delay <= 0 {
		delay = shortcutRecoveryDelay
	}
	h.shortcutMu.Lock()
	if h.shortcutReloadTimer != nil {
		h.shortcutReloadTimer.Stop()
	}
	h.shortcutReloadSeq++
	sequence := h.shortcutReloadSeq
	h.shortcutReloadTimer = time.AfterFunc(delay, func() {
		h.shortcutMu.Lock()
		if sequence != h.shortcutReloadSeq {
			h.shortcutMu.Unlock()
			return
		}
		h.shortcutReloadTimer = nil
		h.shortcutMu.Unlock()
		h.dispatchMain(func() {
			if h.stopping || h.shortcutCapture || h.controller == nil {
				return
			}
			h.reloadShortcuts()
		})
	})
	h.shortcutMu.Unlock()
}

func (h *windowHost) stopShortcutRecovery() {
	h.shortcutMu.Lock()
	h.shortcutReloadSeq++
	if h.shortcutReloadTimer != nil {
		h.shortcutReloadTimer.Stop()
		h.shortcutReloadTimer = nil
	}
	h.shortcutMu.Unlock()
}

func (h *windowHost) cancelSettingsShortcutCapture() {
	if h.shortcutCapture {
		h.model.CancelShortcutCapture()

	}
}

func (h *windowHost) scheduleShortcutCommit(readyAt time.Time) {
	delay := time.Until(readyAt)
	if delay < 0 {
		delay = 0
	}
	h.shortcutMu.Lock()
	if h.shortcutTimer != nil {
		h.shortcutTimer.Stop()
	}
	h.shortcutSeq++
	sequence := h.shortcutSeq
	h.shortcutTimer = time.AfterFunc(delay, func() {
		h.shortcutMu.Lock()
		if sequence != h.shortcutSeq {
			h.shortcutMu.Unlock()
			return
		}
		h.shortcutTimer = nil
		h.shortcutMu.Unlock()
		h.updateSettings(func() {
			h.model.FinishShortcutCaptureIfReady(time.Now())
		})
	})
	h.shortcutMu.Unlock()
}

func (h *windowHost) stopShortcutCommit() {
	h.shortcutMu.Lock()
	h.shortcutSeq++
	if h.shortcutTimer != nil {
		h.shortcutTimer.Stop()
		h.shortcutTimer = nil
	}
	h.shortcutMu.Unlock()
}

func (h *windowHost) applySettings(previous, saved settings.Config) {
	h.model.SetConfig(saved)
	if previous.Theme != saved.Theme {
		h.syncWindowAppearance()
	}
	if previous.Language != saved.Language {
		h.syncLanguage()
	}
	if previous.Hotkeys == saved.Hotkeys {
		return
	}
	h.refreshShortcutLabels(saved.Hotkeys)
	if !h.shortcutCapture {
		h.reloadShortcuts()
	}
}

func (h *windowHost) syncLanguage() {
	setting := i18n.NormalizeSetting(h.model.Config.Language)
	if !h.localeSynced || h.localeSetting != setting {
		h.localeSynced = true
		h.localeSetting = setting
		mygo.App.SetLocale(i18n.MyGoLocaleTag(setting))
	}
	h.applyResolvedLocale(mygo.App.Locale())
}

func (h *windowHost) applyResolvedLocale(appLocale string) {
	resolved := i18n.Resolve(h.model.Config.Language, appLocale)
	i18n.SetActive(resolved)
	h.model.SetSystemLocale(appLocale)
	h.refreshMenuLabels()
}

func (h *windowHost) refreshMenuLabels() {
	t := i18n.Current()
	for _, item := range []struct {
		menu  *mygo.MenuItem
		tray  *mygo.MenuItem
		label string
	}{
		{h.menuSettings, h.traySettings, t.MenuSettings},
		{h.menuCheckUpdates, h.trayCheckUpdates, t.MenuCheckUpdates},
		{h.menuInput, h.trayInput, t.MenuInput},
		{h.menuSelection, h.traySelection, t.MenuSelection},
		{h.menuScreenshot, h.trayScreenshot, t.MenuScreenshot},
		{h.menuOCR, h.trayOCR, t.MenuOCR},
	} {
		if item.menu != nil {
			item.menu.SetLabel(item.label)
		}
		if item.tray != nil {
			item.tray.SetLabel(item.label)
		}
	}
}

func themeSourceForConfig(theme string) mygo.ThemeSource {
	switch theme {
	case "light":
		return mygo.ThemeLight
	case "system":
		return mygo.ThemeSystem
	default:
		return mygo.ThemeDark
	}
}

func (h *windowHost) syncWindowAppearance() {
	source := themeSourceForConfig(h.model.Config.Theme)
	if h.themeSource != source {
		h.themeSource = source
		mygo.Theme.SetSource(source)
		if source == mygo.ThemeSystem {
			h.model.SetSystemDark(mygo.Theme.IsDark())
		}
	}
	buttonsTheme := h.windowButtonsTheme()
	bgHex := preview.WindowBackgroundHex(h.model.Dark)
	for _, w := range []*mygo.Window{h.settingsWindow, h.translationWindow, h.ocrWindow} {
		if w == nil || w.IsDestroyed() {
			continue
		}
		_ = w.SetBackgroundColor(bgHex)
		w.SetWindowButtonsTheme(buttonsTheme)
	}
}

func (h *windowHost) checkForUpdates() {
	if h.model != nil && h.model.SettingsCommands.CheckForUpdates != nil {
		h.model.SettingsCommands.CheckForUpdates()
	}
}

func (h *windowHost) refreshShortcutLabels(hotkeys settings.Hotkeys) {
	for _, item := range []struct {
		menu *mygo.MenuItem
		tray *mygo.MenuItem
		key  string
	}{
		{h.menuInput, h.trayInput, hotkeys.Input},
		{h.menuSelection, h.traySelection, hotkeys.Selection},
		{h.menuScreenshot, h.trayScreenshot, hotkeys.Screenshot},
		{h.menuOCR, h.trayOCR, hotkeys.OCR},
	} {
		if item.menu != nil {
			item.menu.SetAccelerator(item.key)
		}
		if item.tray != nil {
			item.tray.SetAccelerator(item.key)
		}
	}
}

func (h *windowHost) showSettings() {
	h.requestSettings(h.presentSettings)
}

func (h *windowHost) openSettingsSection(section preview.Section) {
	if h.model != nil {
		h.model.SetSection(section)
	}
	h.showSettings()
}

func (h *windowHost) requestSettings(show func()) {
	if h.stopping {
		return
	}
	if !h.installed {
		h.settingsRequested = true
		return
	}
	show()
}

func (h *windowHost) finishSettingsInstallation(show func()) {
	if !h.settingsRequested {
		return
	}
	h.settingsRequested = false
	show()
}

func (h *windowHost) presentSettings() {
	h.cancelMemoryTrim()
	h.hideTranslation()
	if h.openAtLogin != nil {
		h.model.SetLaunchAtLogin(h.openAtLogin())
	}
	w := h.ensureSettingsWindow()
	if w == nil {
		return
	}
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
}

func (h *windowHost) showTranslation() {
	h.cancelTranslationIdleDestroy()
	h.cancelMemoryTrim()
	w := h.ensureTranslationWindow()
	if w == nil {
		return
	}
	h.hideSettings()
	h.model.SetTranslationVisible(true)
	now := time.Now()
	if !w.IsVisible() {
		h.resizeMu.Lock()
		height := h.translationResetHeight(now)
		h.resizeHeight = height
		h.resizeAnimator = nil
		h.resizeOrigin.Reset()
		h.resizeMu.Unlock()
		anchorTranslationSurface(w)
		w.SetContentSize(preview.TranslationWidth, height)
	}
	presentTranslation(
		w,
		h.model.Pinned,
		h.model.Config.TranslationWindowPosition,
		desktop.CursorContext,
	)
	h.resizeMu.Lock()
	currentHeight := h.resizeHeight
	h.resizeMu.Unlock()
	if h.model.StreamingActive(now) || h.model.TranslationWindowHeight(now) != currentHeight {
		h.startTranslationResizeAnimation()
	}
}

func (h *windowHost) hideSettings() {
	if h.settingsWindow != nil {
		h.destroySettingsWindow(h.settingsWindow)
		return
	}
	h.cancelSettingsShortcutCapture()
}

func (h *windowHost) hideTranslation() {
	h.stopTranslationResize()
	h.ocrRetainedForTranslation = false
	h.model.SetTranslationVisible(false)
	if h.translationWindow != nil && !h.translationWindow.IsDestroyed() {
		h.translationWindow.Hide()
		h.scheduleTranslationIdleDestroy()
	}
}

func (h *windowHost) ocrWindowFocused() bool {
	return h.ocrWindow != nil && !h.ocrWindow.IsDestroyed() &&
		h.ocrWindow.IsVisible() && h.ocrWindow.IsFocused()
}

func (h *windowHost) pinOCRResult() {
	w := h.ocrWindow
	if w == nil || w.IsDestroyed() {
		return
	}
	h.ocrRetainedForTranslation = false
	h.model.SetOCRResultPinned(true)
	w.Update(func() {})
}

func (h *windowHost) retainOCRForTranslation() {
	if h.ocrWindow == nil || h.ocrWindow.IsDestroyed() || !h.ocrWindow.IsVisible() {
		return
	}
	h.ocrRetainedForTranslation = true
}

func (h *windowHost) hideOCRResult() {
	if h.ocrWindow != nil {
		h.dismissOCRWindow(h.ocrWindow)
		return
	}
	h.model.ClearOCRResult()
}

func (h *windowHost) updateTranslation(update func()) {
	if h.translationWindow != nil && !h.translationWindow.IsDestroyed() {
		h.translationWindow.Update(update)
		return
	}
	h.dispatchMain(update)
}

func (h *windowHost) updateSettings(update func()) {
	if h.settingsWindow != nil && !h.settingsWindow.IsDestroyed() {
		h.settingsWindow.Update(update)
		return
	}
	h.dispatchMain(update)
}

func (h *windowHost) showOCRPending(image domain.Image, bitmap *ui.Bitmap) {
	if h.stopping {
		return
	}
	h.cancelMemoryTrim()
	if err := h.model.BeginOCRPreviewWithBitmap(image, bitmap); err != nil {
		log.Printf("display pending OCR preview: %v", err)
		return
	}
	h.openOrUpdateOCRWindow()
}

func (h *windowHost) showOCRResult(result domain.OCRPreview, bitmap *ui.Bitmap) {
	if h.stopping {
		return
	}
	h.cancelMemoryTrim()
	if err := h.model.SetOCRPreviewWithBitmap(result, bitmap); err != nil {
		log.Printf("display OCR result: %v", err)
		return
	}
	h.openOrUpdateOCRWindow()
}

func (h *windowHost) showOCRFailure(failure domain.Failure) {
	if h.stopping || !h.model.HasOCRResult() {
		return
	}
	h.model.FailOCRPreview(failure)
	if h.ocrWindow != nil && !h.ocrWindow.IsDestroyed() {
		h.ocrWindow.Invalidate()
	}
}

func (h *windowHost) openOrUpdateOCRWindow() {
	if h.ocrWindow == nil || h.ocrWindow.IsDestroyed() {
		h.createOCRWindow()
		return
	}
	h.ocrWindow.Invalidate()
	if h.ocrWindowReady {
		h.presentOCRWindow()
	}
}

func (h *windowHost) presentOCRWindow() {
	if h.ocrWindow == nil || h.ocrWindow.IsDestroyed() {
		return
	}
	if !h.model.OCRResultPinned && !h.ocrWindow.IsVisible() {
		h.ocrWindow.Center()
	}
	h.ocrWindow.Show()
}

func (h *windowHost) isIdle() bool {
	translationHidden := h.translationWindow == nil || h.translationWindow.IsDestroyed() || !h.translationWindow.IsVisible()
	ocrHidden := h.ocrWindow == nil || h.ocrWindow.IsDestroyed() || !h.ocrWindow.IsVisible()
	return translationHidden && ocrHidden
}

func (h *windowHost) hideUnpinned() {
	h.ocrRetainedForTranslation = false
	if h.translationWindow != nil && !h.model.Pinned {
		if h.model.IsScreenshotRecognizing() {
			h.runController(func(controller translationActions) { controller.Cancel() })
		}
		h.hideTranslation()
	}
	if h.ocrWindow != nil && !h.model.OCRResultPinned {
		h.dismissOCRWindow(h.ocrWindow)
	}
}

func (h *windowHost) resetTranslationSize() {
	h.stopTranslationResize()
	h.resizeMu.Lock()
	height := h.translationResetHeight(time.Now())
	h.resizeAnimator = nil
	h.resizeHeight = height
	h.resizeOrigin.Reset()
	h.resizeMu.Unlock()
	if h.translationWindow != nil && !h.translationWindow.IsDestroyed() {
		anchorTranslationSurface(h.translationWindow)
		h.translationWindow.SetContentSize(preview.TranslationWidth, height)
	}
}

func (h *windowHost) stopTranslationResize() {
	h.resizeMu.Lock()
	if h.resizeStop != nil {
		close(h.resizeStop)
		h.resizeStop = nil
	}
	h.resizeRunning = false
	h.resizeMu.Unlock()
}

func (h *windowHost) translationResetHeight(now time.Time) int {
	if h.model == nil {
		return preview.TranslationHeight
	}
	return h.model.TranslationWindowHeight(now)
}

func (h *windowHost) startTranslationResizeAnimation() {
	h.resizeMu.Lock()
	if h.translationWindow == nil || h.translationWindow.IsDestroyed() || !h.translationWindow.IsVisible() ||
		h.resizeRunning {
		h.resizeMu.Unlock()
		return
	}
	stop := make(chan struct{})
	h.resizeStop = stop
	h.resizeRunning = true
	h.resizeMu.Unlock()
	go h.animateTranslationSize(stop)
}

func (h *windowHost) animateTranslationSize(stop <-chan struct{}) {
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-ticker.C:
			done := false
			h.dispatchMain(func() {
				h.resizeMu.Lock()
				if h.resizeStop != stop || h.translationWindow == nil || h.translationWindow.IsDestroyed() || !h.translationWindow.IsVisible() {
					h.resizeMu.Unlock()
					done = true
					return
				}
				bounds := h.translationWindow.ContentBounds()
				if h.resizeFrameHeight > 0 && h.resizeFrameHeight != bounds.Height &&
					h.translationWindow.IsVisible() {
					h.resizeMu.Unlock()
					return
				}
				if h.resizeAnimator == nil {
					h.resizeAnimator = preview.NewWindowHeightAnimator(h.resizeHeight, now)
				}
				target := h.model.TranslationWindowHeight(now)
				h.resizeAnimator.SetTarget(target, now)
				height := min(preview.TranslationMaxHeight, int(math.Round(h.resizeAnimator.Current())))
				resizing := height != h.resizeHeight
				if resizing {
					h.resizeHeight = height
					bounds = h.resizeOrigin.Apply(bounds, preview.TranslationWidth, height)
				}
				done = !h.model.StreamingActive(now) && h.resizeAnimator.Settled()
				if done {
					h.resizeStop = nil
					h.resizeRunning = false
					h.resizeOrigin.Reset()
				}
				h.resizeMu.Unlock()
				if resizing {
					anchorTranslationSurface(h.translationWindow)
					h.translationWindow.SetContentBounds(bounds)
				}
			})
			if done {
				return
			}
		}
	}
}

func (h *windowHost) closeTray() {
	if h.tray != nil {
		h.tray.Destroy()
	}
}

func (h *windowHost) scheduleTranslationIdleDestroy() {
	if h.stopping {
		return
	}
	ttl := h.translationIdleTTL
	if ttl <= 0 {
		ttl = defaultTranslationTTL
	}
	h.memoryMu.Lock()
	if h.translationIdleTimer != nil {
		h.translationIdleTimer.Stop()
	}
	h.translationIdleSeq++
	seq := h.translationIdleSeq
	h.translationIdleTimer = time.AfterFunc(ttl, func() {
		h.memoryMu.Lock()
		if seq != h.translationIdleSeq {
			h.memoryMu.Unlock()
			return
		}
		h.translationIdleTimer = nil
		h.memoryMu.Unlock()
		h.dispatchMain(func() {
			w := h.translationWindow
			if h.stopping || w == nil || w.IsDestroyed() || w.IsVisible() {
				return
			}
			h.destroyTranslationWindow(w)
		})
	})
	h.memoryMu.Unlock()
}

func (h *windowHost) cancelTranslationIdleDestroy() {
	h.memoryMu.Lock()
	h.translationIdleSeq++
	if h.translationIdleTimer != nil {
		h.translationIdleTimer.Stop()
		h.translationIdleTimer = nil
	}
	h.memoryMu.Unlock()
}

func (h *windowHost) scheduleMemoryTrim() {
	if h.stopping {
		return
	}
	delay := h.memoryTrimDelay
	if delay <= 0 {
		delay = defaultMemoryTrimDelay
	}
	trim := h.trimMemory
	if trim == nil {
		trim = debug.FreeOSMemory
	}
	h.memoryMu.Lock()
	if h.memoryTrimTimer != nil {
		h.memoryTrimTimer.Stop()
	}
	h.memoryTrimSeq++
	seq := h.memoryTrimSeq
	h.memoryTrimTimer = time.AfterFunc(delay, func() {
		h.memoryMu.Lock()
		if seq != h.memoryTrimSeq {
			h.memoryMu.Unlock()
			return
		}
		h.memoryTrimTimer = nil
		h.memoryMu.Unlock()
		if !h.stopping {
			trim()
		}
	})
	h.memoryMu.Unlock()
}

func (h *windowHost) cancelMemoryTrim() {
	h.memoryMu.Lock()
	h.memoryTrimSeq++
	if h.memoryTrimTimer != nil {
		h.memoryTrimTimer.Stop()
		h.memoryTrimTimer = nil
	}
	h.memoryMu.Unlock()
}

func (h *windowHost) stopInteractions() {
	h.stopping = true
	h.cancelTranslationIdleDestroy()
	h.cancelMemoryTrim()
	if h.themeUnsub != nil {
		h.themeUnsub()
		h.themeUnsub = nil
	}
	if h.localeUnsub != nil {
		h.localeUnsub()
		h.localeUnsub = nil
	}
	for _, unsub := range h.shortcutRecoveryUnsubs {
		unsub()
	}
	h.shortcutRecoveryUnsubs = nil
	h.stopShortcutRecovery()
	h.unregisterShortcuts()
	h.stopShortcutCommit()
	h.stopTranslationResize()
}

type translationPresenter interface {
	IsVisible() bool
	Center()
	Bounds() mygo.Rectangle
	SetPosition(x, y int)
	Show()
}

const (
	translationWindowEdgeInset     = 24
	translationWindowCursorOffsetX = 12
	translationWindowCursorOffsetY = 16
)

func presentTranslation(
	w translationPresenter,
	pinned bool,
	position string,
	cursorContext func() (mygo.Point, mygo.Rectangle, bool),
) {
	if !pinned && !w.IsVisible() {
		point, area, hasCursor := cursorContext()
		if area.Width > 0 && area.Height > 0 {
			bounds := w.Bounds()
			x, y := translationWindowOrigin(position, point, hasCursor, area, bounds)
			w.SetPosition(x, y)
		} else {
			w.Center()
		}
	}
	w.Show()
}

func translationWindowOrigin(
	position string,
	cursor mygo.Point,
	hasCursor bool,
	area mygo.Rectangle,
	bounds mygo.Rectangle,
) (int, int) {
	maxX := area.X + max(0, area.Width-bounds.Width)
	maxY := area.Y + max(0, area.Height-bounds.Height)
	centerX := area.X + max(0, (area.Width-bounds.Width)/2)
	centerY := area.Y + max(0, (area.Height-bounds.Height)/2)

	switch settings.NormalizeTranslationWindowPosition(position) {
	case settings.TranslationWindowPositionLeft:
		return clampInt(area.X+translationWindowEdgeInset, area.X, maxX), centerY
	case settings.TranslationWindowPositionRight:
		return clampInt(area.X+area.Width-bounds.Width-translationWindowEdgeInset, area.X, maxX), centerY
	case settings.TranslationWindowPositionCursor:
		if !hasCursor {
			return centerX, centerY
		}
		x := clampInt(cursor.X+translationWindowCursorOffsetX, area.X, maxX)
		y := clampInt(cursor.Y+translationWindowCursorOffsetY, area.Y, maxY)
		return x, y
	default:
		return centerX, centerY
	}
}

func clampInt(value, minVal, maxVal int) int {
	if value < minVal {
		return minVal
	}
	if value > maxVal {
		return maxVal
	}
	return value
}

func trayIcon() []byte {
	return trayIconPNG
}
