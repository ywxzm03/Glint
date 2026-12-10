package main

import (
	"slices"
	"testing"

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
