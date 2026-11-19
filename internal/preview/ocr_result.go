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
	m.ocrResultText = result.Text
	m.ocrResultScroll = ui.ScrollState{}
	return nil
}

func (m *Model) ClearOCRResult() {
	m.ocrResultImage = nil
	m.ocrResultText = ""
	m.ocrResultScroll = ui.ScrollState{}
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
				ui.Image(c, m.ocrResultImage).Label("OCR 截图").Fill().Fit(ui.Contain)
			})
			ui.Column(c).Key("ocr-result-text-panel").Grow(1).FillHeight().MinWidth(0).
				Background(d.surface).Border(1, d.border).Radius(10).Clip().Children(func() {
				ui.Scroll(c.Key("ocr-result-text-scroll")).Label("OCR 识别结果").
					Fill().TrackScroll(&m.ocrResultScroll).Children(func() {
					ui.Column(c).FillWidth().Selectable().Padding(14).Children(func() {
						ui.Text(c, m.ocrResultText).FillWidth().FontSize(13).
							FixedLineHeight(20).TextColor(d.text)
					})
				})
			})
		})
	})
}
