package preview

import (
	"image"
	"strings"
	"time"
	"unicode"

	"glint/internal/domain"
	"glint/internal/settings"

	"github.com/egoist/mygo/ui"
)

const (
	SettingsWidth        = 680
	SettingsHeight       = 480
	TranslationWidth     = 400
	TranslationHeight    = 293
	TranslationMaxHeight = 560
	settingsRailWidth    = 184
	settingsTopPadding   = 34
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

	streams     map[string]*StreamingText
	streamQuery string

	Config                   settings.Config
	AddingService            bool
	ServiceCategory          string
	ServiceDraft             *domain.ServiceInstance
	ServiceOptions           map[string]string
	SecretValues             map[string]string
	SecretVisible            map[string]bool
	SecretChanged            map[string]bool
	ServiceEditing           bool
	SettingsNotice           string
	ServiceValidating        bool
	ServiceValidationMessage string
	ServiceValidationOK      bool
	OnSavePreferences        func(settings.Config) (settings.Config, error)
	OnSaveService            func(domain.ServiceInstance, map[string]string) (settings.Config, error)
	OnDeleteService          func(string) (settings.Config, error)
	OnLoadServiceSecrets     func(domain.ServiceInstance) (map[string]string, error)
	OnValidateService        func(domain.ServiceInstance, map[string]string, int)

	serviceValidationToken int
	validationSavePending  bool
}

func NewModel() *Model {
	return &Model{
		Section:         SectionGeneral,
		Dark:            true,
		LaunchAtLogin:   true,
		KeepParagraph:   true,
		ThemeChoice:     1,
		Config:          settings.DefaultConfig(),
		ServiceCategory: "translate",
	}
}

func (m *Model) SetConfig(cfg settings.Config) {
	m.Config = cloneConfig(cfg)
	m.Dark = cfg.Theme != "light"
	m.KeepParagraph = cfg.KeepTranslationParagraphs
}

func (m *Model) ShowTranslationDemo() {
	m.Draft = "设计不是装饰，而是让复杂的事情显得自然。"
	m.ShowDemo = true
}

func (m *Model) SetTask(task *domain.TaskSnapshot, now time.Time) {
	if task == nil {
		m.ResetTask()
		return
	}
	if task.Ref.QueryID != m.streamQuery {
		m.streams = make(map[string]*StreamingText)
		m.streamQuery = task.Ref.QueryID
	} else if m.streams == nil {
		m.streams = make(map[string]*StreamingText)
	}
	m.Task = task

	current := make(map[string]struct{}, len(task.Results))
	for _, result := range task.Results {
		text := resultStreamTarget(result)
		if text == "" {
			continue
		}
		current[result.ServiceID] = struct{}{}
		stream := m.streams[result.ServiceID]
		if stream == nil {
			stream = NewStreamingText()
			m.streams[result.ServiceID] = stream
		}
		stream.SetTarget(text, now)
	}
	for serviceID := range m.streams {
		if _, ok := current[serviceID]; !ok {
			delete(m.streams, serviceID)
		}
	}
}

func (m *Model) ResetTask() {
	m.Task = nil
	m.streams = nil
	m.streamQuery = ""
}

func (m *Model) StreamingActive(now time.Time) bool {
	for _, stream := range m.streams {
		if !stream.Settled(now) {
			return true
		}
	}
	return false
}

// TranslationWindowHeight returns the current animated target for the visible
// text. It uses the full task when streaming state is absent.
func (m *Model) TranslationWindowHeight(now time.Time) int {
	if m.Task == nil || len(m.Task.Results) == 0 {
		return TranslationHeight
	}
	resultHeight := 8
	for index, result := range m.Task.Results {
		if index > 0 {
			resultHeight += 6
		}
		resultHeight += estimatedResultCardHeight(resultTextAt(result, m.streams, now))
	}
	return min(max(TranslationHeight, 150+resultHeight), TranslationMaxHeight)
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

// TranslationWindowHeight returns a bounded native-window height for the
// visible streaming result cards.
func TranslationWindowHeight(task *domain.TaskSnapshot) int {
	if task == nil || len(task.Results) == 0 {
		return TranslationHeight
	}
	resultHeight := 8
	for i, result := range task.Results {
		if i > 0 {
			resultHeight += 6
		}
		resultHeight += estimatedResultCardHeight(resultText(result))
	}
	return min(max(TranslationHeight, 150+resultHeight), TranslationMaxHeight)
}

func resultStreamTarget(result domain.ServiceResult) string {
	switch {
	case result.Error != nil:
		return result.Error.Message
	case result.Output != nil:
		return result.Output.Text
	case result.PartialText != "":
		return result.PartialText
	default:
		return ""
	}
}

func resultTextAt(result domain.ServiceResult, streams map[string]*StreamingText, now time.Time) string {
	if stream := streams[result.ServiceID]; stream != nil {
		if text := stream.VisibleText(now); text != "" {
			return text
		}
		return "正在翻译…"
	}
	if text := resultStreamTarget(result); text != "" {
		return text
	}
	return "正在翻译…"
}

func resultText(result domain.ServiceResult) string {
	if text := resultStreamTarget(result); text != "" {
		return text
	}
	return "正在翻译…"
}

func estimatedResultCardHeight(text string) int {
	const unitsPerLine = 60
	lines := 0
	for _, paragraph := range strings.Split(text, "\n") {
		units := 0
		for _, value := range paragraph {
			if unicode.Is(unicode.Han, value) || unicode.Is(unicode.Hiragana, value) ||
				unicode.Is(unicode.Katakana, value) || unicode.Is(unicode.Hangul, value) {
				units += 2
				continue
			}
			units++
		}
		lines += max(1, (units+unitsPerLine-1)/unitsPerLine)
	}
	return max(60, 38+lines*16)
}
