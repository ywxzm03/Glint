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
	"glint/internal/settings"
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
func (recordingTranslationUI) ocrWindowFocused() bool           { return false }
func (recordingTranslationUI) pinOCRResult()                    {}
func (recordingTranslationUI) retainOCRForTranslation()         {}
func (recordingTranslationUI) showTranslation()                 {}
func (recordingTranslationUI) showOCRPending(domain.Image, *ui.Bitmap)  {}
func (recordingTranslationUI) showOCRResult(domain.OCRPreview, *ui.Bitmap) {}
func (recordingTranslationUI) showOCRFailure(domain.Failure)            {}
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
		var menu []string
		for _, node := range tester.Access().Nodes {
			if node.Role == ui.RoleMenuItem {
				menu = append(menu, node.Label)
			}
		}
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
		for range len(menu) {
			if tester.Focused(choice.language) {
				break
			}
			tester.Key(0, ui.KeyDown)
		}
		if err := tester.Click(choice.language); err != nil {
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
	bounds  mygo.Rectangle
	centers int
	shows   int
	hides   int
}

func (w *fakeTranslationWindow) IsVisible() bool        { return w.visible }
func (w *fakeTranslationWindow) Center()                { w.centers++ }
func (w *fakeTranslationWindow) Bounds() mygo.Rectangle { return w.bounds }
func (w *fakeTranslationWindow) SetPosition(x, y int) {
	w.bounds.X, w.bounds.Y = x, y
}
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

func TestPresentTranslationOnCursorDisplay(t *testing.T) {
	original := mygo.Rectangle{X: 527, Y: 172, Width: 416, Height: 280}
	workArea := func() mygo.Rectangle {
		return mygo.Rectangle{X: -1920, Y: 140, Width: 1920, Height: 1020}
	}
	tests := []struct {
		name    string
		visible bool
		pinned  bool
		wantX   int
		wantY   int
	}{
		{name: "hidden", wantX: -1168, wantY: 510},
		{name: "visible", visible: true, wantX: original.X, wantY: original.Y},
		{name: "pinned", pinned: true, wantX: original.X, wantY: original.Y},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window := &fakeTranslationWindow{visible: tt.visible, bounds: original}
			presentTranslation(window, tt.pinned, settings.TranslationWindowPositionCenter, func() (mygo.Point, mygo.Rectangle, bool) {
				return mygo.Point{}, workArea(), false
			})
			want := original
			want.X, want.Y = tt.wantX, tt.wantY
			if window.bounds != want || window.shows != 1 {
				t.Fatalf("bounds = %+v, shows = %d, want bounds %+v and one show", window.bounds, window.shows, want)
			}
		})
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

type ocrSelectionTestUI struct {
	recordingTranslationUI
	ocrFocused bool
	events     chan string
}

func (u *ocrSelectionTestUI) updateTranslation(fn func()) { fn() }
func (u *ocrSelectionTestUI) ocrWindowFocused() bool      { return u.ocrFocused }
func (u *ocrSelectionTestUI) pinOCRResult()               { u.events <- "pin" }
func (u *ocrSelectionTestUI) retainOCRForTranslation()    { u.events <- "retain" }
func (u *ocrSelectionTestUI) showTranslation()            { u.events <- "show" }

type staticSelectionReader struct {
	text string
	err  error
}

func (r staticSelectionReader) ReadSelection(context.Context, string) (string, error) {
	return r.text, r.err
}

func TestSelectionWithoutTextOpensCleanInputWindow(t *testing.T) {
	model := preview.NewModel()
	cfg := model.Config
	cfg.OCRPinOnSelectionTranslate = true
	model.SetConfig(cfg)
	model.Draft = "stale text"
	uiStub := &ocrSelectionTestUI{
		ocrFocused: true,
		events:     make(chan string, 4),
	}
	controller := newTranslationController(
		model,
		uiStub,
		func() string { return "42" },
		workflow.Ports{
			Selection: staticSelectionReader{err: domain.ErrNoSelection},
		},
	)
	t.Cleanup(controller.Close)

	controller.OpenSelection()

	select {
	case ev := <-uiStub.events:
		if ev != "show" {
			t.Fatalf("first UI event = %q, want show without OCR pin/retain", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for translation window to show")
	}
	select {
	case extra := <-uiStub.events:
		t.Fatalf("unexpected extra UI event = %q", extra)
	case <-time.After(40 * time.Millisecond):
	}
	if model.Draft != "" {
		t.Fatalf("draft = %q, want empty", model.Draft)
	}
	if model.Task == nil || model.Task.Phase != "draft" || model.Task.Error != nil || len(model.Task.Results) != 0 {
		t.Fatalf("task = %+v, want clean draft task without error", model.Task)
	}
}

func TestSelectionTranslationFromOCRWindowPreservesOrPinsOCR(t *testing.T) {
	cases := []struct {
		name       string
		ocrFocused bool
		autoPin    bool
		want       []string
	}{
		{name: "from OCR default off retains window", ocrFocused: true, autoPin: false, want: []string{"retain", "show"}},
		{name: "from OCR auto pin on pins window", ocrFocused: true, autoPin: true, want: []string{"pin", "show"}},
		{name: "from external app does not touch OCR", ocrFocused: false, autoPin: true, want: []string{"show"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := preview.NewModel()
			cfg := model.Config
			cfg.OCRPinOnSelectionTranslate = tc.autoPin
			model.SetConfig(cfg)
			uiStub := &ocrSelectionTestUI{
				ocrFocused: tc.ocrFocused,
				events:     make(chan string, 8),
			}
			translator := recordingTranslator{requests: make(chan domain.TranslateRequest, 1)}
			controller := newTranslationController(
				model,
				uiStub,
				func() string { return "ocr-pid" },
				workflow.Ports{
					Selection: staticSelectionReader{text: "hello"},
					Options: func() workflow.QueryOptions {
						return workflow.QueryOptions{Services: []domain.ServiceInstance{{ID: "deepl", Enabled: true}}}
					},
					Translators: func(domain.ServiceInstance) (workflow.Translator, error) { return translator, nil },
				},
			)
			t.Cleanup(controller.Close)

			controller.OpenSelection()

			var got []string
			for len(got) < len(tc.want) {
				select {
				case ev := <-uiStub.events:
					got = append(got, ev)
				case <-time.After(2 * time.Second):
					t.Fatalf("timed out waiting for UI events; got %v, want %v", got, tc.want)
				}
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("events = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

type ocrBitmapTestUI struct {
	recordingTranslationUI
	bitmaps chan *ui.Bitmap
}

func (u *ocrBitmapTestUI) updateTranslation(fn func()) { fn() }
func (u *ocrBitmapTestUI) showOCRResult(_ domain.OCRPreview, bitmap *ui.Bitmap) {
	u.bitmaps <- bitmap
}

type phasedOCRCapture struct {
	pngBytes []byte
}

func (c phasedOCRCapture) Run(
	_ context.Context,
	_ domain.ServiceInstance,
	onRecognize func(domain.Image),
) (domain.OCRResult, error) {
	img := domain.Image{PNG: c.pngBytes, Width: 2, Height: 2}
	if onRecognize != nil {
		onRecognize(img)
	}
	return domain.OCRResult{Image: img, Text: "Hello"}, nil
}

func TestScreenshotOCRPredecodesBitmapBeforeTaskDone(t *testing.T) {
	model := preview.NewModel()
	uiStub := &ocrBitmapTestUI{bitmaps: make(chan *ui.Bitmap, 1)}
	ocrService := domain.ServiceInstance{ID: "ocr", ProviderID: domain.ProviderVolcengineOCR, Enabled: true}
	pngBytes := trayIconPNG
	controller := newTranslationController(
		model,
		uiStub,
		func() string { return "" },
		workflow.Ports{
			Options: func() workflow.QueryOptions {
				return workflow.QueryOptions{OCRService: &ocrService}
			},
			Capture: phasedOCRCapture{pngBytes: pngBytes},
		},
	)
	t.Cleanup(controller.Close)

	controller.OpenScreenshotOCR()

	select {
	case bitmap := <-uiStub.bitmaps:
		if bitmap == nil {
			t.Fatal("expected predecoded OCR bitmap on task_done")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for OCR result")
	}
}

type ocrPhaseTestUI struct {
	recordingTranslationUI
	model   *preview.Model
	pending chan *ui.Bitmap
	results chan domain.OCRPreview
	failed  chan domain.Failure
	shown   chan string
}

func (u *ocrPhaseTestUI) updateTranslation(fn func()) { fn() }
func (u *ocrPhaseTestUI) showOCRPending(img domain.Image, bitmap *ui.Bitmap) {
	_ = u.model.BeginOCRPreviewWithBitmap(img, bitmap)
	u.pending <- bitmap
}
func (u *ocrPhaseTestUI) showOCRResult(res domain.OCRPreview, bitmap *ui.Bitmap) {
	_ = u.model.SetOCRPreviewWithBitmap(res, bitmap)
	u.results <- res
}
func (u *ocrPhaseTestUI) showOCRFailure(failure domain.Failure) {
	u.model.FailOCRPreview(failure)
	u.failed <- failure
}
func (u *ocrPhaseTestUI) showTranslation() {
	phase := ""
	if u.model.Task != nil {
		phase = u.model.Task.Phase
	}
	u.shown <- phase
}

type gatedOCRCapture struct {
	pngBytes []byte
	release  chan struct{}
	err      error
}

func (c gatedOCRCapture) Run(
	ctx context.Context,
	_ domain.ServiceInstance,
	onRecognize func(domain.Image),
) (domain.OCRResult, error) {
	img := domain.Image{PNG: c.pngBytes, Width: 2, Height: 2}
	if onRecognize != nil {
		onRecognize(img)
	}
	select {
	case <-c.release:
		if c.err != nil {
			return domain.OCRResult{}, c.err
		}
		return domain.OCRResult{Image: img, Text: "Hello"}, nil
	case <-ctx.Done():
		return domain.OCRResult{}, ctx.Err()
	}
}

func TestScreenshotOCRShowsPendingBeforeRecognitionFinishesAndHandlesFailure(t *testing.T) {
	ocrService := domain.ServiceInstance{ID: "ocr", ProviderID: domain.ProviderVolcengineOCR, Enabled: true}
	model := preview.NewModel()
	uiStub := &ocrPhaseTestUI{
		model:   model,
		pending: make(chan *ui.Bitmap, 1),
		results: make(chan domain.OCRPreview, 1),
		failed:  make(chan domain.Failure, 1),
		shown:   make(chan string, 4),
	}
	release := make(chan struct{})
	controller := newTranslationController(
		model,
		uiStub,
		func() string { return "" },
		workflow.Ports{
			Options: func() workflow.QueryOptions {
				return workflow.QueryOptions{OCRService: &ocrService}
			},
			Capture: gatedOCRCapture{
				pngBytes: trayIconPNG,
				release:  release,
				err:      domain.NewFailureError("ocr_no_text", "截图中没有识别到文字", false),
			},
		},
	)
	t.Cleanup(controller.Close)

	controller.OpenScreenshotOCR()

	select {
	case bitmap := <-uiStub.pending:
		if bitmap == nil || !model.IsOCRRecognizing() {
			t.Fatal("expected pending OCR window while recognition is in flight")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pending OCR preview")
	}

	close(release)
	select {
	case failure := <-uiStub.failed:
		if failure.Code != "ocr_no_text" {
			t.Fatalf("failure = %+v, want ocr_no_text", failure)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for OCR failure presentation")
	}
}

func TestScreenshotTranslateShowsWindowDuringOCRPhase(t *testing.T) {
	ocrService := domain.ServiceInstance{ID: "ocr", ProviderID: domain.ProviderVolcengineOCR, Enabled: true}
	model := preview.NewModel()
	uiStub := &ocrPhaseTestUI{
		model:   model,
		pending: make(chan *ui.Bitmap, 1),
		results: make(chan domain.OCRPreview, 1),
		failed:  make(chan domain.Failure, 1),
		shown:   make(chan string, 4),
	}
	release := make(chan struct{})
	translator := recordingTranslator{requests: make(chan domain.TranslateRequest, 1)}
	controller := newTranslationController(
		model,
		uiStub,
		func() string { return "" },
		workflow.Ports{
			Options: func() workflow.QueryOptions {
				return workflow.QueryOptions{
					OCRService: &ocrService,
					Services:   []domain.ServiceInstance{{ID: "deepl", Enabled: true}},
				}
			},
			Capture:     gatedOCRCapture{pngBytes: trayIconPNG, release: release},
			Translators: func(domain.ServiceInstance) (workflow.Translator, error) { return translator, nil },
		},
	)
	t.Cleanup(controller.Close)

	controller.OpenScreenshotTranslation()

	select {
	case phase := <-uiStub.shown:
		if phase != "ocr" || !model.IsScreenshotRecognizing() {
			t.Fatalf("first showTranslation phase = %q, recognizing = %v; want ocr", phase, model.IsScreenshotRecognizing())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for translation window during OCR phase")
	}

	close(release)
	select {
	case req := <-translator.requests:
		if req.Text != "Hello" {
			t.Fatalf("translated text = %q, want Hello", req.Text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for translation after OCR")
	}
}
