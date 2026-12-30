package main

import (
	"slices"
	"testing"
	"time"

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

func TestWindowHostHideTranslationMarksTheViewHidden(t *testing.T) {
	model := preview.NewModel()
	host := newWindowHost(model)
	model.SetTranslationVisible(true)

	host.hideTranslation()

	if model.TranslationVisible() {
		t.Fatal("hideTranslation did not mark translation view hidden")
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

func TestWindowHostDebouncesShortcutRecovery(t *testing.T) {
	registrar := &fakeShortcutRegistrar{}
	mainTasks := make(chan func(), 4)
	host := &windowHost{
		model:                 preview.NewModel(),
		controller:            fakeTranslationActions{},
		hotkeys:               func() settings.Hotkeys { return settings.Hotkeys{Input: "Alt+A", Selection: "Alt+D"} },
		shortcuts:             registrar,
		shortcutRecoveryDelay: 15 * time.Millisecond,
		runOnMain:             func(fn func()) { mainTasks <- fn },
	}
	host.registerShortcuts()
	registrar.registered = nil
	registrar.unregistered = nil

	host.scheduleShortcutRecovery()
	host.scheduleShortcutRecovery()
	host.scheduleShortcutRecovery()

	select {
	case task := <-mainTasks:
		task()
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for shortcut recovery")
	}

	want := []string{"Alt+D", "Alt+A"}
	if !slices.Equal(registrar.unregistered, want) {
		t.Fatalf("unregistered shortcuts = %q, want %q", registrar.unregistered, want)
	}
	if !slices.Equal(registrar.registered, want) {
		t.Fatalf("reloaded shortcuts = %q, want %q", registrar.registered, want)
	}
	select {
	case <-mainTasks:
		t.Fatal("burst recovery events scheduled more than one reload")
	case <-time.After(40 * time.Millisecond):
	}
}

func TestWindowHostCancelsShortcutRecoveryOnCaptureAndStop(t *testing.T) {
	registrar := &fakeShortcutRegistrar{}
	mainTasks := make(chan func(), 4)
	unsubscribed := 0
	host := &windowHost{
		model:                  preview.NewModel(),
		controller:             fakeTranslationActions{},
		hotkeys:                func() settings.Hotkeys { return settings.Hotkeys{Input: "Alt+A"} },
		shortcuts:              registrar,
		shortcutRecoveryDelay:  15 * time.Millisecond,
		shortcutRecoveryUnsubs: []func(){func() { unsubscribed++ }, func() { unsubscribed++ }},
		runOnMain:              func(fn func()) { mainTasks <- fn },
	}
	host.registerShortcuts()

	host.scheduleShortcutRecovery()
	host.setShortcutCapture(true)
	select {
	case <-mainTasks:
		t.Fatal("shortcut recovery fired while shortcut capture was active")
	case <-time.After(40 * time.Millisecond):
	}

	host.setShortcutCapture(false)
	host.scheduleShortcutRecovery()
	host.stopInteractions()
	if unsubscribed != 2 {
		t.Fatalf("unsubscribed recovery listeners = %d, want 2", unsubscribed)
	}
	select {
	case <-mainTasks:
		t.Fatal("shortcut recovery fired after stopInteractions")
	case <-time.After(40 * time.Millisecond):
	}
}

func TestWindowHostDebouncesAndCancelsMemoryTrim(t *testing.T) {
	trimmed := make(chan struct{}, 4)
	host := &windowHost{
		model:           preview.NewModel(),
		memoryTrimDelay: 15 * time.Millisecond,
		trimMemory:      func() { trimmed <- struct{}{} },
	}

	host.scheduleMemoryTrim()
	host.scheduleMemoryTrim()
	host.scheduleMemoryTrim()
	select {
	case <-trimmed:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for memory trim")
	}
	select {
	case <-trimmed:
		t.Fatal("burst memory trims executed more than once")
	case <-time.After(40 * time.Millisecond):
	}

	host.scheduleMemoryTrim()
	host.cancelMemoryTrim()
	select {
	case <-trimmed:
		t.Fatal("cancelled memory trim still executed")
	case <-time.After(40 * time.Millisecond):
	}
}

type fakeTranslationPresenter struct {
	visible  bool
	bounds   mygo.Rectangle
	posX     int
	posY     int
	posSet   bool
	centered bool
	shown    bool
}

func (f *fakeTranslationPresenter) IsVisible() bool        { return f.visible }
func (f *fakeTranslationPresenter) Center()                { f.centered = true }
func (f *fakeTranslationPresenter) Bounds() mygo.Rectangle { return f.bounds }
func (f *fakeTranslationPresenter) SetPosition(x, y int) {
	f.posX = x
	f.posY = y
	f.posSet = true
}
func (f *fakeTranslationPresenter) Show() { f.shown = true }

func TestPresentTranslationPositions(t *testing.T) {
	area := mygo.Rectangle{X: 100, Y: 50, Width: 1200, Height: 800}
	bounds := mygo.Rectangle{Width: 400, Height: 300}

	tests := []struct {
		name      string
		position  string
		cursor    mygo.Point
		hasCursor bool
		wantX     int
		wantY     int
	}{
		{
			name:     "center",
			position: settings.TranslationWindowPositionCenter,
			wantX:    500,
			wantY:    300,
		},
		{
			name:     "left",
			position: settings.TranslationWindowPositionLeft,
			wantX:    124,
			wantY:    300,
		},
		{
			name:     "right",
			position: settings.TranslationWindowPositionRight,
			wantX:    876,
			wantY:    300,
		},
		{
			name:      "cursor",
			position:  settings.TranslationWindowPositionCursor,
			cursor:    mygo.Point{X: 300, Y: 200},
			hasCursor: true,
			wantX:     312,
			wantY:     216,
		},
		{
			name:      "cursor clamped to work area",
			position:  settings.TranslationWindowPositionCursor,
			cursor:    mygo.Point{X: 1250, Y: 820},
			hasCursor: true,
			wantX:     900,
			wantY:     550,
		},
		{
			name:      "cursor fallback without pointer",
			position:  settings.TranslationWindowPositionCursor,
			hasCursor: false,
			wantX:     500,
			wantY:     300,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := &fakeTranslationPresenter{bounds: bounds}
			presentTranslation(w, false, tc.position, func() (mygo.Point, mygo.Rectangle, bool) {
				return tc.cursor, area, tc.hasCursor
			})
			if !w.shown || !w.posSet {
				t.Fatalf("shown=%v posSet=%v, want both true", w.shown, w.posSet)
			}
			if w.posX != tc.wantX || w.posY != tc.wantY {
				t.Fatalf("position = (%d, %d), want (%d, %d)", w.posX, w.posY, tc.wantX, tc.wantY)
			}
		})
	}
}
