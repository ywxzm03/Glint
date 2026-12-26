//go:build darwin && integration

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"glint/internal/domain"
	"glint/internal/preview"
	"glint/internal/settings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestMain(m *testing.M) {
	scenario := os.Getenv("GLINT_TEST_WINDOW_LIFECYCLE")
	if scenario == "" {
		os.Exit(m.Run())
	}

	app := &appWindow{runOnMain: mygo.RunOnMain, quitApplication: mygo.App.Quit}
	mygo.App.SetName("Glint Quit Test")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(app.beforeQuit)
	mygo.App.OnQuitCanceled(func() {
		if app.shutdownComplete {
			fmt.Fprintln(os.Stderr, "native window vetoed quit after shutdown")
			os.Exit(1)
		}
	})
	mygo.App.WhenReady(func() {
		switch scenario {
		case "quit":
			host := newWindowHost(preview.NewModel())
			app.host = host
			host.install(fakeTranslationActions{}, func() settings.Hotkeys { return host.model.Config.Hotkeys })
			host.showTranslation()
		case "recording":
			if err := testCloseWhileRecording(app); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		case "ocr-first-frame":
			testFirstOCRWindowFrame(app)
			return
		case "fixed-translation":
			if err := testFixedTranslationWindow(app); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		mygo.App.Quit()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestQuitWithReusableSelectionWindow(t *testing.T) {
	runWindowLifecycleTest(t, "quit")
}

func TestClosingSettingsRestoresGlobalShortcuts(t *testing.T) {
	runWindowLifecycleTest(t, "recording")
}

func TestOCRWindowShowsResultInItsFirstVisibleFrame(t *testing.T) {
	runWindowLifecycleTest(t, "ocr-first-frame")
}

func TestTranslationWindowKeepsItsDefaultSizeAndCanBeDragged(t *testing.T) {
	runWindowLifecycleTest(t, "fixed-translation")
}

func runWindowLifecycleTest(t *testing.T, scenario string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "GLINT_TEST_WINDOW_LIFECYCLE="+scenario)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native window lifecycle: %v\n%s", err, out)
	}
}

func testCloseWhileRecording(app *appWindow) error {
	model := preview.NewModel()
	registrar := &fakeShortcutRegistrar{}
	host := &windowHost{model: model, shortcuts: registrar, runOnMain: mygo.RunOnMain}
	app.host = host
	model.SettingsCommands.SetShortcutEvent = host.setShortcutCapture
	host.install(fakeTranslationActions{}, func() settings.Hotkeys { return model.Config.Hotkeys })
	host.showSettings()
	registered := slices.Clone(registrar.registered)

	tester := ui.NewTester(model.SettingsView, preview.SettingsWidth, preview.SettingsHeight)
	if err := tester.Click("设置划词翻译快捷键"); err != nil {
		return err
	}
	if !host.shortcutCapture || len(registered) == 0 || !slices.Equal(registrar.unregistered, registered) {
		return errors.New("settings did not suspend shortcuts while recording")
	}
	registrar.registered = nil
	host.settingsWindow.Close()
	tester.Frame()
	if host.shortcutCapture || tester.HasText("请按快捷键") || !slices.Equal(registrar.registered, registered) {
		return errors.New("closing settings left global shortcuts suspended")
	}
	return nil
}

func testFixedTranslationWindow(app *appWindow) error {
	model := preview.NewModel()
	model.Pinned = true
	host := newWindowHost(model)
	app.host = host
	host.showTranslation()
	window := host.translationWindow
	if window.IsResizable() {
		return errors.New("the user can resize the translation window")
	}
	checkSize := func() error {
		bounds := window.ContentBounds()
		if bounds.Width != preview.TranslationWidth || bounds.Height != preview.TranslationHeight {
			return fmt.Errorf("translation window size = %d×%d, want %d×%d",
				bounds.Width, bounds.Height, preview.TranslationWidth, preview.TranslationHeight)
		}
		return nil
	}
	if err := checkSize(); err != nil {
		return err
	}
	host.hideTranslation()
	model.SetDraft(strings.Repeat("A line of source text.\n", 20))
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{{
			ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
			Output: &domain.Translation{Text: strings.Repeat("A long translation result.\n", 20)},
		}},
	}
	host.showTranslation()
	if err := checkSize(); err != nil {
		return err
	}
	tester := ui.NewTester(model.TranslationView, preview.TranslationWidth, preview.TranslationHeight)
	defer tester.Close()
	tester.Drag(ui.Point{X: 100, Y: 20}, ui.Point{X: 130, Y: 25})
	if tester.WindowDrags() == 0 {
		return errors.New("dragging the translation header did not move the window")
	}
	return nil
}

func testFirstOCRWindowFrame(app *appWindow) {
	model := preview.NewModel()
	host := &windowHost{model: model, shortcuts: &fakeShortcutRegistrar{}}
	app.host = host

	const red = 255
	source := image.NewRGBA(image.Rect(0, 0, 1, 1))
	source.SetRGBA(0, 0, color.RGBA{R: red, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	result := domain.OCRPreview{
		Image: domain.Image{PNG: encoded.Bytes(), Width: 1, Height: 1},
		Text:  "First OCR result",
	}
	mygo.App.OnWindowCreated(func(w *mygo.Window) {
		if w.Title() != "Glint OCR" {
			return
		}
		w.OnShow(func() {
			if err := checkFirstOCRFrame(w); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			mygo.App.Quit()
		})
	})
	host.install(fakeTranslationActions{}, func() settings.Hotkeys { return model.Config.Hotkeys })
	host.showOCRResult(result, nil)
}

func checkFirstOCRFrame(w *mygo.Window) error {
	frame, err := w.CapturePage()
	if err != nil {
		return err
	}
	rendered, err := png.Decode(bytes.NewReader(frame))
	if err != nil {
		return err
	}
	bounds := rendered.Bounds()
	r, g, b, _ := rendered.At(bounds.Dx()/4, bounds.Dy()/2).RGBA()
	if r != 0xffff || g != 0 || b != 0 {
		return fmt.Errorf("first visible OCR frame did not include the red screenshot: rgb(%d,%d,%d)", r>>8, g>>8, b>>8)
	}
	return nil
}
