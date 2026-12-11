package main

import (
	"slices"
	"testing"

	"glint/internal/i18n"
	"glint/internal/preview"
	"glint/internal/settings"

	"github.com/egoist/mygo"
)

type fakeTranslationActions struct{}

func (fakeTranslationActions) OpenInput()                 {}
func (fakeTranslationActions) OpenSelection()             {}
func (fakeTranslationActions) OpenScreenshotTranslation() {}
func (fakeTranslationActions) OpenScreenshotOCR()         {}
func (fakeTranslationActions) Cancel()                    {}

type fakeShortcutRegistrar struct {
	registered   []string
	unregistered []string
}

func (r *fakeShortcutRegistrar) Register(chord string, _ func()) error {
	r.registered = append(r.registered, chord)
	return nil
}

func (r *fakeShortcutRegistrar) Unregister(chord string) error {
	r.unregistered = append(r.unregistered, chord)
	return nil
}

func TestWindowHostReloadsGlobalShortcuts(t *testing.T) {
	hotkeys := settings.Hotkeys{
		Selection:  "Alt+D",
		Screenshot: "Alt+S",
		Input:      "Alt+A",
		OCR:        "Alt+Shift+S",
	}
	registrar := &fakeShortcutRegistrar{}
	host := &windowHost{
		model:      preview.NewModel(),
		controller: fakeTranslationActions{},
		hotkeys:    func() settings.Hotkeys { return hotkeys },
		shortcuts:  registrar,
	}

	host.registerShortcuts()
	wantInitial := []string{"Alt+D", "Alt+S", "Alt+A", "Alt+Shift+S"}
	if !slices.Equal(registrar.registered, wantInitial) {
		t.Fatalf("registered shortcuts = %q, want %q", registrar.registered, wantInitial)
	}

	hotkeys.Input = "CmdOrCtrl+Shift+K"
	registrar.registered = nil
	host.reloadShortcuts()
	if !slices.Equal(registrar.unregistered, wantInitial) {
		t.Fatalf("unregistered shortcuts = %q, want %q", registrar.unregistered, wantInitial)
	}
	wantReloaded := []string{"Alt+D", "Alt+S", "CmdOrCtrl+Shift+K", "Alt+Shift+S"}
	if !slices.Equal(registrar.registered, wantReloaded) {
		t.Fatalf("reloaded shortcuts = %q, want %q", registrar.registered, wantReloaded)
	}
}

func TestWindowHostSuspendsGlobalShortcutsDuringCapture(t *testing.T) {
	registrar := &fakeShortcutRegistrar{}
	host := &windowHost{
		model:      preview.NewModel(),
		controller: fakeTranslationActions{},
		hotkeys: func() settings.Hotkeys {
			return settings.Hotkeys{Input: "Alt+A"}
		},
		shortcuts: registrar,
	}

	host.registerShortcuts()
	host.setShortcutCapture(true)
	if !slices.Equal(registrar.unregistered, []string{"Alt+A"}) {
		t.Fatalf("unregistered shortcuts = %q", registrar.unregistered)
	}
	registrar.registered = nil
	host.registerShortcuts()
	if len(registrar.registered) != 0 {
		t.Fatalf("shortcuts registered during capture: %q", registrar.registered)
	}

	host.setShortcutCapture(false)
	if !slices.Equal(registrar.registered, []string{"Alt+A"}) {
		t.Fatalf("shortcuts after capture = %q", registrar.registered)
	}
}

func TestWindowHostDefersSettingsActivationUntilInstall(t *testing.T) {
	host := newWindowHost(preview.NewModel())
	activations := 0

	host.requestSettings(func() { activations++ })
	if activations != 0 {
		t.Fatalf("activated %d times before the settings window was installed", activations)
	}

	host.finishSettingsInstallation(func() { activations++ })
	host.finishSettingsInstallation(func() { activations++ })
	if activations != 1 {
		t.Fatalf("activated %d times after installation, want 1", activations)
	}
}

func TestWindowHostIgnoresSettingsActivationWhileStopping(t *testing.T) {
	host := newWindowHost(preview.NewModel())
	host.stopping = true
	activations := 0

	host.requestSettings(func() { activations++ })
	host.finishSettingsInstallation(func() { activations++ })

	if activations != 0 {
		t.Fatalf("activated %d times while stopping", activations)
	}
}

func TestWindowHostTracksManualTranslationResize(t *testing.T) {
	host := newWindowHost(preview.NewModel())
	host.resizeHeight = preview.TranslationHeight

	// Programmatic resize matching tracked size is ignored.
	host.recordTranslationResize(mygo.Rectangle{Width: preview.TranslationWidth, Height: preview.TranslationHeight})
	if host.manualHeight {
		t.Fatal("programmatic resize should not lock manual height")
	}

	// Width-only user resize updates width while keeping auto-height active.
	host.recordTranslationResize(mygo.Rectangle{Width: 560, Height: preview.TranslationHeight})
	if host.resizeWidth != 560 || host.manualHeight {
		t.Fatalf("after width resize: width=%d manualHeight=%v", host.resizeWidth, host.manualHeight)
	}

	// Height resize locks manual height so auto-resize does not fight the user.
	host.recordTranslationResize(mygo.Rectangle{Width: 560, Height: 480})
	if host.resizeWidth != 560 || host.resizeHeight != 480 || !host.manualHeight {
		t.Fatalf("after height resize: width=%d height=%d manualHeight=%v", host.resizeWidth, host.resizeHeight, host.manualHeight)
	}
}

func TestWindowHostUpdatesMenuLabelsAndActiveLocale(t *testing.T) {
	t.Cleanup(func() { i18n.SetActive(i18n.LangZH) })

	model := preview.NewModel()
	host := newWindowHost(model)
	host.menuSettings = &mygo.MenuItem{Label: "设置…"}
	host.traySettings = &mygo.MenuItem{Label: "设置…"}
	host.menuCheckUpdates = &mygo.MenuItem{Label: "检查更新…"}
	host.trayCheckUpdates = &mygo.MenuItem{Label: "检查更新…"}
	host.menuInput = &mygo.MenuItem{Label: "输入翻译"}
	host.trayInput = &mygo.MenuItem{Label: "输入翻译"}

	cfg := model.Config
	cfg.Language = i18n.LangEN
	model.SetConfig(cfg)
	host.applyResolvedLocale(i18n.LangEN)

	if i18n.Active() != i18n.LangEN {
		t.Fatalf("active locale = %q, want %q", i18n.Active(), i18n.LangEN)
	}
	if host.menuSettings.Label != "Settings…" || host.traySettings.Label != "Settings…" {
		t.Fatalf("settings menu labels = %q / %q", host.menuSettings.Label, host.traySettings.Label)
	}
	if host.menuCheckUpdates.Label != "Check for Updates…" || host.trayCheckUpdates.Label != "Check for Updates…" {
		t.Fatalf("check updates menu labels = %q / %q", host.menuCheckUpdates.Label, host.trayCheckUpdates.Label)
	}
	if host.menuInput.Label != "Input Translate" || host.trayInput.Label != "Input Translate" {
		t.Fatalf("input menu labels = %q / %q", host.menuInput.Label, host.trayInput.Label)
	}

	cfg.Language = i18n.SettingSystem
	model.SetConfig(cfg)
	host.applyResolvedLocale(i18n.LangZH)
	if i18n.Active() != i18n.LangZH || model.Locale != i18n.LangZH {
		t.Fatalf("system zh locale = %q / %q, want %q", i18n.Active(), model.Locale, i18n.LangZH)
	}
	if host.menuSettings.Label != "设置…" || host.trayCheckUpdates.Label != "检查更新…" || host.trayInput.Label != "输入翻译" {
		t.Fatalf("restored zh menu labels = %q / %q / %q", host.menuSettings.Label, host.trayCheckUpdates.Label, host.trayInput.Label)
	}
}

func TestWindowHostUpdatesModelSafelyWhenWindowsAreNil(t *testing.T) {
	model := preview.NewModel()
	host := newWindowHost(model)
	dispatched := 0
	host.runOnMain = func(fn func()) {
		dispatched++
		fn()
	}

	host.updateSettings(func() {
		model.AppVersion = "1.2.3"
	})
	host.updateTranslation(func() {
		model.Draft = "hello"
	})

	if dispatched != 2 || model.AppVersion != "1.2.3" || model.Draft != "hello" {
		t.Fatalf("dispatched=%d version=%q draft=%q", dispatched, model.AppVersion, model.Draft)
	}
}

func TestWindowHostHideTranslationStopsResizeAndPausesAnimation(t *testing.T) {
	model := preview.NewModel()
	host := newWindowHost(model)
	stop := make(chan struct{})
	host.resizeRunning = true
	host.resizeStop = stop

	host.hideTranslation()

	if host.resizeRunning {
		t.Fatal("hideTranslation did not stop resize animation")
	}
	select {
	case <-stop:
	default:
		t.Fatal("hideTranslation did not close resizeStop channel")
	}
	if model.TranslationVisible() {
		t.Fatal("hideTranslation did not mark translation view hidden")
	}

	// Starting resize while translationWindow is nil/hidden must be a no-op.
	host.startTranslationResizeAnimation()
	if host.resizeRunning {
		t.Fatal("startTranslationResizeAnimation started while translation window was hidden")
	}
}

func TestWindowHostStopShortcutCaptureOnSettingsCleanup(t *testing.T) {
	registrar := &fakeShortcutRegistrar{}
	model := preview.NewModel()
	model.Section = preview.SectionServices
	host := &windowHost{
		model:      model,
		controller: fakeTranslationActions{},
		hotkeys:    func() settings.Hotkeys { return settings.Hotkeys{Input: "Alt+A"} },
		shortcuts:  registrar,
		runOnMain:  func(fn func()) { fn() },
	}
	model.SettingsCommands.SetShortcutEvent = host.setShortcutCapture
	host.registerShortcuts()
	host.setShortcutCapture(true)
	registrar.registered = nil

	host.cleanupSettingsBeforeDestroy()

	if host.shortcutCapture {
		t.Fatal("settings cleanup left shortcut capture active")
	}
	if !slices.Equal(registrar.registered, []string{"Alt+A"}) {
		t.Fatalf("shortcuts after settings cleanup = %q, want [Alt+A]", registrar.registered)
	}
	if model.Section != preview.SectionServices {
		t.Fatalf("model.Section = %v, want SectionServices preserved", model.Section)
	}
}
