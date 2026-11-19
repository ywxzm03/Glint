package preview

import (
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"glint/internal/domain"
	"glint/internal/providers/catalog"
	"glint/internal/settings"

	"github.com/egoist/mygo/ui"
)

func TestSettingsNavigation(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if _, ok := tester.AccessByRole(ui.RoleHeading, "通用"); !ok {
		t.Fatal("settings should open on the general page")
	}
	for _, section := range []string{"服务", "OCR", "快捷键", "关于", "通用"} {
		if err := tester.Click(section); err != nil {
			t.Fatal(err)
		}
		if _, ok := tester.AccessByRole(ui.RoleHeading, section); !ok {
			t.Fatalf("clicking %q did not open its settings page", section)
		}
	}
}

func TestSettingsPageEntersWithAFluidTranslation(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()
	if _, ok := tester.Find("settings-page-general"); !ok {
		t.Fatal("current settings page is missing its stable animation identity")
	}
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	start, ok := tester.Find("settings-page-services")
	if !ok {
		t.Fatal("services page is missing after navigation")
	}
	tester.Advance(90 * time.Millisecond)
	middle, ok := tester.Find("settings-page-services")
	if !ok {
		t.Fatal("services page disappeared while entering")
	}
	tester.Advance(180 * time.Millisecond)
	settled, ok := tester.Find("settings-page-services")
	if !ok {
		t.Fatal("services page did not settle")
	}
	if middle.Y >= start.Y {
		t.Fatalf("page Y at 90ms = %.1f, start = %.1f; want upward motion", middle.Y, start.Y)
	}
	if absFloat(settled.Y-middle.Y) < 0.1 {
		t.Fatal("page should keep moving between 90ms and the settled frame")
	}
}

func TestAddServicePageListsOnlyInitialProviders(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("添加服务"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"DeepL", "智谱翻译"} {
		if !tester.HasText(name) {
			t.Errorf("missing initial provider %q", name)
		}
	}
	if err := tester.Click("OCR 服务"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("火山 OCR") {
		t.Error("missing initial provider \"火山 OCR\"")
	}
	for _, name := range []string{"OpenAI", "macOS 系统翻译", "macOS 离线识别"} {
		if tester.HasText(name) {
			t.Errorf("out-of-scope provider %q is still listed", name)
		}
	}
}

func TestAddServicePageFiltersCategoriesAndOpensSelectedProvider(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("添加服务"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("高精度文本翻译") {
		t.Fatal("DeepL provider summary is missing")
	}
	translateTab, translateOK := tester.Find("翻译服务")
	ocrTab, ocrOK := tester.Find("OCR 服务")
	t.Logf("tabs: translate=%+v ocr=%+v", translateTab, ocrTab)
	if !translateOK || !ocrOK || translateTab.X == ocrTab.X {
		t.Fatal("service category tabs should occupy separate halves")
	}

	if err := tester.Click("OCR 服务"); err != nil {
		t.Fatal(err)
	}
	if tester.HasText("高精度文本翻译") {
		t.Fatal("translation providers should leave the OCR catalog")
	}
	if !tester.HasText("截图多语言文字识别") {
		t.Fatal("Volcengine OCR provider summary is missing")
	}
	if err := tester.Click("火山 OCR"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("Access Key") || !tester.HasText("Secret Key") {
		t.Fatal("selecting Volcengine OCR should open its configuration form")
	}
}

func TestAddServicePageUsesACompactHeaderAndRows(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("添加服务"); err != nil {
		t.Fatal(err)
	}

	title, ok := tester.Find("添加服务")
	if !ok {
		t.Fatal("add-service title is missing")
	}
	translateTab, ok := tester.Find("翻译服务")
	if !ok {
		t.Fatal("translate category is missing")
	}
	if absFloat(translateTab.Y-title.Y) > 14 || translateTab.X <= title.X {
		t.Fatalf("header title %+v and category selector %+v should share one compact row", title, translateTab)
	}
	row, ok := tester.Find("service-catalog-deepl")
	if !ok {
		t.Fatal("DeepL catalog row is missing")
	}
	if row.H > 46 {
		t.Fatalf("DeepL row height = %.1f, want 46 or less", row.H)
	}
}

func TestProviderAssetsAreHighResolutionWithTransparentCorners(t *testing.T) {
	for _, name := range []string{"zhipu", "volcengine_ocr", "deepl"} {
		t.Run(name, func(t *testing.T) {
			file, err := os.Open("assets/providers/" + name + ".png")
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			img, err := png.Decode(file)
			if err != nil {
				t.Fatal(err)
			}
			bounds := img.Bounds()
			width, height := bounds.Dx(), bounds.Dy()
			if width != height || width < 256 {
				t.Errorf("asset is %dx%d, want a square at least 256x256", width, height)
			}
			for _, p := range []image.Point{
				bounds.Min,
				{X: bounds.Max.X - 1, Y: bounds.Min.Y},
				{X: bounds.Min.X, Y: bounds.Max.Y - 1},
				bounds.Max.Sub(image.Pt(1, 1)),
			} {
				// Allow one level of rounding in the generated 8-bit alpha channel.
				if _, _, _, alpha := img.At(p.X, p.Y).RGBA(); alpha > 0x0101 {
					t.Errorf("corner %v has alpha %d, want transparent", p, alpha)
				}
			}
		})
	}
}

func absFloat(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

func TestTranslationEnterShowsDemoResult(t *testing.T) {
	model := NewModel()
	model.Draft = "Translate this sentence."
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	if tester.HasText("DeepL") {
		t.Fatal("translation result is already visible before submitting")
	}

	tester.Key(0, ui.KeyEnter)
	if !tester.HasText("DeepL") || !tester.HasText("智谱翻译") {
		t.Fatal("Enter did not reveal a translation result")
	}
}

func TestTranslationShiftEnterKeepsComposerOpen(t *testing.T) {
	model := NewModel()
	model.Draft = "First line"
	var submitted []string
	model.OnSubmit = func(text string) {
		submitted = append(submitted, text)
	}
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()
	tester.Key(ui.Shift, ui.KeyEnter)
	tester.Type("Second line")
	tester.Key(0, ui.KeyEnter)

	if len(submitted) != 1 || submitted[0] != "First line\nSecond line" {
		t.Fatalf("submitted = %#v", submitted)
	}
}

func TestTranslationTaskRendersServiceResults(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "partial",
		Phase:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "one", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: "Translated"},
			},
			{
				ServiceID: "two", ServiceName: "智谱翻译", State: "failed",
				Error: &domain.Failure{Message: "鉴权失败"},
			},
		},
	}
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	if !tester.HasText("Translated") || !tester.HasText("鉴权失败") {
		t.Fatal("translation task results should render in provider cards")
	}
}

func TestEmptyTranslationDraftKeepsEmptyState(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "running",
		Phase:  "draft",
	}
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	if !tester.HasText("输入文字后按 Enter") {
		t.Fatal("empty translation draft is missing its empty state")
	}
	if tester.HasText("正在翻译…") {
		t.Fatal("empty translation draft rendered a pending result")
	}
}

func TestTranslationResultCardsGrowWithStreamingText(t *testing.T) {
	model := NewModel()
	shortText := "短句"
	longText := strings.Repeat("这是一段持续返回的流式翻译内容，", 12)
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "partial",
		Phase:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "short", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: shortText},
			},
			{
				ServiceID: "long", ServiceName: "智谱翻译", State: "running",
				PartialText: longText,
			},
		},
	}
	tester := ui.NewTesterWith(
		model.TranslationView,
		TranslationWidth,
		TranslationMaxHeight,
		ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}},
	)

	short, ok := tester.Find("translation-result-short")
	if !ok {
		t.Fatal("short result card is missing")
	}
	long, ok := tester.Find("translation-result-long")
	if !ok {
		t.Fatal("long result card is missing")
	}
	if long.H <= short.H+20 {
		t.Fatalf("long result card height = %.1f, short = %.1f; want a taller card", long.H, short.H)
	}
}

func TestTranslationWindowHeightTracksStreamingText(t *testing.T) {
	short := &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		Results: []domain.ServiceResult{
			{ServiceID: "deepl", ServiceName: "DeepL", State: "running", PartialText: "Short"},
		},
	}
	long := &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		Results: []domain.ServiceResult{
			{
				ServiceID: "zhipu", ServiceName: "智谱翻译", State: "running",
				PartialText: strings.Repeat("流式输出会逐步撑开翻译窗口。", 30),
			},
		},
	}

	shortHeight := TranslationWindowHeight(short)
	longHeight := TranslationWindowHeight(long)
	if shortHeight != TranslationHeight {
		t.Fatalf("short translation window height = %d, want %d", shortHeight, TranslationHeight)
	}
	if longHeight <= shortHeight {
		t.Fatalf("long translation window height = %d, want more than %d", longHeight, shortHeight)
	}
	if longHeight > TranslationMaxHeight {
		t.Fatalf("translation window height = %d, exceeds cap %d", longHeight, TranslationMaxHeight)
	}
}

func TestTranslationPinToggles(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	if err := tester.Click("固定窗口"); err != nil {
		t.Fatal(err)
	}
	if !model.Pinned {
		t.Fatal("pin button should keep the translation window visible")
	}
}

func TestServiceEditorAddsConfiguredInstance(t *testing.T) {
	model := NewModel()
	definition, ok := catalog.Definition("deepl")
	if !ok {
		t.Fatal("missing DeepL definition")
	}

	model.beginNewService(definition)
	model.ServiceOptions["endpoint"] = "https://api.deepl.com/v2/translate"
	model.saveService()

	if len(model.Config.Services) != 1 {
		t.Fatalf("services = %+v", model.Config.Services)
	}
	added := model.Config.Services[0]
	if added.ProviderID != "deepl" || !added.Enabled {
		t.Fatalf("added service = %+v", added)
	}
}

func TestServiceEditorKeepsAndReloadsSavedSecret(t *testing.T) {
	model := NewModel()
	definition, ok := catalog.Definition("deepl")
	if !ok {
		t.Fatal("missing DeepL definition")
	}
	model.OnSaveService = func(service domain.ServiceInstance, _ map[string]string) (settings.Config, error) {
		service.SecretRef = "services/deepl/live"
		cfg := model.Config
		cfg.Services = []domain.ServiceInstance{service}
		return cfg, nil
	}
	model.OnLoadServiceSecrets = func(domain.ServiceInstance) (map[string]string, error) {
		return map[string]string{"api_key": "saved-secret"}, nil
	}

	model.beginNewService(definition)
	model.SecretValues["api_key"] = "saved-secret"
	model.SecretChanged["api_key"] = true
	model.saveService()

	if !model.ServiceEditing {
		t.Fatal("saving should keep the service editor open")
	}
	if got := model.SecretValues["api_key"]; got != "saved-secret" {
		t.Fatalf("saved secret = %q", got)
	}

	saved := model.Config.Services[0]
	model.closeServiceEditor()
	model.beginService(saved)
	if got := model.SecretValues["api_key"]; got != "saved-secret" {
		t.Fatalf("reloaded secret = %q", got)
	}
}

func TestServiceEditorRequiresNewSecretWhenSavedCredentialIsMissing(t *testing.T) {
	model := NewModel()
	model.OnLoadServiceSecrets = func(domain.ServiceInstance) (map[string]string, error) {
		return nil, errors.New("credential missing")
	}
	model.beginService(domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: "zhipu",
		Name:       "智谱翻译",
		Enabled:    true,
		SecretRef:  "services/zhipu/missing",
		Options:    map[string]json.RawMessage{},
	})

	if model.ServiceDraft.SecretRef != "" {
		t.Fatal("missing credentials must not leave a stale secret reference")
	}
	if !strings.Contains(model.SettingsNotice, "重新输入") {
		t.Fatalf("settings notice = %q", model.SettingsNotice)
	}
}

func TestSecretFieldEyeTogglesPasswordRendering(t *testing.T) {
	model := NewModel()
	model.OnLoadServiceSecrets = func(domain.ServiceInstance) (map[string]string, error) {
		return map[string]string{"api_key": "saved-secret"}, nil
	}
	model.beginService(domain.ServiceInstance{
		ID:         "deepl",
		ProviderID: "deepl",
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/live",
		Options:    map[string]json.RawMessage{"endpoint": json.RawMessage(`"https://api-free.deepl.com/v2/translate"`)},
	})
	model.Section = SectionServices
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	field, ok := tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok || !field.Password {
		t.Fatal("API key should start masked")
	}
	if err := tester.Click("显示 API Key"); err != nil {
		t.Fatal(err)
	}
	field, ok = tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok || field.Password {
		t.Fatal("API key should be visible after clicking the eye")
	}
	if err := tester.Click("隐藏 API Key"); err != nil {
		t.Fatal(err)
	}
	field, ok = tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok || !field.Password {
		t.Fatal("API key should be masked again")
	}
}

func TestServiceValidationButtonReportsSuccess(t *testing.T) {
	model := NewModel()
	definition, ok := catalog.Definition("deepl")
	if !ok {
		t.Fatal("missing DeepL definition")
	}
	var token int
	var gotService domain.ServiceInstance
	var gotSecrets map[string]string
	model.OnValidateService = func(service domain.ServiceInstance, secrets map[string]string, startedToken int) {
		gotService = service
		gotSecrets = secrets
		token = startedToken
	}
	model.beginNewService(definition)
	model.SecretValues["api_key"] = "secret"
	model.SecretChanged["api_key"] = true
	model.Section = SectionServices
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("验证"); err != nil {
		t.Fatal(err)
	}
	if gotService.ProviderID != "deepl" || gotSecrets["api_key"] != "secret" {
		t.Fatalf("validation request = %+v, secrets = %#v", gotService, gotSecrets)
	}
	if !model.ServiceValidating {
		t.Fatal("validation should be pending")
	}

	model.FinishServiceValidation(token, nil)
	tester.Frame()
	if model.ServiceValidating || !model.ServiceValidationOK {
		t.Fatal("validation should finish successfully")
	}
	if !tester.HasText("验证通过") {
		t.Fatal("validation success is missing")
	}
}

func TestServiceValidationSuccessPersistsUnsavedCredentials(t *testing.T) {
	model := NewModel()
	definition, ok := catalog.Definition("zhipu")
	if !ok {
		t.Fatal("missing Zhipu definition")
	}
	var token int
	saveCount := 0
	model.OnValidateService = func(_ domain.ServiceInstance, _ map[string]string, startedToken int) {
		token = startedToken
	}
	model.OnSaveService = func(service domain.ServiceInstance, secrets map[string]string) (settings.Config, error) {
		saveCount++
		service.SecretRef = "services/zhipu/saved"
		if secrets["api_key"] != "secret" {
			t.Fatalf("saved secrets = %#v", secrets)
		}
		cfg := model.Config
		cfg.Services = []domain.ServiceInstance{service}
		return cfg, nil
	}

	model.beginNewService(definition)
	model.SecretValues["api_key"] = "secret"
	model.SecretChanged["api_key"] = true
	model.beginServiceValidation()
	if saveCount != 0 {
		t.Fatal("validation should persist only after it succeeds")
	}

	model.FinishServiceValidation(token, nil)
	if saveCount != 1 {
		t.Fatalf("save count = %d, want 1", saveCount)
	}
	if got := model.ServiceDraft.SecretRef; got != "services/zhipu/saved" {
		t.Fatalf("saved secret reference = %q", got)
	}
	if !model.ServiceValidationOK {
		t.Fatal("successful validation was lost after saving")
	}
}

func TestServiceEditorBackReturnsWithoutRenderingClearedDraft(t *testing.T) {
	model := NewModel()
	definition, ok := catalog.Definition("deepl")
	if !ok {
		t.Fatal("missing DeepL definition")
	}
	model.Section = SectionServices
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if model.ServiceEditing || model.ServiceDraft != nil {
		t.Fatal("back should close the service editor")
	}
	if !tester.HasText("添加服务") {
		t.Fatal("back should return to the services page")
	}
}

func TestDeletingSelectedServiceClearsSelections(t *testing.T) {
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{
		{
			ID:         "deepl",
			ProviderID: "deepl",
			Name:       "DeepL",
			Enabled:    true,
			Options:    map[string]json.RawMessage{},
		},
		{
			ID:         "volcengine-ocr",
			ProviderID: "volcengine-ocr",
			Name:       "火山 OCR",
			Enabled:    true,
			Options:    map[string]json.RawMessage{},
		},
	}
	cfg.PreferredTranslationServiceID = "deepl"
	cfg.OCRServiceID = "volcengine-ocr"
	model.SetConfig(cfg)
	model.beginService(cfg.Services[0])

	model.deleteService()

	if model.Config.PreferredTranslationServiceID != "" {
		t.Fatalf("preferred service = %q, want empty", model.Config.PreferredTranslationServiceID)
	}
	if len(model.Config.Services) != 1 || model.Config.Services[0].ID != "volcengine-ocr" ||
		model.Config.OCRServiceID != "volcengine-ocr" {
		t.Fatalf("services after delete = %+v", model.Config.Services)
	}
}
