package preview

import (
	"strings"
	"unicode/utf8"

	"glint/internal/domain"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	ocrPreviewMaxSide = 1024
	ocrSpeakKey       = "ocr-result-speak"
)

// DecodeOCRPreviewBitmap decodes and scales captured PNG bytes for the OCR
// preview panel. It is pure CPU work and safe to call off the main thread.
func DecodeOCRPreviewBitmap(pngBytes []byte) (*ui.Bitmap, error) {
	return ui.DecodeBitmapScaled(pngBytes, ocrPreviewMaxSide)
}

func (m *Model) SetOCRPreview(preview domain.OCRPreview) error {
	return m.SetOCRPreviewWithBitmap(preview, nil)
}

func (m *Model) SetOCRPreviewWithBitmap(preview domain.OCRPreview, bitmap *ui.Bitmap) error {
	if bitmap == nil {
		var err error
		bitmap, err = DecodeOCRPreviewBitmap(preview.Image.PNG)
		if err != nil {
			return err
		}
	}
	m.ocrResultImage = bitmap
	m.ocrResultImageWidth = preview.Image.Width
	m.ocrResultImageHeight = preview.Image.Height
	m.ocrResultText = preview.Text
	m.ocrResultBlocks = preview.Blocks
	m.ocrResultDownscaled = preview.Downscaled
	m.resetOCRTranslation()
	m.refreshOCRResult()
	if m.Config.OCRAutoTranslate {
		m.translateOCR()
	}
	return nil
}

func (m *Model) ClearOCRResult() {
	m.ocrResultImage = nil
	m.ocrResultImageWidth = 0
	m.ocrResultImageHeight = 0
	m.ocrResultText = ""
	m.ocrResultBlocks = nil
	m.ocrResultDownscaled = false
	m.resetOCRTranslation()
	m.refreshOCRResult()
}

func (m *Model) refreshOCRResult() {
	if m.speechView.Peek().key == ocrSpeakKey {
		m.resetSpeech()
	}
	m.ocrView.Update(nextRevision)
}

func (m *Model) HasOCRResult() bool {
	return m.ocrResultImage != nil
}

func (m *Model) SetOCRResultPinned(pinned bool) {
	if m.OCRResultPinned == pinned {
		return
	}
	m.OCRResultPinned = pinned
	if m.ocrPinnedView != nil {
		m.ocrPinnedView.Set(pinned)
	}
	if m.OnOCRResultPinChange != nil {
		m.OnOCRResultPinChange(pinned)
	}
}

func (m *Model) OCRResultView() {
	m.themedView(func(d design) {
		ui.DynamicOn(m.ocrView.Get, func(uint64) { m.ocrResultContent(d) })
	})
}

func (m *Model) ocrResultContent(d design) {
	t := m.messages()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10, 12, 12, 12), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(translationHeaderHeight), s.NoShrink(true), s.Align(s.Center)).DragWindow().Children(func() {
			pinButtonSignal(d, t, m.ocrPinnedView, func() {
				m.SetOCRResultPinned(!m.OCRResultPinned)
			})
			ui.Spacer()
		})
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Gap(12), s.Align(s.Stretch)).Children(func() {

			imagePanel := ui.Column().Key("ocr-result-image").Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Padding(10), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Radius(12))
			applyCardElevation(imagePanel, d).Children(func() {
				if m.ocrResultImage == nil {
					return
				}

				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(7), s.Background(d.rail), s.BorderWidth(1), s.BorderColor(d.divider), s.Padding(8), s.Overflow(s.Clip)).Children(func() {
					ui.Box().Key("ocr-result-image-canvas").Role(ui.RoleImage).Label(t.OCRImageLabel).
						Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Image(m.ocrResultImage, r, ui.Contain)
						for _, block := range m.ocrResultBlocks {
							if block.Bounds == nil {
								continue
							}
							bounds := ocrBlockBounds(r, m.ocrResultImageWidth, m.ocrResultImageHeight, *block.Bounds)
							if bounds.W > 0 && bounds.H > 0 {
								p.Fill(bounds, d.accent.Alpha(0.10), 3)
								p.Border(bounds, d.accent, 1.5, 3)
							}
						}
					})
				})
			})

			textPanel := ui.Column().Key("ocr-result-text-panel").Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Radius(12), s.Overflow(s.Clip))
			applyCardElevation(textPanel, d).Children(func() {

				text := ui.NewSignal(m.ocrResultText)
				displayedTranslation := m.displayedOCRTranslation
				displayedText := func() string {
					if translated := displayedTranslation(); translated != "" {
						return translated
					}
					return text.Get()
				}
				ui.DynamicOn(displayedTranslation, func(translated string) {
					field := text
					label := t.OCRTextLabel
					if translated != "" {
						field = ui.NewSignal(translated)
						label = t.OCRTranslationLabel
					}
					editor := ui.TextAreaBase(field)
					editor.Key("ocr-result-text").Label(label).
						Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(14, 14, 10, 14), s.FontSize(13), s.FixedLineHeight(21), s.CaretColor(d.caret), s.SelectionColor(d.textSelection), s.TextColor(d.text))
					if translated != "" {
						editor.ReadOnly(true)
					} else {
						editor.OnChange(func() {
							m.ocrResultText = text.Peek()
							m.resetOCRTranslation()
						})
					}
				})

				m.ocrTranslationStatus(d)
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(d.divider))
				ui.Row().Style(s.Width(s.Fill), s.Height(38), s.NoShrink(true), s.Padding(0, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
					m.speakButton(d, ocrSpeakKey, t.SpeakOCRText, t.PlayingOCRText, displayedText,
						func() string {
							if displayedTranslation() != "" {
								return m.ocrTranslation.Peek().target
							}
							return automaticLanguage
						}, 24).Disabled(func() bool {
						return m.OnSpeak == nil || strings.TrimSpace(displayedText()) == ""
					})
					m.copyButton(d, "ocr-result-copy", t.CopyOCRText, displayedText, 24)
					ui.Row().Key("ocr-translate-group").
						Style(s.Height(26), s.NoShrink(true), s.MarginLeft(2), s.Align(s.Center), s.Radius(8),
							s.Background(d.inputBg), s.BorderWidth(1), s.BorderColor(d.border), s.Overflow(s.Clip)).Children(func() {
						m.ocrTranslateButton(d, text.Get)
						ui.Box().Style(s.Width(1), s.Height(14), s.Background(d.divider))
						compactLanguageButton(d, "ocr-target-language", func() string { return m.ocrTranslation.Get().target },
							t.TargetLabel, "", t.IsEnglish(), m.selectOCRTarget)
						ui.Box().Style(s.Width(1), s.Height(14), s.Background(d.divider))
						m.ocrProviderButton(d)
					})
					ui.Spacer()
					count := func() int { return utf8.RuneCountInString(strings.TrimSpace(displayedText())) }
					ui.Show(func() bool { return count() > 0 }, func() {
						ui.Text(func() string { return t.CharacterCount(count()) }).
							Style(s.Padding(0, 2, 0, 4), s.FontSize(11), s.TextColor(d.muted))
					})
				})
			})
		})
	})

	panelWindowOutline(d)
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
