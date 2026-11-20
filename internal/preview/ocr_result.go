package preview

import (
	"glint/internal/domain"

	"github.com/egoist/mygo/ui"
)

func (m *Model) SetOCRResult(result domain.OCRResult) error {
	bitmap, err := ui.DecodeBitmap(result.Image.PNG)
	if err != nil {
		return err
	}
	m.ocrResultImage = bitmap
	m.ocrResultImageWidth = result.Image.Width
	m.ocrResultImageHeight = result.Image.Height
	m.ocrResultText = result.Text
	m.ocrResultBlocks = result.Blocks
	return nil
}

func (m *Model) ClearOCRResult() {
	m.ocrResultImage = nil
	m.ocrResultImageWidth = 0
	m.ocrResultImageHeight = 0
	m.ocrResultText = ""
	m.ocrResultBlocks = nil
}

func (m *Model) HasOCRResult() bool {
	return m.ocrResultImage != nil
}

func (m *Model) OCRResultView(c *ui.Context) {
	theme, d := m.theme()
	c.SetTheme(theme)
	c.Root().Background(d.background)

	ui.Column(c).Fill().Padding(12).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Height(translationHeaderHeight).AlignItems(ui.Center).
			DragWindow().Children(func() {
			pinButton(c, d, m.OCRResultPinned, func() {
				m.OCRResultPinned = !m.OCRResultPinned
				if m.OnOCRResultPinChange != nil {
					m.OnOCRResultPinChange(m.OCRResultPinned)
				}
			})
			ui.Spacer(c)
		})
		ui.Row(c).Grow(1).MinHeight(0).Gap(12).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Key("ocr-result-image").Grow(1).FillHeight().MinWidth(0).Padding(12).
				Background(d.surface).Border(1, d.border).Radius(10).Children(func() {
				if m.ocrResultImage == nil {
					return
				}
				ui.Box(c).Key("ocr-result-image-canvas").Role(ui.RoleImage).Label("OCR 截图").
					Fill().Clip().Draw(func(p *ui.Painter, r ui.Rect) {
					p.Image(m.ocrResultImage, r, ui.Contain)
					for _, block := range m.ocrResultBlocks {
						if block.Bounds == nil {
							continue
						}
						bounds := ocrBlockBounds(r, m.ocrResultImageWidth, m.ocrResultImageHeight, *block.Bounds)
						if bounds.W > 0 && bounds.H > 0 {
							p.Stroke(bounds, d.switchAccent, 0, 1)
						}
					}
				})
			})
			ui.Column(c).Key("ocr-result-text-panel").Grow(1).FillHeight().MinWidth(0).
				Background(d.surface).Border(1, d.border).Radius(10).Clip().Children(func() {
				ui.TextAreaBase(c.Key("ocr-result-text"), &m.ocrResultText).Label("OCR 识别文本").
					Fill().MinHeight(0).Padding(14, 14, 8, 14).FontSize(13).
					FixedLineHeight(20).TextColor(d.text)
				ui.Row(c).FillWidth().Height(30).PaddingX(8).AlignItems(ui.Center).Children(func() {
					copyButton(c, d, "ocr-result-copy", "复制 OCR 文本", m.ocrResultText, 22)
					ui.Spacer(c)
				})
			})
		})
	})
}

func containedImageBounds(box ui.Rect, width, height int) ui.Rect {
	if box.W <= 0 || box.H <= 0 || width <= 0 || height <= 0 {
		return ui.Rect{}
	}
	scale := min(box.W/float32(width), box.H/float32(height))
	imageWidth := float32(width) * scale
	imageHeight := float32(height) * scale
	return ui.Rect{
		X: box.X + (box.W-imageWidth)/2,
		Y: box.Y + (box.H-imageHeight)/2,
		W: imageWidth,
		H: imageHeight,
	}
}

func ocrBlockBounds(box ui.Rect, width, height int, block domain.UnitRect) ui.Rect {
	imageBounds := containedImageBounds(box, width, height)
	if imageBounds.W <= 0 || imageBounds.H <= 0 {
		return ui.Rect{}
	}
	left := max(0, min(1, block.X))
	top := max(0, min(1, block.Y))
	right := max(left, min(1, block.X+block.Width))
	bottom := max(top, min(1, block.Y+block.Height))
	return ui.Rect{
		X: imageBounds.X + float32(left)*imageBounds.W,
		Y: imageBounds.Y + float32(top)*imageBounds.H,
		W: float32(right-left) * imageBounds.W,
		H: float32(bottom-top) * imageBounds.H,
	}
}
