package preview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"glint/internal/domain"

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
	err := model.SetOCRResult(domain.OCRResult{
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
	textNode, ok := tester.AccessByRole(ui.RoleText, "识别到的文字")
	if !ok {
		t.Fatal("the recognized text is missing")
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
	if err := model.SetOCRResult(domain.OCRResult{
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
