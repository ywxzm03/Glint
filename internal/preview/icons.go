package preview

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

func lineIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

func shapeIcon(inner string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`))
}

var (
	//go:embed assets/providers/zhipu.png
	zhipuIconPNG []byte
	//go:embed assets/providers/apple.png
	appleIconPNG []byte
	//go:embed assets/providers/apple_ocr.png
	appleOCRIconPNG []byte
	//go:embed assets/providers/volcengine.png
	volcengineIconPNG []byte
	//go:embed assets/providers/volcengine_ocr.png
	volcengineOCRIconPNG []byte
	//go:embed assets/providers/deepl.png
	deeplIconPNG []byte
	//go:embed assets/providers/openai.png
	openaiIconPNG []byte
)

var providerBitmaps = map[string]*ui.Bitmap{
	"智谱":           mustProviderBitmap(zhipuIconPNG),
	"macOS 离线识别":   mustProviderBitmap(appleOCRIconPNG),
	"离线文本识别":       mustProviderBitmap(appleOCRIconPNG),
	"macOS 离线文本识别": mustProviderBitmap(appleOCRIconPNG),
	"火山 OCR":       mustProviderBitmap(volcengineOCRIconPNG),
	"火山翻译":         mustProviderBitmap(volcengineIconPNG),
	"DeepL":        mustProviderBitmap(deeplIconPNG),
	"OpenAI":       mustProviderBitmap(openaiIconPNG),
	"OpenAI 兼容":    mustProviderBitmap(openaiIconPNG),
	"系统翻译":         mustProviderBitmap(appleIconPNG),
}

func mustProviderBitmap(data []byte) *ui.Bitmap {
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	return bitmap
}

func previewProviderIcon(name string) *ui.Bitmap {
	return providerBitmaps[name]
}

func providerVisualFor(name string) *ui.SVG {
	switch name {
	case "macOS 离线识别", "系统翻译", "macOS 离线文本识别":
		return shapeIcon(`<path d="M8 4H4v4M16 4h4v4M8 20H4v-4M16 20h4v-4"/><path d="M7 14h3l2-5 2 5h3"/>`)
	default:
		return shapeIcon(`<rect x="4" y="4" width="16" height="16" rx="4"/><path d="M8 12h8M12 8v8"/>`)
	}
}

func providerMark(c *ui.Context, name string, size float32) {
	if bitmap := previewProviderIcon(name); bitmap != nil {
		ui.Image(c, bitmap).Size(size, size).ClipInset(0, 0, 0, 0, size*0.23)
		return
	}
	ui.Box(c).Size(size, size).Radius(size * 0.23).Background(ui.Hex("#34373C")).Center().Children(func() {
		ui.Icon(c, providerVisualFor(name)).Size(size*0.64, size*0.64).TextColor(ui.Hex("#F2F3F5"))
	})
}

var (
	logoMark     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 36 24"><path fill="currentColor" d="M1 22 11.3 3.4 21.4 20.2 18.8 22h-4.1L11.3 15.8 5.9 22H1Zm17 0 4.8-9.4L30.2 22h-4.3l-3-6.1-2.1 4.1-1-2.1L18 22Z"/></svg>`))
	iconGeneral  = lineIcon(`<path d="M4 7h7M15 7h5M4 17h3M11 17h9"/><circle cx="13" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>`)
	iconServices = lineIcon(`<path d="m12 3 8 4.5-8 4.5-8-4.5L12 3Z"/><path d="m4 12 8 4.5 8-4.5M4 16.5l8 4.5 8-4.5"/>`)
	iconOCR      = lineIcon(`<path d="M8 3H5a2 2 0 0 0-2 2v3M16 3h3a2 2 0 0 1 2 2v3M8 21H5a2 2 0 0 1-2-2v-3M16 21h3a2 2 0 0 0 2-2v-3M7 12h10"/>`)
	iconCommand  = lineIcon(`<path d="M9 6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6Z"/>`)
	iconAbout    = lineIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 8h.01"/>`)
	iconPin      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 36" fill="none">
<path fill="currentColor" d="M6.4 0h11.2C19.6 0 21 1.2 21 2.8s-1.4 2.8-3.4 2.8h-2.4v4.1C19.9 11 23.7 15.3 24 21.2c0 .45-.35.8-.8.8H.8c-.45 0-.8-.35-.8-.8.3-5.9 4.1-10.2 8.8-11.5V5.6H6.4C4.4 5.6 3 4.4 3 2.8S4.4 0 6.4 0Z"/>
<path stroke="currentColor" stroke-width="1.4" stroke-linecap="round" d="M9.8 20.8c.35 4.5 1.1 10.1 1.65 14.8M14.2 20.8c-.35 4.5-1.1 10.1-1.65 14.8"/>
</svg>`))
	iconSwap    = lineIcon(`<path d="M5 8h12l-3-3M19 16H7l3 3"/>`)
	iconChevron = lineIcon(`<path d="m9 6 6 6-6 6"/>`)
)
