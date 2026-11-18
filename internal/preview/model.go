package preview

import (
	"image"

	"glint/internal/domain"

	"github.com/egoist/mygo/ui"
)

const (
	SettingsWidth      = 680
	SettingsHeight     = 480
	TranslationWidth   = 400
	TranslationHeight  = 293
	settingsRailWidth  = 184
	settingsTopPadding = 34
)

type Mode uint8

const (
	ModeSettings Mode = iota
	ModeTranslation
)

type Section uint8

const (
	SectionGeneral Section = iota
	SectionServices
	SectionOCR
	SectionShortcuts
	SectionAbout
)

type Model struct {
	Section       Section
	Draft         string
	ShowDemo      bool
	Dark          bool
	LaunchAtLogin bool
	KeepParagraph bool
	ThemeChoice   int
	Task          *domain.TaskSnapshot
	OnSubmit      func(string)
	Pinned        bool
}

func NewModel() *Model {
	return &Model{
		Section:       SectionGeneral,
		Dark:          true,
		LaunchAtLogin: true,
		KeepParagraph: true,
		ThemeChoice:   1,
	}
}

func (m *Model) ShowTranslationDemo() {
	m.Draft = "设计不是装饰，而是让复杂的事情显得自然。"
	m.ShowDemo = true
}

func (m *Model) Render(mode Mode) *image.RGBA {
	return m.RenderScaled(mode, 1)
}

func (m *Model) RenderScaled(mode Mode, scale float32) *image.RGBA {
	var tester *ui.Tester
	switch mode {
	case ModeTranslation:
		tester = ui.NewTester(m.TranslationView, TranslationWidth, TranslationHeight)
	default:
		tester = ui.NewTester(m.SettingsView, SettingsWidth, SettingsHeight)
	}
	tester.SetScale(scale)
	tester.Frame()
	return tester.Image()
}
