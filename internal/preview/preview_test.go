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
	for _, section := range []string{"服务", "OCR", "关于", "通用"} {
		if err := tester.Click(section); err != nil {
			t.Fatal(err)
		}
		if _, ok := tester.AccessByRole(ui.RoleHeading, section); !ok {
			t.Fatalf("clicking %q did not open its settings page", section)
		}
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "快捷键"); ok {
		t.Fatal("dedicated shortcuts navigation should be removed")
	}
}

func TestOCRPageOmitsProviderLanguageSetting(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("OCR"); err != nil {
		t.Fatal(err)
	}
	if tester.HasText("识别语言") {
		t.Fatal("OCR page should not expose a setting the provider does not use")
	}
}

func TestSettingsNavigationSelectionSlides(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()
	selector, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("settings navigation is missing its selection indicator")
	}
	general, ok := tester.AccessByRole(ui.RoleButton, "通用")
	if !ok {
		t.Fatal("general navigation item is missing")
	}
	if absFloat(selector.Y-general.Bounds.Y) > 0.5 || absFloat(selector.H-general.Bounds.H) > 0.5 {
		t.Fatalf("selection indicator = %+v, general item = %+v", selector, general.Bounds)
	}
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	services, ok := tester.AccessByRole(ui.RoleButton, "服务")
	if !ok {
		t.Fatal("services navigation item is missing")
	}
	tester.Advance(80 * time.Millisecond)
	middle, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator disappeared while moving")
	}
	if middle.Y <= selector.Y || middle.Y >= services.Bounds.Y {
		t.Fatalf("selection indicator at 80ms = %.1f, start = %.1f, end = %.1f",
			middle.Y, selector.Y, services.Bounds.Y)
	}
	tester.Advance(200 * time.Millisecond)
	settled, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator did not settle")
	}
	if absFloat(settled.Y-services.Bounds.Y) > 0.5 {
		t.Fatalf("selection indicator settled at %.1f, services item at %.1f", settled.Y, services.Bounds.Y)
	}
	if err := tester.Click("OCR"); err != nil {
		t.Fatal(err)
	}
	ocr, ok := tester.AccessByRole(ui.RoleButton, "OCR")
	if !ok {
		t.Fatal("OCR navigation item is missing")
	}
	tester.Advance(80 * time.Millisecond)
	moving, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator disappeared on the next move")
	}
	if moving.Y <= settled.Y || moving.Y >= ocr.Bounds.Y {
		t.Fatalf("selection indicator at 80ms = %.1f, start = %.1f, end = %.1f",
			moving.Y, settled.Y, ocr.Bounds.Y)
	}
}

func TestTranslationComposerUsesTallerInput(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()
	composer, ok := tester.Find("translation-input-shell")
	if !ok {
		t.Fatal("translation composer is missing its stable identity")
	}
	if composer.H <= 68 {
		t.Fatalf("translation composer height = %.1f, want more than 68", composer.H)
	}
}

func TestTranslationComposerGrowsWithDraftAndStopsAtScrollLimit(t *testing.T) {
	emptyModel := NewModel()
	emptyTester := ui.NewTester(emptyModel.TranslationView, TranslationWidth, TranslationMaxHeight)
	emptyTester.Frame()
	emptyTester.Frame()
	empty, ok := emptyTester.Find("translation-input-shell")
	if !ok {
		t.Fatal("translation composer is missing")
	}

	grownModel := NewModel()
	grownModel.Draft = strings.Repeat("需要自适应高度的输入内容，", 12)
	grownTester := ui.NewTester(grownModel.TranslationView, TranslationWidth, TranslationMaxHeight)
	grownTester.Frame()
	grownTester.Frame()
	grown, ok := grownTester.Find("translation-input-shell")
	if !ok {
		t.Fatal("grown translation composer is missing")
	}
	if grown.H <= empty.H {
		t.Fatalf("wrapped draft composer height = %.1f, empty height = %.1f", grown.H, empty.H)
	}

	cappedModel := NewModel()
	cappedModel.Draft = strings.Repeat("需要滚动显示的输入内容，", 100)
	cappedTester := ui.NewTester(cappedModel.TranslationView, TranslationWidth, TranslationMaxHeight)
	cappedTester.Frame()
	cappedTester.Frame()
	capped, ok := cappedTester.Find("translation-input-shell")
	if !ok {
		t.Fatal("capped translation composer is missing")
	}
	if capped.H <= grown.H {
		t.Fatalf("long draft composer height = %.1f, wrapped height = %.1f", capped.H, grown.H)
	}
	if capped.H > 192 {
		t.Fatalf("composer height = %.1f, want scrolling after the input height cap", capped.H)
	}
}

func TestTranslationWindowHeightFollowsComposerGrowth(t *testing.T) {
	emptyModel := NewModel()
	emptyTester := ui.NewTester(emptyModel.TranslationView, TranslationWidth, TranslationHeight)
	emptyTester.Frame()
	emptyTester.Frame()
	empty := emptyModel.TranslationWindowHeight(emptyTester.Now())
	if empty != TranslationHeight {
		t.Fatalf("empty translation window height = %d, want %d", empty, TranslationHeight)
	}

	grownModel := NewModel()
	grownModel.Draft = strings.Repeat("输入框也应该随着内容自然增长。", 16)
	grownTester := ui.NewTester(grownModel.TranslationView, TranslationWidth, TranslationHeight)
	grownTester.Frame()
	grownTester.Frame()
	grown := grownModel.TranslationWindowHeight(grownTester.Now())
	if grown <= empty {
		t.Fatalf("grown translation window height = %d, empty = %d", grown, empty)
	}
	if grown > TranslationMaxHeight {
		t.Fatalf("translation window height = %d, exceeds %d", grown, TranslationMaxHeight)
	}
}

func TestPrepareInputTranslationResetsStaleLayoutAndPreservesLanguages(t *testing.T) {
	model := NewModel()
	model.Draft = strings.Repeat("输入框也应该随着内容自然增长。", 16)
	model.languages = domain.LanguageChoice{Source: "ja", Target: "de"}
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()
	tester.Frame()
	if model.TranslationWindowHeight(tester.Now()) <= TranslationHeight {
		t.Fatal("test setup did not grow the translation window")
	}

	model.PrepareInputTranslation()

	if model.Draft != "" || model.composerHeight != 0 {
		t.Fatalf("draft = %q, composer height = %.1f; want a fresh input layout", model.Draft, model.composerHeight)
	}
	if height := model.TranslationWindowHeight(tester.Now()); height != TranslationHeight {
		t.Fatalf("window height after input reset = %d, want %d", height, TranslationHeight)
	}
	if languages := model.TranslationLanguages(); languages.Source != "ja" || languages.Target != "de" {
		t.Fatalf("languages after input reset = %+v, want the previous choices", languages)
	}
}

func TestTranslationLanguageSwapWorksWithAutomaticSource(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	if err := tester.Click("交换语言"); err != nil {
		t.Fatal(err)
	}
	if languages := model.TranslationLanguages(); languages.Source != "zh-Hans" || languages.Target != automaticLanguage {
		t.Fatalf("languages after first swap = %+v, want Chinese to automatic", languages)
	}

	if err := tester.Click("交换语言"); err != nil {
		t.Fatal(err)
	}
	if languages := model.TranslationLanguages(); languages.Source != automaticLanguage || languages.Target != "zh-Hans" {
		t.Fatalf("languages after second swap = %+v, want automatic to Chinese", languages)
	}
}

func TestSettingsNavigationSelectionTracksAboutWhenWindowResizes(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight+80)
	tester.Frame()
	if err := tester.Click("关于"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(250 * time.Millisecond)
	selector, ok := tester.Find("settings-nav-selector")
	if !ok {
		t.Fatal("selection indicator is missing on the about page")
	}
	about, ok := tester.AccessByRole(ui.RoleButton, "关于")
	if !ok {
		t.Fatal("about navigation item is missing")
	}
	if absFloat(selector.Y-about.Bounds.Y) > 0.5 {
		t.Fatalf("selection indicator settled at %.1f, about item at %.1f", selector.Y, about.Bounds.Y)
	}
}

func TestServiceCatalogOpensProviderAndReturnsToCatalog(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	if err := tester.Click("服务"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("添加服务"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"DeepL", "智谱翻译", "火山 OCR"} {
		if _, ok := tester.AccessByRole(ui.RoleButton, name); !ok {
			t.Errorf("provider %q should be available directly from the catalog", name)
		}
	}
	if err := tester.Click("火山 OCR"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("Access Key") || !tester.HasText("Secret Key") {
		t.Fatal("selecting Volcengine OCR should open its configuration form")
	}
	if err := tester.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tester.AccessByRole(ui.RoleHeading, "添加服务"); !ok {
		t.Fatal("back from a new draft should return to the catalog")
	}
	if model.ServiceDraft != nil || len(model.Config.Services) != 0 {
		t.Fatal("leaving an unsaved provider should discard the draft")
	}
	if err := tester.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tester.AccessByRole(ui.RoleHeading, "服务"); !ok {
		t.Fatal("back from the catalog should return to the services list")
	}
}

func TestServiceOverviewUsesAlignedGroups(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	model.Config.Services = []domain.ServiceInstance{
		{
			ID: "deepl", ProviderID: "deepl", Name: "DeepL", Enabled: true,
			Options: map[string]json.RawMessage{},
		},
		{
			ID: "volcengine-ocr", ProviderID: "volcengine-ocr", Name: "火山 OCR", Enabled: true,
			Options: map[string]json.RawMessage{},
		},
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	translate, ok := tester.Find("翻译服务分组")
	if !ok {
		t.Fatal("translation service group is missing")
	}
	ocr, ok := tester.Find("OCR 服务分组")
	if !ok {
		t.Fatal("OCR service group is missing")
	}
	deepl, ok := tester.AccessByRole(ui.RoleButton, "DeepL")
	if !ok {
		t.Fatal("configured translation row is missing")
	}
	volcengine, ok := tester.AccessByRole(ui.RoleButton, "火山 OCR")
	if !ok {
		t.Fatal("configured OCR row is missing")
	}
	if absFloat(translate.X-ocr.X) > 0.5 || absFloat(translate.W-ocr.W) > 0.5 {
		t.Fatalf("service groups are not aligned: translate=%+v ocr=%+v", translate, ocr)
	}
	if deepl.Bounds.X < translate.X || deepl.Bounds.X+deepl.Bounds.W > translate.X+translate.W ||
		deepl.Bounds.H < 48 || deepl.Bounds.H > 54 {
		t.Fatalf("translation service row %+v does not fit its group %+v", deepl.Bounds, translate)
	}
	if volcengine.Bounds.X < ocr.X || volcengine.Bounds.X+volcengine.Bounds.W > ocr.X+ocr.W ||
		volcengine.Bounds.H < 48 || volcengine.Bounds.H > 54 {
		t.Fatalf("OCR service row %+v does not fit its group %+v", volcengine.Bounds, ocr)
	}
}

func TestServiceEditorUsesUnifiedFormSurface(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, ok := catalog.Definition("zhipu")
	if !ok {
		t.Fatal("missing Zhipu definition")
	}
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	tester.Frame()

	form, ok := tester.Find("服务配置表单")
	if !ok {
		t.Fatal("service editor form surface is missing")
	}
	actionBar, ok := tester.Find("服务操作")
	if !ok {
		t.Fatal("service action bar is missing")
	}
	name, ok := tester.AccessByRole(ui.RoleTextField, "服务名称")
	if !ok {
		t.Fatal("service name field is missing")
	}
	apiKey, ok := tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok {
		t.Fatal("API key field is missing")
	}
	if name.Bounds.X < form.X || name.Bounds.X+name.Bounds.W > form.X+form.W ||
		name.Bounds.Y < form.Y || name.Bounds.Y+name.Bounds.H > form.Y+form.H {
		t.Fatalf("service name %+v is outside the editor form %+v", name.Bounds, form)
	}
	if apiKey.Bounds.X < form.X || apiKey.Bounds.X+apiKey.Bounds.W > form.X+form.W ||
		apiKey.Bounds.Y < form.Y || apiKey.Bounds.Y+apiKey.Bounds.H > form.Y+form.H {
		t.Fatalf("API key %+v is outside the editor form %+v", apiKey.Bounds, form)
	}
	save, ok := tester.AccessByRole(ui.RoleButton, "保存")
	if !ok {
		t.Fatal("save button is missing")
	}
	validate, ok := tester.AccessByRole(ui.RoleButton, "验证")
	if !ok {
		t.Fatal("validate button is missing")
	}
	if save.Bounds.H != 32 || validate.Bounds.H != 32 || save.Bounds.Y < actionBar.Y {
		t.Fatalf("action bar buttons save=%+v validate=%+v bar=%+v", save.Bounds, validate.Bounds, actionBar)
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

func TestTranslationPasteInsertsTextAndSubmitsImmediately(t *testing.T) {
	model := NewModel()
	var submitted []string
	model.OnSubmit = func(text string) {
		submitted = append(submitted, text)
	}
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	tester.SetClipboard("Paste this paragraph")
	tester.Key(ui.Cmd, ui.KeyV)

	if len(submitted) != 1 || submitted[0] != "Paste this paragraph" {
		t.Fatalf("submitted = %#v", submitted)
	}
	if model.Draft != "Paste this paragraph" {
		t.Fatalf("draft = %q", model.Draft)
	}
}

func TestTranslationWhitespacePasteDoesNotSubmit(t *testing.T) {
	model := NewModel()
	submitted := 0
	model.OnSubmit = func(string) {
		submitted++
	}
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	tester.SetClipboard(" \n\t ")
	tester.Key(ui.Cmd, ui.KeyV)

	if submitted != 0 {
		t.Fatalf("whitespace paste submitted %d translations", submitted)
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

	model := NewModel()
	now := time.Unix(1, 0)
	model.Task = short
	shortHeight := model.TranslationWindowHeight(now)
	model.Task = long
	longHeight := model.TranslationWindowHeight(now)
	if shortHeight >= TranslationHeight {
		t.Fatalf("short translation window height = %d, want a compact result layout below %d", shortHeight, TranslationHeight)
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
	var changes []bool
	model.OnPinChange = func(pinned bool) { changes = append(changes, pinned) }
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	bluePin := func(label string) bool {
		bounds, ok := tester.Find(label)
		if !ok {
			t.Fatalf("missing pin button %q", label)
		}
		frame := tester.Image()
		for y := int(bounds.Y); y < int(bounds.Y+bounds.H); y++ {
			for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
				pixel := frame.RGBAAt(x, y)
				if pixel.R < 60 && int(pixel.B)-int(pixel.G) > 46 && pixel.B > 165 {
					return true
				}
			}
		}
		return false
	}
	if bluePin("固定窗口") {
		t.Fatal("the unpinned glyph should be neutral")
	}
	if err := tester.Click("固定窗口"); err != nil {
		t.Fatal(err)
	}
	if !model.Pinned {
		t.Fatal("pin button should keep the translation window visible")
	}
	if !bluePin("取消固定窗口") {
		t.Fatal("the pinned glyph should have a blue fill")
	}
	if err := tester.Click("取消固定窗口"); err != nil {
		t.Fatal(err)
	}
	if model.Pinned {
		t.Fatal("the second click should unpin the translation window")
	}
	if len(changes) != 2 || !changes[0] || changes[1] {
		t.Fatalf("pin changes sent to the window = %v, want [true false]", changes)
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

	if model.ServiceDraft == nil {
		t.Fatal("saving should keep the service editor open")
	}
	if got := model.SecretValues["api_key"]; got != "saved-secret" {
		t.Fatalf("saved secret = %q", got)
	}
	if model.serviceDirty() {
		t.Fatal("saved service should have a clean baseline")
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
	shell, shellOK := tester.Find("secret-field-api_key")
	eye, eyeOK := tester.Find("显示 API Key")
	if !shellOK || !eyeOK || eye.X < shell.X || eye.X+eye.W > shell.X+shell.W ||
		eye.Y < shell.Y || eye.Y+eye.H > shell.Y+shell.H {
		t.Fatalf("eye %+v should sit inside secret field %+v", eye, shell)
	}
	if err := tester.Click("显示 API Key"); err != nil {
		t.Fatal(err)
	}
	field, ok = tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok || field.Password {
		t.Fatal("API key should be visible after clicking the eye")
	}
	if field.Value != "saved-secret" {
		t.Fatal("API key value should remain in the visible field")
	}
	if err := tester.Click("隐藏 API Key"); err != nil {
		t.Fatal(err)
	}
	field, ok = tester.AccessByRole(ui.RoleTextField, "API Key")
	if !ok || !field.Password {
		t.Fatal("API key should be masked again")
	}
}

func TestServiceEditorFitsAlignedFieldsAtMinimumWindowSize(t *testing.T) {
	for _, definition := range catalog.All() {
		t.Run(definition.ID, func(t *testing.T) {
			model := NewModel()
			model.Section = SectionServices
			model.beginNewService(definition)
			tester := ui.NewTester(model.SettingsView, 620, 440)
			name, hasName := tester.AccessByRole(ui.RoleTextField, "服务名称")
			save, hasSave := tester.AccessByRole(ui.RoleButton, "保存")
			verify, hasVerify := tester.AccessByRole(ui.RoleButton, "验证")
			if !hasName || !hasSave || !hasVerify {
				t.Fatal("editor is missing its name, save, or validation control")
			}
			if save.Bounds.Y != verify.Bounds.Y || save.Bounds.H != verify.Bounds.H || save.Bounds.W != verify.Bounds.W {
				t.Fatalf("save %+v and validate %+v should align and have the same size", save.Bounds, verify.Bounds)
			}
			for _, field := range definition.Fields {
				role := ui.RoleTextField
				if field.Kind == "select" {
					role = ui.RolePopUpButton
				}
				label, hasLabel := tester.AccessByRole(ui.RoleText, field.Label)
				input, hasInput := tester.AccessByRole(role, field.Label)
				if !hasLabel || !hasInput || input.Offscreen {
					t.Fatalf("field %q should be visible at the minimum window size", field.Label)
				}
				if label.Bounds.X+label.Bounds.W > input.Bounds.X ||
					label.Bounds.Y < input.Bounds.Y || label.Bounds.Y+label.Bounds.H > input.Bounds.Y+input.Bounds.H ||
					absFloat(input.Bounds.X-name.Bounds.X) > 1 || input.Bounds.Y+input.Bounds.H > save.Bounds.Y {
					t.Fatalf("field %q label %+v and control %+v are not aligned above the footer", field.Label, label.Bounds, input.Bounds)
				}
			}
		})
	}
}

func TestServiceEditorSaveTracksEditsFromTheForm(t *testing.T) {
	model := NewModel()
	model.OnLoadServiceSecrets = func(domain.ServiceInstance) (map[string]string, error) {
		return map[string]string{"api_key": "saved-secret"}, nil
	}
	service := domain.ServiceInstance{
		ID:         "deepl",
		ProviderID: "deepl",
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/live",
		Options: map[string]json.RawMessage{
			"endpoint": json.RawMessage(`"https://api-free.deepl.com/v2/translate"`),
		},
	}
	model.Config.Services = []domain.ServiceInstance{service}
	model.Section = SectionServices
	model.beginService(service)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	assertSaveDisabled := func(want bool) {
		t.Helper()
		button, ok := tester.AccessByRole(ui.RoleButton, "保存")
		if !ok || button.Disabled != want {
			t.Fatalf("save button disabled = %t, want %t", button.Disabled, want)
		}
	}
	assertSaveDisabled(true)
	name, ok := tester.AccessByRole(ui.RoleTextField, "服务名称")
	if !ok {
		t.Fatal("service name field is missing")
	}
	tester.ClickAt(name.Bounds.X+name.Bounds.W/2, name.Bounds.Y+name.Bounds.H/2)
	tester.Command("selectAll")
	tester.Type("DeepL 主服务")
	assertSaveDisabled(false)
	tester.Command("selectAll")
	tester.Type("DeepL")
	assertSaveDisabled(true)
	tester.Type(" Pro")
	if err := tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if got := model.Config.Services[0].Name; got != "DeepL Pro" {
		t.Fatalf("saved service name = %q", got)
	}
	assertSaveDisabled(true)
}

func TestServiceEditorSavesTheSelectedOCRMode(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, _ := catalog.Definition("volcengine-ocr")
	model.beginNewService(definition)
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	mode, ok := tester.AccessByRole(ui.RolePopUpButton, "识别模式")
	if !ok || mode.Value != "文本块" {
		t.Fatalf("OCR mode = %q, want the localized label for text_block", mode.Value)
	}
	tester.ClickAt(mode.Bounds.X+mode.Bounds.W/2, mode.Bounds.Y+mode.Bounds.H/2)
	option, ok := tester.AccessByRole(ui.RoleOption, "通用")
	if !ok {
		t.Fatal("OCR mode picker is missing the general mode")
	}
	tester.ClickAt(option.Bounds.X+option.Bounds.W/2, option.Bounds.Y+option.Bounds.H/2)
	if err := tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if mode := optionText(model.Config.Services[0].Options["mode"]); mode != "default" {
		t.Fatalf("saved OCR mode = %q, want default", mode)
	}
}

func TestServiceEditorDropsUndefinedProviderOptions(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	definition, ok := catalog.Definition("volcengine-ocr")
	if !ok {
		t.Fatal("missing Volcengine OCR definition")
	}
	model.beginNewService(definition)
	model.ServiceDraft.Options["region"] = json.RawMessage(`"cn-north-1"`)

	if err := model.persistService(); err != nil {
		t.Fatal(err)
	}
	if _, ok := model.Config.Services[0].Options["region"]; ok {
		t.Fatal("undefined provider option was persisted")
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

func TestServiceValidationSuccessDoesNotSaveDraft(t *testing.T) {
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
	model.OnSaveService = func(domain.ServiceInstance, map[string]string) (settings.Config, error) {
		saveCount++
		return model.Config, nil
	}

	model.beginNewService(definition)
	model.SecretValues["api_key"] = "secret"
	model.SecretChanged["api_key"] = true
	model.beginServiceValidation()
	if saveCount != 0 {
		t.Fatal("validation should not save the draft")
	}

	model.FinishServiceValidation(token, nil)
	if saveCount != 0 {
		t.Fatalf("save count = %d, want 0", saveCount)
	}
	if model.ServiceDraft.SecretRef != "" {
		t.Fatalf("validated draft should remain unsaved, secret reference = %q", model.ServiceDraft.SecretRef)
	}
	if !model.ServiceValidationOK {
		t.Fatal("successful validation should remain visible")
	}
}

func TestServiceEditorBackReturnsWithoutRenderingClearedDraft(t *testing.T) {
	model := NewModel()
	model.Section = SectionServices
	model.Config.Services = []domain.ServiceInstance{
		{ID: "production-deepl", ProviderID: "deepl", Name: "DeepL Pro", Enabled: true},
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if _, ok := tester.AccessByRole(ui.RoleButton, "DeepL Pro"); !ok {
		t.Fatal("configured service row should be a focusable action")
	}
	if err := tester.Click("DeepL Pro"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if model.ServiceDraft != nil {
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
