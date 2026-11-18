package preview

import (
	"image"
	"image/png"
	"os"
	"testing"

	"glint/internal/domain"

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

func TestProviderAssetsAreHighResolutionWithTransparentCorners(t *testing.T) {
	for _, name := range []string{"zhipu", "apple", "apple_ocr", "volcengine", "volcengine_ocr", "deepl", "openai"} {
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

func TestTranslationEnterShowsDemoResult(t *testing.T) {
	model := NewModel()
	model.Draft = "Translate this sentence."
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
	if tester.HasText("DeepL") {
		t.Fatal("translation result is already visible before submitting")
	}

	tester.Key(0, ui.KeyEnter)
	if !tester.HasText("DeepL") {
		t.Fatal("Enter did not reveal a translation result")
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
				ServiceID: "two", ServiceName: "OpenAI", State: "failed",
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
