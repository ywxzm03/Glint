package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"glint/internal/domain"
	"glint/internal/preview"
	"glint/internal/workflow"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestPackagedAppStartsAsAccessory(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Updates struct {
			PublicKey string `json:"publicKey"`
			GitHub    string `json:"github"`
		} `json:"updates"`
		MacOS struct {
			MinimumSystemVersion string `json:"minimumSystemVersion"`
			InfoPlist            struct {
				LSUIElement bool `json:"LSUIElement"`
			} `json:"infoPlist"`
		} `json:"macos"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if !config.MacOS.InfoPlist.LSUIElement {
		t.Fatal("packaged app must declare LSUIElement before launch")
	}
	if config.MacOS.MinimumSystemVersion != "13.0" {
		t.Fatalf("minimum macOS = %q, want 13.0", config.MacOS.MinimumSystemVersion)
	}
	if strings.Count(config.Updates.GitHub, "/") != 1 {
		t.Fatalf("updates.github = %q, want owner/repo", config.Updates.GitHub)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(config.Updates.PublicKey))
	if err != nil || len(key) != ed25519.PublicKeySize {
		t.Fatalf("updates.publicKey invalid (len=%d, err=%v)", len(key), err)
	}
}

type recordingTranslator struct {
	requests chan domain.TranslateRequest
}

func (r recordingTranslator) Translate(_ context.Context, req domain.TranslateRequest, _ domain.ServiceInstance, _ func(string)) (domain.Translation, error) {
	r.requests <- req
	return domain.Translation{Text: "Übersetzt", Target: req.Target}, nil
}

type recordingTranslationUI struct{}

func (recordingTranslationUI) updateTranslation(func())         {}
func (recordingTranslationUI) hideSettings()                    {}
func (recordingTranslationUI) hideTranslation()                 {}
func (recordingTranslationUI) hideOCRResult()                   {}
func (recordingTranslationUI) showTranslation()                 {}
func (recordingTranslationUI) showOCRResult(domain.OCRPreview)  {}
func (recordingTranslationUI) resetTranslationSize()            {}
func (recordingTranslationUI) startTranslationResizeAnimation() {}

type orderedTranslationUI struct {
	recordingTranslationUI
	calls *[]string
}

func (u orderedTranslationUI) hideSettings() {
	*u.calls = append(*u.calls, "hide settings")
}

func (u orderedTranslationUI) hideTranslation() {
	*u.calls = append(*u.calls, "hide translation")
}

func TestSelectionTranslationCapturesTargetBeforeHidingGlint(t *testing.T) {
	var calls []string
	model := preview.NewModel()
	controller := newTranslationController(
		model,
		orderedTranslationUI{calls: &calls},
		func() string {
			calls = append(calls, "capture target")
			return "42"
		},
		workflow.Ports{},
	)
	t.Cleanup(controller.Close)

	controller.OpenSelection()

	if len(calls) < 3 || calls[0] != "capture target" ||
		calls[1] != "hide settings" || calls[2] != "hide translation" {
		t.Fatalf("selection call order = %q", calls)
	}
}

func TestInputTranslationUsesTheLanguagesSelectedInTheWindow(t *testing.T) {
	translator := recordingTranslator{requests: make(chan domain.TranslateRequest, 1)}
	model := preview.NewModel()
	controller := newTranslationController(
		model,
		recordingTranslationUI{},
		func() string { return "42" },
		workflow.Ports{
			Options: func() workflow.QueryOptions {
				return workflow.QueryOptions{Services: []domain.ServiceInstance{{ID: "one", Enabled: true}}}
			},
			Translators: func(domain.ServiceInstance) (workflow.Translator, error) { return translator, nil },
		},
	)
	t.Cleanup(controller.Close)
	model.Draft = "こんにちは"
	tester := ui.NewTester(model.TranslationView, preview.TranslationWidth, preview.TranslationHeight)
	if !tester.HasText("自动检测") || !tester.HasText("简体中文") {
		t.Fatal("the language bar should start on automatic detection and simplified Chinese")
	}
	for _, choice := range []struct {
		button    string
		automatic string
		wantCount int
		language  string
	}{
		{button: "源语言", automatic: "自动检测", wantCount: 15, language: "日语  Japanese"},
		{button: "目标语言", wantCount: 14, language: "德语  German"},
	} {
		if err := tester.Click(choice.button); err != nil {
			t.Fatal(err)
		}
		menu := tester.Menu()
		if len(menu) != choice.wantCount || menu[len(menu)-1] != "阿拉伯语  Arabic" {
			t.Fatalf("%s menu = %q, want %d supported language entries", choice.button, menu, choice.wantCount)
		}
		if choice.automatic != "" && menu[0] != choice.automatic {
			t.Fatalf("%s menu[0] = %q, want %q", choice.button, menu[0], choice.automatic)
		}
		if choice.automatic == "" && (menu[0] == "自动检测" || menu[0] == "自动选择") {
			t.Fatalf("%s menu should not include an automatic option: %q", choice.button, menu)
		}
		traditionalIndex := 2
		if choice.automatic != "" {
			traditionalIndex = 3
		}
		if menu[traditionalIndex] != "中文繁体  Traditional Chinese" {
			t.Fatalf("%s menu = %q, want 中文繁体 in the supported language list", choice.button, menu)
		}
		if err := tester.ChooseMenuItem(choice.language); err != nil {
			t.Fatal(err)
		}
	}
	if err := tester.Click("原文"); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	select {
	case req := <-translator.requests:
		if req.Text != "こんにちは" || req.Source != "ja" || req.Target != "de" {
			t.Fatalf("provider request = %+v, want Japanese to German", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("selected languages did not reach the translation provider")
	}
}

type fakeSingleInstanceApplication struct {
	acquired bool
	handler  func([]string, string)
}

type fakeTranslationWindow struct {
	visible bool
	centers int
	shows   int
	hides   int
}

func (w *fakeTranslationWindow) IsVisible() bool { return w.visible }
func (w *fakeTranslationWindow) Center()         { w.centers++ }
func (w *fakeTranslationWindow) Show() {
	w.shows++
	w.visible = true
}
func (w *fakeTranslationWindow) Hide() {
	w.hides++
	w.visible = false
}

func (a *fakeSingleInstanceApplication) RequestSingleInstanceLock() bool {
	return a.acquired
}

func (a *fakeSingleInstanceApplication) OnSecondInstance(
	handler func([]string, string),
) func() {
	a.handler = handler
	return func() {}
}

func TestAcquireSingleInstanceActivatesExistingWindow(t *testing.T) {
	application := &fakeSingleInstanceApplication{acquired: true}
	activated := false
	if !acquireSingleInstance(application, func() { activated = true }) {
		t.Fatal("first instance should acquire the lock")
	}
	if application.handler == nil {
		t.Fatal("second-instance handler is missing")
	}
	application.handler(nil, "")
	if !activated {
		t.Fatal("second launch should activate the existing window")
	}
}

func TestAcquireSingleInstanceStopsDuplicateLaunch(t *testing.T) {
	application := &fakeSingleInstanceApplication{}
	if acquireSingleInstance(application, func() {}) {
		t.Fatal("duplicate instance should not continue startup")
	}
	if application.handler != nil {
		t.Fatal("duplicate instance should not register a second-instance handler")
	}
}

func TestNormalQuitWaitsOffMainThreadBeforeCompleting(t *testing.T) {
	quitCalls := make(chan struct{}, 1)
	cancelCalls := 0
	app := &appWindow{
		runOnMain:       func(fn func()) { fn() },
		quitApplication: func() { quitCalls <- struct{}{} },
		settingsCancel: func() {
			cancelCalls++
		},
	}
	event := &mygo.QuitEvent{}
	app.beforeQuit(event)
	if !event.DefaultPrevented() {
		t.Fatal("normal quit should be deferred until background shutdown completes")
	}
	select {
	case <-quitCalls:
	case <-time.After(time.Second):
		t.Fatal("background shutdown did not request a second quit")
	}
	if cancelCalls != 1 {
		t.Fatalf("settings cancellation count = %d", cancelCalls)
	}

	event = &mygo.QuitEvent{}
	app.beforeQuit(event)
	if event.DefaultPrevented() {
		t.Fatal("second quit should be allowed after shutdown completes")
	}
}

func TestSessionEndingCompletesShutdownSynchronously(t *testing.T) {
	cancelCalls := 0
	app := &appWindow{
		runOnMain: func(func()) {
			t.Fatal("session-ending shutdown should not defer work")
		},
		quitApplication: func() {
			t.Fatal("session-ending shutdown should not request another quit")
		},
		settingsCancel: func() {
			cancelCalls++
		},
	}
	event := &mygo.QuitEvent{SessionEnding: true}
	app.beforeQuit(event)
	if event.DefaultPrevented() {
		t.Fatal("session ending cannot be canceled")
	}
	if cancelCalls != 1 {
		t.Fatalf("settings cancellation count = %d", cancelCalls)
	}
}

func TestShutdownCancelsAndWaitsForSettingsOperations(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	app := &appWindow{
		operationsCtx:    ctx,
		operationsCancel: cancel,
	}
	operationCtx, release, ok := app.beginOperation(time.Minute)
	if !ok {
		t.Fatal("settings operation did not start")
	}
	updated := make(chan struct{}, 1)
	finished := make(chan struct{})
	go func() {
		<-operationCtx.Done()
		app.finishOperation(func() { updated <- struct{}{} }, release)
		close(finished)
	}()

	app.prepareShutdown()
	app.waitForShutdown()

	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not wait for the settings operation")
	}
	select {
	case <-updated:
		t.Fatal("shutdown should not dispatch a result to the closing UI")
	default:
	}
	if _, _, ok := app.beginOperation(time.Second); ok {
		t.Fatal("settings operation started after shutdown")
	}
}

func TestTranslationResizeKeepsTheCapturedTopLeft(t *testing.T) {
	var origin windowResizeOrigin
	first := origin.Apply(mygo.Rectangle{X: 40, Y: 120, Width: 400, Height: 293}, 400, 360)
	second := origin.Apply(mygo.Rectangle{X: 40, Y: 53, Width: 400, Height: 360}, 400, 500)

	if first.X != 40 || first.Y != 120 {
		t.Fatalf("first resize anchored at %d,%d", first.X, first.Y)
	}
	if second.X != 40 || second.Y != 120 {
		t.Fatalf("later resize anchored at %d,%d, want the original top-left", second.X, second.Y)
	}
	if second.Width != 400 || second.Height != 500 {
		t.Fatalf("resized bounds = %dx%d", second.Width, second.Height)
	}
}

func TestVisibleTranslationWindowIsNotCenteredAgain(t *testing.T) {
	window := &fakeTranslationWindow{visible: true}
	presentTranslation(window, false)
	if window.centers != 0 || window.shows != 1 {
		t.Fatalf("visible translation presentation centered %d times and showed %d times", window.centers, window.shows)
	}

	window = &fakeTranslationWindow{}
	presentTranslation(window, false)
	if window.centers != 1 || window.shows != 1 {
		t.Fatalf("hidden translation presentation centered %d times and showed %d times", window.centers, window.shows)
	}

	window = &fakeTranslationWindow{}
	presentTranslation(window, true)
	if window.centers != 0 || window.shows != 1 {
		t.Fatalf("pinned translation presentation centered %d times and showed %d times", window.centers, window.shows)
	}
}

func TestTranslationResetUsesTheSettledServiceLayoutHeight(t *testing.T) {
	model := preview.NewModel()
	model.PrepareInputTranslation()
	model.Config.Services = []domain.ServiceInstance{
		{ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true},
		{ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "智谱翻译", Enabled: true},
	}
	now := time.Unix(20, 0)
	host := &windowHost{model: model}

	height := host.translationResetHeight(now)
	if height != model.TranslationWindowHeight(now) {
		t.Fatalf("translation reset height = %d, settled height = %d", height, model.TranslationWindowHeight(now))
	}
	if height >= preview.TranslationHeight {
		t.Fatalf("translation reset height = %d, want the compact service layout below %d", height, preview.TranslationHeight)
	}
}

func TestOCRResultWindowOpensOnlyForSuccessfulScreenshotOCR(t *testing.T) {
	previewData := &domain.OCRPreview{
		Image: domain.Image{PNG: []byte("png"), Width: 320, Height: 200},
		Text:  "识别结果",
	}
	snapshot := &domain.TaskSnapshot{
		Action: domain.ScreenshotOCR,
		State:  "succeeded",
		OCR:    &domain.OCRSummary{Text: "识别结果", ImageWidth: 320, ImageHeight: 200},
	}

	if !shouldPresentOCRResult(domain.Event{Kind: "task_done", OCRPreview: previewData}, snapshot) {
		t.Fatal("successful screenshot OCR should open the result window")
	}
	if shouldPresentOCRResult(domain.Event{Kind: "phase", OCRPreview: previewData}, snapshot) {
		t.Fatal("the result window should wait for OCR completion")
	}
	if shouldPresentOCRResult(domain.Event{Kind: "task_done"}, snapshot) {
		t.Fatal("the result window should require OCR preview image bytes")
	}
	snapshot.Action = domain.ScreenshotTranslate
	if shouldPresentOCRResult(domain.Event{Kind: "task_done", OCRPreview: previewData}, snapshot) {
		t.Fatal("screenshot translation should keep using the translation window")
	}
}
