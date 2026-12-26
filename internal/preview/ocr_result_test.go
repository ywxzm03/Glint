package preview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"glint/internal/domain"
	"glint/internal/settings"

	"github.com/egoist/mygo/ui"
)

func TestOCRResultShowsCapturedImageBesideRecognizedText(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 4, 3))
	source.Set(1, 1, color.RGBA{R: 255, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}

	model := NewModel()
	err := model.SetOCRPreview(domain.OCRPreview{
		Image: domain.Image{PNG: encoded.Bytes(), Width: 4, Height: 3},
		Text:  "识别到的文字",
	})
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(model.OCRResultView, OCRResultWidth, OCRResultHeight)

	imageNode, ok := tester.AccessByRole(ui.RoleImage, "OCR 截图")
	if !ok {
		t.Fatal("the captured image is missing")
	}
	textNode, ok := tester.AccessByRole(ui.RoleTextField, "OCR 识别文本")
	if !ok {
		t.Fatal("the recognized text is missing")
	}
	if textNode.Value != "识别到的文字" {
		t.Fatalf("recognized text = %q", textNode.Value)
	}
	if imageNode.Bounds.X >= textNode.Bounds.X {
		t.Fatalf("image bounds = %+v, text bounds = %+v; want the image on the left", imageNode.Bounds, textNode.Bounds)
	}
}

func TestOCRResultUsesTheTranslationPinControl(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}

	model := NewModel()
	if err := model.SetOCRPreview(domain.OCRPreview{
		Image: domain.Image{PNG: encoded.Bytes(), Width: 2, Height: 2},
		Text:  "文字",
	}); err != nil {
		t.Fatal(err)
	}
	var changes []bool
	model.OnOCRResultPinChange = func(pinned bool) { changes = append(changes, pinned) }
	tester := ui.NewTester(model.OCRResultView, OCRResultWidth, OCRResultHeight)

	if err := tester.Click("固定窗口"); err != nil {
		t.Fatal(err)
	}
	if !model.OCRResultPinned {
		t.Fatal("the OCR result window should be pinned")
	}
	if len(changes) != 1 || !changes[0] {
		t.Fatalf("pin changes = %v", changes)
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "取消固定窗口"); !ok {
		t.Fatal("the pinned OCR result control should use the translation icon state")
	}
}

func TestOCRResultActionsUseEditedTextAndStayVisible(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}

	model := NewModel()
	if err := model.SetOCRPreview(domain.OCRPreview{
		Image: domain.Image{PNG: encoded.Bytes(), Width: 2, Height: 2},
		Text:  "原始文字",
	}); err != nil {
		t.Fatal(err)
	}
	var spokenText, spokenLanguage string
	var finishSpeech func(error)
	model.OnSpeak = func(text, language string, started func(), finished func(error)) {
		spokenText, spokenLanguage, finishSpeech = text, language, finished
		started()
	}
	tester := ui.NewTester(model.OCRResultView, OCRResultWidth, OCRResultHeight)
	defer tester.Close()

	field, ok := tester.AccessByRole(ui.RoleTextField, "OCR 识别文本")
	if !ok {
		t.Fatal("the OCR text editor is missing")
	}
	if field.ReadOnly || !field.Multiline {
		t.Fatalf("OCR text field = %+v; want an editable multiline field", field)
	}
	if err := tester.Click("OCR 识别文本"); err != nil {
		t.Fatal(err)
	}
	tester.Command("selectAll")
	tester.Type("修改后的文字")
	tester.Frame()
	if model.ocrResultText != "修改后的文字" {
		t.Fatalf("edited OCR text = %q", model.ocrResultText)
	}

	tester.MoveTo(ui.Point{X: 32, Y: 100})
	speaker, ok := tester.AccessByRole(ui.RoleButton, "朗读 OCR 文本")
	if !ok {
		t.Fatal("the OCR speaker should be visible away from the toolbar")
	}
	copyButton, ok := tester.AccessByRole(ui.RoleButton, "复制 OCR 文本")
	if !ok {
		t.Fatal("the OCR copy action is missing")
	}
	if copyButton.Bounds.Y <= field.Bounds.Y || copyButton.Bounds.X < field.Bounds.X {
		t.Fatalf("copy bounds = %+v, field bounds = %+v; want the copy action at the lower left", copyButton.Bounds, field.Bounds)
	}
	if speaker.Bounds.Y != copyButton.Bounds.Y || speaker.Bounds.X >= copyButton.Bounds.X {
		t.Fatalf("speaker bounds = %+v, copy bounds = %+v; want side-by-side actions", speaker.Bounds, copyButton.Bounds)
	}
	tester.SetClipboard("before")
	if err := tester.Click("复制 OCR 文本"); err != nil {
		t.Fatal(err)
	}
	if got := tester.Clipboard(); got != "修改后的文字" {
		t.Fatalf("clipboard = %q, want the edited OCR text", got)
	}
	if err := tester.Click("朗读 OCR 文本"); err != nil {
		t.Fatal(err)
	}
	if spokenText != "修改后的文字" || spokenLanguage != automaticLanguage {
		t.Fatalf("spoke %q with %q, want the edited OCR text with automatic language detection", spokenText, spokenLanguage)
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "正在朗读 OCR 文本"); !ok {
		t.Fatal("the OCR speaker should show that playback started")
	}
	finishSpeech(nil)
	tester.Frame()
	if _, ok := tester.AccessByRole(ui.RoleButton, "朗读 OCR 文本"); !ok {
		t.Fatal("the OCR speaker should return to its idle state")
	}
}

func TestOCRTranslationCanSwitchTextAndDiscardsReplacedRequests(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	preview := domain.OCRPreview{
		Image: domain.Image{PNG: encoded.Bytes(), Width: 2, Height: 2},
		Text:  "Original text",
	}
	model := NewModel()
	cfg := model.Config
	cfg.OCRTranslationServiceID = "ocr-deepl"
	cfg.Services = []domain.ServiceInstance{{ID: "ocr-deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true}}
	model.SetConfig(cfg)
	var requests []domain.TranslateRequest
	var completions []func(string, error)
	canceled := 0
	model.OnOCRTranslate = func(req domain.TranslateRequest, complete func(string, error)) func() {
		requests = append(requests, req)
		completions = append(completions, complete)
		return func() { canceled++ }
	}
	if err := model.SetOCRPreview(preview); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 0 {
		t.Fatal("OCR translated with automatic translation off")
	}
	tester := ui.NewTester(model.OCRResultView, OCRResultWidth, OCRResultHeight)
	defer tester.Close()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("翻译")
	if len(requests) != 1 || requests[0] != (domain.TranslateRequest{Text: "Original text", Source: "auto", Target: "zh-Hans"}) {
		t.Fatalf("OCR translation requests = %+v", requests)
	}
	completions[0]("原文译文", nil)
	tester.Frame()
	translated, ok := tester.AccessByRole(ui.RoleTextField, "OCR 译文")
	if !ok || !translated.ReadOnly {
		t.Fatal("OCR translation should be shown as read-only text")
	}
	click("复制 OCR 文本")
	if got := tester.Clipboard(); got != "原文译文" {
		t.Fatalf("copied %q, want translated text", got)
	}
	click("看原文")
	if _, ok := tester.AccessByRole(ui.RoleTextField, "OCR 识别文本"); !ok {
		t.Fatal("switching back should show the original editor")
	}
	click("看译文")
	model.selectOCRTarget("ja")
	if len(requests) != 2 || requests[1].Target != "ja" {
		t.Fatalf("changing target did not start the Japanese request: %+v", requests)
	}
	cfg.OCRAutoTranslate = true
	model.SetConfig(cfg)
	preview.Text = "New OCR text"
	if err := model.SetOCRPreview(preview); err != nil {
		t.Fatal(err)
	}
	completions[1]("stale translation", nil)
	if canceled != 1 || len(requests) != 3 || requests[2].Text != preview.Text ||
		requests[2].Target != "ja" || model.ocrTranslation.Peek().text != "" {
		t.Fatalf("replacement: canceled=%d requests=%+v state=%+v", canceled, requests, model.ocrTranslation.Peek())
	}
}

func TestOCRResultShowsFirstResultAfterWindowWasBuiltEmpty(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}

	model := NewModel()
	tester := ui.NewTester(model.OCRResultView, OCRResultWidth, OCRResultHeight)
	if err := model.SetOCRPreview(domain.OCRPreview{
		Image: domain.Image{PNG: encoded.Bytes(), Width: 2, Height: 2},
		Text:  "首次识别结果",
	}); err != nil {
		t.Fatal(err)
	}
	tester.Frame()

	field, ok := tester.AccessByRole(ui.RoleTextField, "OCR 识别文本")
	if !ok {
		t.Fatal("the OCR text editor is missing after the first result")
	}
	if field.Value != "首次识别结果" {
		t.Fatalf("first OCR result = %q", field.Value)
	}
}

func TestOCRBlockBoundsFollowTheContainedImage(t *testing.T) {
	display := ui.Rect{X: 20, Y: 40, W: 300, H: 200}
	block := domain.UnitRect{X: 0.25, Y: 0.2, Width: 0.5, Height: 0.4}

	got := ocrBlockBounds(display, 1000, 500, block)
	want := ui.Rect{X: 95, Y: 95, W: 150, H: 60}
	if absFloat(got.X-want.X) > 0.001 || absFloat(got.Y-want.Y) > 0.001 ||
		absFloat(got.W-want.W) > 0.001 || absFloat(got.H-want.H) > 0.001 {
		t.Fatalf("block bounds = %+v, want %+v", got, want)
	}
}

func TestOCRResultDrawsBlueBoundsForRecognizedBlocks(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := range 100 {
		for x := range 200 {
			source.Set(x, y, color.White)
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}

	model := NewModel()
	if err := model.SetOCRPreview(domain.OCRPreview{
		Image: domain.Image{PNG: encoded.Bytes(), Width: 200, Height: 100},
		Text:  "识别到的文字",
		Blocks: []domain.OCRBlock{{
			Text:   "识别到的文字",
			Bounds: &domain.UnitRect{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(model.OCRResultView, OCRResultWidth, OCRResultHeight)
	imageNode, ok := tester.AccessByRole(ui.RoleImage, "OCR 截图")
	if !ok {
		t.Fatal("the captured image is missing")
	}

	display := containedImageBounds(imageNode.Bounds, 200, 100)
	bounds := ocrBlockBounds(imageNode.Bounds, 200, 100, *model.ocrResultBlocks[0].Bounds)
	frame := tester.Image()
	foundBlue := false
	for y := int(bounds.Y) - 1; y <= int(bounds.Y)+1 && !foundBlue; y++ {
		for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
			pixel := frame.RGBAAt(x, y)
			if pixel.B > 180 && pixel.B > pixel.R+60 && pixel.B > pixel.G+30 {
				foundBlue = true
				break
			}
		}
	}
	if !foundBlue {
		t.Fatalf("no blue OCR line was drawn around %+v inside %+v", bounds, display)
	}
}

func TestOCRPreviewCapsDecodedBitmapAndShowsDownscaledNotice(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2048, 1024))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}

	model := NewModel()
	if err := model.SetOCRPreview(domain.OCRPreview{
		Image:      domain.Image{PNG: encoded.Bytes(), Width: 2048, Height: 1024},
		Text:       "缩放结果",
		Downscaled: true,
	}); err != nil {
		t.Fatal(err)
	}
	w, h := model.ocrResultImage.Size()
	if w > ocrPreviewMaxSide || h > ocrPreviewMaxSide {
		t.Fatalf("decoded bitmap size = %dx%d, want <= %d", w, h, ocrPreviewMaxSide)
	}

	tester := ui.NewTester(model.OCRResultView, OCRResultWidth, OCRResultHeight)
	if tester.HasText("选区较大，已自动压缩") {
		t.Fatal("downscaled notice should not clutter the OCR header")
	}

	model.ClearOCRResult()
	if model.HasOCRResult() || model.ocrResultDownscaled || model.ocrResultText != "" || model.ocrResultBlocks != nil {
		t.Fatal("ClearOCRResult did not release all OCR state")
	}
}

func TestOCRTranslationProviderLivesInOCRWindow(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	model := NewModel()
	cfg := model.Config
	cfg.Services = []domain.ServiceInstance{
		{ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true},
		{ID: "openai", ProviderID: domain.ProviderOpenAI, Name: "OpenAI", Enabled: true},
	}
	model.SetConfig(cfg)
	var savedID string
	model.SettingsCommands.SavePreferences = func(next settings.Config) (settings.Config, error) {
		savedID = next.OCRTranslationServiceID
		return next, nil
	}

	settingsTester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	defer settingsTester.Close()
	if err := settingsTester.Click("OCR"); err != nil {
		t.Fatal(err)
	}
	if settingsTester.HasText("翻译供应商") {
		t.Fatal("OCR settings should no longer display translation provider selection")
	}

	var requests int
	model.OnOCRTranslate = func(req domain.TranslateRequest, complete func(string, error)) func() {
		requests++
		complete("译文", nil)
		return nil
	}
	if err := model.SetOCRPreview(domain.OCRPreview{
		Image: domain.Image{PNG: encoded.Bytes(), Width: 2, Height: 2},
		Text:  "Hello OCR",
	}); err != nil {
		t.Fatal(err)
	}

	ocrTester := ui.NewTester(model.OCRResultView, OCRResultWidth, OCRResultHeight)
	defer ocrTester.Close()
	providerBounds, ok := ocrTester.Find("翻译供应商")
	if !ok {
		t.Fatal("OCR toolbar is missing the compact translation provider button")
	}
	if providerBounds.W > 48 || providerBounds.H > 28 {
		t.Fatalf("ocr-translation-provider = %+v, want a compact button", providerBounds)
	}
	if err := ocrTester.Click("翻译"); err != nil {
		t.Fatal(err)
	}
	if requests != 0 || !ocrTester.HasText("请先选择翻译服务") {
		t.Fatalf("without a selected provider: requests=%d", requests)
	}
	if err := ocrTester.Click("翻译供应商"); err != nil {
		t.Fatal(err)
	}
	menuNode, ok := ocrTester.AccessByRole(ui.RoleMenu, "翻译供应商")
	if !ok {
		t.Fatal("clicking the provider button should open the in-window provider menu")
	}
	if menuNode.Bounds.Y+menuNode.Bounds.H > providerBounds.Y {
		t.Fatalf("provider menu = %+v, trigger = %+v; want the menu above the bottom toolbar button", menuNode.Bounds, providerBounds)
	}
	if err := ocrTester.Click("OpenAI"); err != nil {
		t.Fatal(err)
	}
	if savedID != "openai" || requests != 1 {
		t.Fatalf("after selecting provider: savedID=%q requests=%d", savedID, requests)
	}
	if _, ok := ocrTester.AccessByRole(ui.RoleTextField, "OCR 译文"); !ok {
		t.Fatal("selecting a provider after a missing-provider error should re-translate")
	}
}

func TestOCRTranslationProviderPersistsAcrossRestart(t *testing.T) {
	store, err := settings.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initial := settings.DefaultConfig()
	initial.Services = []domain.ServiceInstance{
		{ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true},
		{ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "智谱翻译", Enabled: true, Options: domain.ServiceOptions{domain.FieldModel: "glm-4-flash"}},
	}
	savedInitial, err := store.Save(initial)
	if err != nil {
		t.Fatal(err)
	}

	manager1 := settings.NewManager(settings.ManagerOptions{Store: store, Initial: savedInitial})
	model1 := NewModel()
	model1.SetConfig(manager1.Current())
	model1.SettingsCommands.SavePreferences = manager1.SavePreferences
	unsub := manager1.Subscribe(func(_, saved settings.Config) {
		model1.SetConfig(saved)
	})

	model1.selectOCRTranslationService("zhipu")
	unsub()
	manager1.Close()

	// Simulate restarting the application with a fresh store, manager, and model.
	reloadedCfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	manager2 := settings.NewManager(settings.ManagerOptions{Store: store, Initial: reloadedCfg})
	defer manager2.Close()
	model2 := NewModel()
	model2.SetConfig(manager2.Current())

	service, ok := model2.Config.OCRTranslationService()
	if !ok || service.ID != "zhipu" {
		t.Fatalf("after restart OCRTranslationService() = (%+v, %v), want zhipu", service, ok)
	}
}

func TestOCRResultPendingAndFailureStates(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 4, 3))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}
	img := domain.Image{PNG: encoded.Bytes(), Width: 4, Height: 3}

	model := NewModel()
	retried := 0
	model.OnOCRRetry = func() { retried++ }
	if err := model.BeginOCRPreviewWithBitmap(img, nil); err != nil {
		t.Fatal(err)
	}
	pendingBitmap := model.ocrResultImage
	if !model.IsOCRRecognizing() || pendingBitmap == nil {
		t.Fatal("BeginOCRPreviewWithBitmap should set recognizing state and bitmap")
	}

	tester := ui.NewTester(model.OCRResultView, OCRResultWidth, OCRResultHeight)
	defer tester.Close()
	if _, ok := tester.AccessByRole(ui.RoleImage, "OCR 截图"); !ok {
		t.Fatal("pending OCR view should display the captured image")
	}
	if !tester.HasText("识别中…") {
		t.Fatal("pending OCR view should display 识别中… in Chinese")
	}

	// Switch to English and verify localized copy.
	cfg := model.Config
	cfg.Language = "en"
	model.SetConfig(cfg)
	tester.Frame()
	if !tester.HasText("Recognizing…") {
		t.Fatal("pending OCR view should display Recognizing… in English")
	}

	// Transition to failure state keeps image and shows retry for retryable failure.
	model.FailOCRPreview(domain.Failure{Code: "network_failed", Message: "无法连接火山 OCR", Retryable: true})
	tester.Frame()
	if model.IsOCRRecognizing() || !model.HasOCRResult() {
		t.Fatal("failed OCR state should keep screenshot and clear recognizing flag")
	}
	if err := tester.Click("Retry"); err != nil {
		t.Fatalf("retry button missing on retryable OCR failure: %v", err)
	}
	if retried != 1 {
		t.Fatalf("retried = %d, want 1", retried)
	}

	// Re-enter recognizing and complete: should reuse existing bitmap when nil passed.
	if err := model.BeginOCRPreviewWithBitmap(img, pendingBitmap); err != nil {
		t.Fatal(err)
	}
	if err := model.SetOCRPreviewWithBitmap(domain.OCRPreview{Image: img, Text: "Hello"}, nil); err != nil {
		t.Fatal(err)
	}
	if model.ocrResultImage != pendingBitmap || model.IsOCRRecognizing() {
		t.Fatal("completing OCR should reuse the pending bitmap and clear recognizing state")
	}
	tester.Frame()
	field, ok := tester.AccessByRole(ui.RoleTextField, "Recognized OCR Text")
	if !ok || field.Value != "Hello" {
		t.Fatalf("completed OCR text field = %+v, ok=%v", field, ok)
	}
}
