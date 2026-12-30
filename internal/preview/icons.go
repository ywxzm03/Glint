package preview

import (
	_ "embed"
	"sync"

	"glint/internal/domain"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func lineIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

func shapeIcon(inner string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`))
}

const (
	speakerBodyPath  = `<path d="M6.75 8.25l4.72-4.72a.75.75 0 0 1 1.28.53v15.88a.75.75 0 0 1-1.28.53l-4.72-4.72H4.51c-.88 0-1.704-.507-1.938-1.354A9.009 9.009 0 0 1 2.25 12c0-.83.112-1.633.322-2.396C2.806 8.756 3.63 8.25 4.51 8.25H6.75Z"/>`
	speakerInnerPath = `<path d="M16.463 8.288a5.25 5.25 0 0 1 0 7.424"/>`
	speakerOuterPath = `<path d="M19.114 5.636a9 9 0 0 1 0 12.728"/>`
	starPath         = `<path d="M11.525 2.295a.53.53 0 0 1 .95 0l2.31 4.679a2.123 2.123 0 0 0 1.595 1.16l5.166.756a.53.53 0 0 1 .294.904l-3.736 3.638a2.123 2.123 0 0 0-.611 1.878l.882 5.14a.53.53 0 0 1-.771.56l-4.618-2.428a2.122 2.122 0 0 0-1.973 0L6.396 21.01a.53.53 0 0 1-.77-.56l.881-5.139a2.122 2.122 0 0 0-.611-1.879L2.16 9.795a.53.53 0 0 1 .294-.906l5.165-.755a2.122 2.122 0 0 0 1.597-1.16z"/>`
)

func speakerIcon(paths string) *ui.SVG {
	return speakerIconWithStroke(paths, "1.55")
}

func speakerIconStrong(paths string) *ui.SVG {
	return speakerIconWithStroke(paths, "1.75")
}

func speakerIconWithStroke(paths, strokeWidth string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="` + strokeWidth + `" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

var (
	//go:embed assets/glint-icon.png
	glintAppIconPNG []byte
	//go:embed assets/providers/zhipu.png
	zhipuIconPNG []byte
	//go:embed assets/providers/openai.png
	openAIIconPNG []byte
	//go:embed assets/providers/siliconflow.png
	siliconFlowIconPNG []byte
	//go:embed assets/providers/volcengine_ocr.png
	volcengineOCRIconPNG []byte
	//go:embed assets/providers/deepl.png
	deeplIconPNG []byte
	//go:embed assets/providers/youdao.png
	youdaoIconPNG []byte
)

var (
	previewBitmapMu sync.Mutex
	glintAppBitmap  *ui.Bitmap
	providerBitmaps = map[domain.ProviderID]*ui.Bitmap{}
)

var providerPNGByID = map[domain.ProviderID][]byte{
	domain.ProviderZhipu:         zhipuIconPNG,
	domain.ProviderOpenAI:        openAIIconPNG,
	domain.ProviderSiliconFlow:   siliconFlowIconPNG,
	domain.ProviderVolcengineOCR: volcengineOCRIconPNG,
	domain.ProviderDeepL:         deeplIconPNG,
	domain.ProviderYoudao:        youdaoIconPNG,
}

var providerIDByName = map[string]domain.ProviderID{
	"智谱翻译":             domain.ProviderZhipu,
	"Zhipu Translate":  domain.ProviderZhipu,
	"OpenAI":           domain.ProviderOpenAI,
	"硅基流动":             domain.ProviderSiliconFlow,
	"SiliconFlow":      domain.ProviderSiliconFlow,
	"火山 OCR":           domain.ProviderVolcengineOCR,
	"Volcengine OCR":   domain.ProviderVolcengineOCR,
	"DeepL":            domain.ProviderDeepL,
	"有道翻译":             domain.ProviderYoudao,
	"Youdao Translate": domain.ProviderYoudao,
}

func mustPreviewBitmap(data []byte) *ui.Bitmap {
	bitmap, err := ui.DecodeBitmapScaled(data, 128)
	if err != nil {
		panic(err)
	}
	return bitmap
}

func previewAppIcon() *ui.Bitmap {
	previewBitmapMu.Lock()
	defer previewBitmapMu.Unlock()
	if glintAppBitmap == nil {
		glintAppBitmap = mustPreviewBitmap(glintAppIconPNG)
	}
	return glintAppBitmap
}

func previewProviderIcon(providerID domain.ProviderID, name string) *ui.Bitmap {
	if providerID == "" {
		providerID = providerIDByName[name]
	}
	data, ok := providerPNGByID[providerID]
	if !ok {
		return nil
	}
	previewBitmapMu.Lock()
	defer previewBitmapMu.Unlock()
	if bitmap := providerBitmaps[providerID]; bitmap != nil {
		return bitmap
	}
	bitmap := mustPreviewBitmap(data)
	providerBitmaps[providerID] = bitmap
	return bitmap
}

var defaultProviderIcon = shapeIcon(`<rect x="4" y="4" width="16" height="16" rx="4"/><path d="M8 12h8M12 8v8"/>`)

func providerMark(d design, providerID domain.ProviderID, name string, size float32) {
	radius := size * 0.24
	if providerID == "" {
		providerID = providerIDByName[name]
	}

	if bitmap := previewProviderIcon(providerID, name); bitmap != nil {
		bg := s.Hex("#FFFFFF")
		if providerID == domain.ProviderYoudao {
			bg = s.Transparent
		}
		ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(radius), s.Background(bg), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(bitmap).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
		return
	}
	if name == "Glint" {
		ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(radius), s.Background(s.Hex("#FFFFFF")), s.BorderWidth(1), s.BorderColor(d.border), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(previewAppIcon()).Fit(ui.FillBox).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
		return
	}

	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(radius), s.Background(d.elevated), s.BorderWidth(1), s.BorderColor(d.border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Icon(defaultProviderIcon).Style(s.Width(size*0.58), s.Height(size*0.58), s.TextColor(d.secondary))
	})
}

var (
	iconGeneral                = lineIcon(`<path d="M4 7h7M15 7h5M4 17h3M11 17h9"/><circle cx="13" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>`)
	iconServices               = lineIcon(`<path d="m12 3 8 4.5-8 4.5-8-4.5L12 3Z"/><path d="m4 12 8 4.5 8-4.5M4 16.5l8 4.5 8-4.5"/>`)
	iconOCR                    = lineIcon(`<path d="M8 3H5a2 2 0 0 0-2 2v3M16 3h3a2 2 0 0 1 2 2v3M8 21H5a2 2 0 0 1-2-2v-3M16 21h3a2 2 0 0 0 2-2v-3M7 12h10"/>`)
	iconStar                   = lineIcon(starPath)
	iconStarFilled             = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round">` + starPath + `</svg>`))
	iconChevronsRight          = lineIcon(`<path d="m6 17 5-5-5-5"/><path d="m13 17 5-5-5-5"/>`)
	iconAbout                  = lineIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 8h.01"/>`)
	iconSettings               = lineIcon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.08a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.08a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.08a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"/>`)
	iconRetry                  = lineIcon(`<path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/>`)
	iconBack                   = lineIcon(`<path d="m15 18-6-6 6-6"/>`)
	iconTrash                  = lineIcon(`<path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`)
	iconTranslate              = lineIcon(`<path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/>`)
	iconOriginal               = lineIcon(`<path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 5.5 5.5v0a5.5 5.5 0 0 1-5.5 5.5H11"/>`)
	iconAdd                    = lineIcon(`<path d="M12 5v14M5 12h14"/>`)
	iconPin                    = lineIcon(`<path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/>`)
	iconPinFilled              = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5" fill="none"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/></svg>`))
	iconSwap                   = lineIcon(`<path d="M5 8h13l-3-3M19 16H6l3 3"/>`)
	iconChevron                = lineIcon(`<path d="m9 6 6 6-6 6"/>`)
	resultChevron              = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="m9 6 6 6-6 6"/></svg>`))
	iconCopy                   = lineIcon(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`)
	iconSpeaker                = speakerIcon(speakerBodyPath + speakerInnerPath + speakerOuterPath)
	iconSpeakerStrong          = speakerIconStrong(speakerBodyPath + speakerInnerPath + speakerOuterPath)
	iconSpeakerBody            = speakerIcon(speakerBodyPath)
	iconSpeakerBodyStrong      = speakerIconStrong(speakerBodyPath)
	iconSpeakerWaveInner       = speakerIcon(speakerInnerPath)
	iconSpeakerWaveInnerStrong = speakerIconStrong(speakerInnerPath)
	iconSpeakerWaveOuter       = speakerIcon(speakerOuterPath)
	iconSpeakerWaveOuterStrong = speakerIconStrong(speakerOuterPath)
	iconCheck                  = lineIcon(`<path d="M5 12.5 9.8 17 19 7.5"/>`)
	iconEye                    = lineIcon(`<path d="M2.5 12s3.5-6 9.5-6 9.5 6 9.5 6-3.5 6-9.5 6S2.5 12 2.5 12Z"/><circle cx="12" cy="12" r="2.5"/>`)
	iconEyeOff                 = lineIcon(`<path d="M3 3 21 21"/><path d="M10.6 6.2c.5-.1.9-.2 1.4-.2 6 0 9.5 6 9.5 6a18 18 0 0 1-2.7 3.4M6.4 6.4C3.9 8.1 2.5 12 2.5 12s3.5 6 9.5 6c1.2 0 2.3-.2 3.3-.7"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/>`)
	iconGitHub                 = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"/></svg>`))
	iconExternalLink           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 11.5 11.5 4.5"/><path d="M5.8 4.5h5.7v5.7"/></svg>`))
)
