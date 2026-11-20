package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"glint/internal/domain"
	"glint/internal/preview"
	"glint/internal/providers/catalog"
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
		MacOS struct {
			InfoPlist struct {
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
}

type recordingTranslator struct {
	requests chan domain.TranslateRequest
}

func (r recordingTranslator) Translate(_ context.Context, req domain.TranslateRequest, _ domain.ServiceInstance, _ func(string)) (domain.Translation, error) {
	r.requests <- req
	return domain.Translation{Text: "Übersetzt", Target: req.Target}, nil
}

func TestInputTranslationUsesTheLanguagesSelectedInTheWindow(t *testing.T) {
	translator := recordingTranslator{requests: make(chan domain.TranslateRequest, 1)}
	a := &appWindow{model: preview.NewModel(), workflow: workflow.New(workflow.Config{
		Options: func() workflow.QueryOptions {
			return workflow.QueryOptions{Services: []domain.ServiceInstance{{ID: "one", Enabled: true}}}
		},
		Translators: func(domain.ServiceInstance) (workflow.Translator, error) { return translator, nil },
	})}
	t.Cleanup(a.workflow.Close)
	a.model.OnSubmit = a.submitInput
	a.model.Draft = "こんにちは"
	tester := ui.NewTester(a.model.TranslationView, preview.TranslationWidth, preview.TranslationHeight)
	if !tester.HasText("自动检测") || !tester.HasText("简体中文") {
		t.Fatal("the language bar should start on automatic detection and simplified Chinese")
	}
	for _, choice := range []struct{ button, automatic, language string }{
		{"源语言", "自动检测", "日语  Japanese"},
		{"目标语言", "自动选择", "德语  German"},
	} {
		if err := tester.Click(choice.button); err != nil {
			t.Fatal(err)
		}
		menu := tester.Menu()
		if len(menu) != 15 || menu[0] != choice.automatic || menu[len(menu)-1] != "阿拉伯语  Arabic" {
			t.Fatalf("%s menu = %q, want the automatic option and the 14 supported languages", choice.button, menu)
		}
		if menu[3] != "中文繁体  Traditional Chinese" {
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

func TestValidateServiceRequiresSecretForNewInstance(t *testing.T) {
	definition, ok := catalog.Definition("zhipu")
	if !ok {
		t.Fatal("missing Zhipu definition")
	}
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: "zhipu",
		Name:       "智谱翻译",
		Enabled:    true,
		Options: map[string]json.RawMessage{
			"endpoint": json.RawMessage(`"https://open.bigmodel.cn/api/paas/v4/chat/completions"`),
			"model":    json.RawMessage(`"gpt-test"`),
		},
	}

	if err := validateService(definition, service, nil); err == nil {
		t.Fatal("missing API key should reject the service")
	}
	if err := validateService(definition, service, map[string]string{"api_key": "secret"}); err != nil {
		t.Fatalf("valid service rejected: %v", err)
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
		{ID: "deepl", ProviderID: "deepl", Name: "DeepL", Enabled: true},
		{ID: "zhipu", ProviderID: "zhipu", Name: "智谱翻译", Enabled: true},
	}
	now := time.Unix(20, 0)
	app := &appWindow{model: model}

	height := app.translationResetHeight(now)
	if height != model.TranslationWindowHeight(now) {
		t.Fatalf("translation reset height = %d, settled height = %d", height, model.TranslationWindowHeight(now))
	}
	if height >= preview.TranslationHeight {
		t.Fatalf("translation reset height = %d, want the compact service layout below %d", height, preview.TranslationHeight)
	}
}

func TestAppDeactivationOnlyHidesUnpinnedTranslation(t *testing.T) {
	window := &fakeTranslationWindow{visible: true}
	hideUnpinnedWindow(window, false)
	if window.hides != 1 || window.visible {
		t.Fatalf("unpinned window hide count = %d, visible = %v", window.hides, window.visible)
	}

	window = &fakeTranslationWindow{visible: true}
	hideUnpinnedWindow(window, true)
	if window.hides != 0 || !window.visible {
		t.Fatalf("pinned window hide count = %d, visible = %v", window.hides, window.visible)
	}
}

func TestOCRResultWindowOpensOnlyForSuccessfulScreenshotOCR(t *testing.T) {
	ocr := &domain.OCRResult{
		Image: domain.Image{PNG: []byte("png"), Width: 320, Height: 200},
		Text:  "识别结果",
	}
	snapshot := &domain.TaskSnapshot{
		Action: domain.ScreenshotOCR,
		State:  "succeeded",
		OCR:    ocr,
	}

	if !shouldPresentOCRResult("task_done", snapshot) {
		t.Fatal("successful screenshot OCR should open the result window")
	}
	if shouldPresentOCRResult("phase", snapshot) {
		t.Fatal("the result window should wait for OCR completion")
	}
	snapshot.Action = domain.ScreenshotTranslate
	if shouldPresentOCRResult("task_done", snapshot) {
		t.Fatal("screenshot translation should keep using the translation window")
	}
}

func TestValidateServiceRequiresAllSecretsWhenReplacingCredentials(t *testing.T) {
	definition, ok := catalog.Definition("volcengine-ocr")
	if !ok {
		t.Fatal("missing Volcengine OCR definition")
	}
	service := domain.ServiceInstance{
		ID:         "volcengine-ocr",
		ProviderID: "volcengine-ocr",
		Name:       "火山 OCR",
		SecretRef:  "services/volcengine-ocr/old",
		Options: map[string]json.RawMessage{
			"region":   json.RawMessage(`"cn-north-1"`),
			"endpoint": json.RawMessage(`"https://visual.volcengineapi.com"`),
		},
	}

	if err := validateService(definition, service, nil); err != nil {
		t.Fatalf("unchanged credentials should be accepted: %v", err)
	}
	if err := validateService(
		definition,
		service,
		map[string]string{"access_key": "new-access"},
	); err == nil {
		t.Fatal("partial credential replacement should be rejected")
	}
	if err := validateService(
		definition,
		service,
		map[string]string{"access_key": "new-access", "secret_key": "new-secret"},
	); err != nil {
		t.Fatalf("complete credential replacement rejected: %v", err)
	}
}

func TestSaveServiceRemovesNewSecretWhenConfigCommitFails(t *testing.T) {
	store, err := settings.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initial, err := store.Save(settings.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	app := &appWindow{store: store}
	app.setConfig(initial)
	concurrent := initial
	concurrent.Theme = "light"
	if _, err := store.Save(concurrent); err != nil {
		t.Fatal(err)
	}

	var writtenRef string
	var deletedRef string
	app.runtime = &runtimeServices{
		WriteCredential: func(_ context.Context, ref string, _ map[string]string) error {
			writtenRef = ref
			return nil
		},
		ReadCredential: func(_ context.Context, _ string) (map[string]string, error) {
			return map[string]string{"api_key": "secret"}, nil
		},
		DeleteCredential: func(_ context.Context, ref string) error {
			deletedRef = ref
			return nil
		},
	}
	service := domain.ServiceInstance{
		ID:         "deepl",
		ProviderID: "deepl",
		Name:       "DeepL",
		Enabled:    true,
		Options: map[string]json.RawMessage{
			"endpoint": json.RawMessage(`"https://api.deepl.com/v2/translate"`),
			"model":    json.RawMessage(`"default"`),
		},
	}

	_, err = app.saveService(service, map[string]string{"api_key": "secret"})
	if !errors.Is(err, settings.ErrRevisionConflict) {
		t.Fatalf("error = %v, want ErrRevisionConflict", err)
	}
	if writtenRef == "" || deletedRef != writtenRef {
		t.Fatalf("credential cleanup = written %q, deleted %q", writtenRef, deletedRef)
	}
	if got := app.currentConfig(); got.Revision != initial.Revision ||
		got.Theme != initial.Theme {
		t.Fatalf("config changed after failed commit: %+v", got)
	}
}

func TestSaveServicePreservesExistingSecretRefWithoutReplacement(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := settings.DefaultConfig()
	cfg.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: "deepl",
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/existing",
		Options: map[string]json.RawMessage{
			"endpoint": json.RawMessage(`"https://api.deepl.com/v2/translate"`),
			"model":    json.RawMessage(`"default"`),
		},
	}}
	cfg.PreferredTranslationServiceID = "deepl"
	initial, err := store.Save(cfg)
	if err != nil {
		t.Fatal(err)
	}

	app := &appWindow{store: store}
	app.setConfig(initial)
	app.runtime = &runtimeServices{
		WriteCredential: func(context.Context, string, map[string]string) error {
			t.Fatal("saving non-secret fields must not rotate credentials")
			return nil
		},
	}
	service := initial.Services[0]
	service.SecretRef = ""

	saved, err := app.saveService(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Services[0].SecretRef; got != "services/deepl/existing" {
		t.Fatalf("secret ref = %q", got)
	}

	reopened, err := settings.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := reopened.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.Services[0].SecretRef; got != "services/deepl/existing" {
		t.Fatalf("persisted secret ref = %q", got)
	}
}

func TestSaveServiceVerifiesCredentialBeforeCommittingConfig(t *testing.T) {
	store, err := settings.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initial, err := store.Save(settings.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	var deletedRef string
	app := &appWindow{store: store}
	app.setConfig(initial)
	app.runtime = &runtimeServices{
		WriteCredential: func(context.Context, string, map[string]string) error {
			return nil
		},
		ReadCredential: func(context.Context, string) (map[string]string, error) {
			return nil, errors.New("credential missing")
		},
		DeleteCredential: func(_ context.Context, ref string) error {
			deletedRef = ref
			return nil
		},
	}
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: "zhipu",
		Name:       "智谱翻译",
		Enabled:    true,
		Options: map[string]json.RawMessage{
			"endpoint": json.RawMessage(`"https://open.bigmodel.cn/api/paas/v4/chat/completions"`),
			"model":    json.RawMessage(`"glm-4-flash"`),
		},
	}

	if _, err := app.saveService(service, map[string]string{"api_key": "secret"}); err == nil {
		t.Fatal("unreadable credential must reject the config commit")
	}
	if deletedRef == "" {
		t.Fatal("unreadable new credential was not removed")
	}
	if got := app.currentConfig(); len(got.Services) != 0 {
		t.Fatalf("config changed after credential readback failed: %+v", got)
	}
}

func TestServiceCredentialSurvivesSettingsStoreReopen(t *testing.T) {
	dir := t.TempDir()
	firstStore, err := settings.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := firstStore.Save(settings.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	credentials := map[string]map[string]string{}
	runtime := &runtimeServices{
		WriteCredential: func(_ context.Context, ref string, values map[string]string) error {
			credentials[ref] = values
			return nil
		},
		ReadCredential: func(_ context.Context, ref string) (map[string]string, error) {
			values, ok := credentials[ref]
			if !ok {
				return nil, errors.New("credential missing")
			}
			return values, nil
		},
		DeleteCredential: func(_ context.Context, ref string) error {
			delete(credentials, ref)
			return nil
		},
	}
	first := &appWindow{store: firstStore, runtime: runtime}
	first.setConfig(initial)
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: "zhipu",
		Name:       "智谱翻译",
		Enabled:    true,
		Options: map[string]json.RawMessage{
			"endpoint": json.RawMessage(`"https://open.bigmodel.cn/api/paas/v4/chat/completions"`),
			"model":    json.RawMessage(`"glm-4-flash"`),
		},
	}
	if _, err := first.saveService(service, map[string]string{"api_key": "secret"}); err != nil {
		t.Fatal(err)
	}

	reopened, err := settings.OpenStore(filepath.Clean(dir))
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := reopened.Load()
	if err != nil {
		t.Fatal(err)
	}
	second := &appWindow{
		store:   reopened,
		runtime: runtime,
	}
	second.setConfig(loaded)
	values, err := second.loadServiceSecrets(loaded.Services[0])
	if err != nil {
		t.Fatal(err)
	}
	if values["api_key"] != "secret" {
		t.Fatalf("reloaded credential = %#v", values)
	}
}
