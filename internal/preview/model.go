package preview

import (
	"image"
	"math"
	"strings"
	"time"
	"unicode"

	"glint/internal/domain"
	"glint/internal/settings"

	"github.com/egoist/mygo/ui"
)

const (
	SettingsWidth          = 680
	SettingsHeight         = 480
	TranslationWidth       = 400
	TranslationHeight      = 293
	TranslationMaxHeight   = 560
	settingsRailWidth      = 184
	settingsTopPadding     = 34
	composerBaseHeight     = 96
	resultHeaderHeight     = 26
	collapsedResultHeight  = 42
	resultChromeHeight     = 176
	resultChevronSize      = 15
	resultCopyFooterHeight = 22
	servicePreviewHeight   = 42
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
	SectionAbout
)

type Model struct {
	Section  Section
	Draft    string
	ShowDemo bool
	Dark     bool
	Task     *domain.TaskSnapshot
	OnSubmit func(string)
	Pinned   bool

	OnLayoutResize func()

	streams              map[string]*StreamingText
	streamQuery          string
	composerHeight       float32
	composerMeasureFrame bool
	pendingPaste         string

	resultsScroll          ui.ScrollState
	resultsScrollActivity  scrollActivity
	composerScrollActivity scrollActivity
	collapsedResults       map[string]bool
	resultHeights          map[string]float32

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
	serviceBaseline        domain.ServiceInstance
	secretBaseline         map[string]string
	servicePersisted       bool
}

func NewModel() *Model {
	return &Model{
		Section:         SectionGeneral,
		Dark:            true,
		Config:          settings.DefaultConfig(),
		ServiceCategory: "translate",
	}
}

func (m *Model) SetConfig(cfg settings.Config) {
	m.Config = cloneConfig(cfg)
	m.Dark = cfg.Theme != "light"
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
		m.resultsScroll = ui.ScrollState{}
		m.collapsedResults = make(map[string]bool)
		m.resultHeights = make(map[string]float32)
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
	m.resultsScroll = ui.ScrollState{}
	m.collapsedResults = nil
	m.resultHeights = nil
}

func (m *Model) StreamingActive(now time.Time) bool {
	for _, stream := range m.streams {
		if !stream.Settled(now) {
			return true
		}
	}
	return false
}

func (m *Model) TranslationWindowHeight(now time.Time) int {
	composerExtra := max(0, int(math.Ceil(float64(m.composerHeight-composerBaseHeight))))
	if m.Task != nil && len(m.Task.Results) > 0 {
		resultHeight := 8
		for index, result := range m.Task.Results {
			if index > 0 {
				resultHeight += 6
			}
			if m.collapsedResults[result.ServiceID] {
				resultHeight += collapsedResultHeight
				continue
			}
			if measured := m.resultHeights[result.ServiceID]; measured > 0 {
				resultHeight += int(math.Ceil(float64(measured)))
				continue
			}
			estimated := estimatedResultCardHeight(resultTextAt(result, m.streams, now))
			if result.State == "succeeded" && result.Output != nil && resultTextAt(result, m.streams, now) != "" {
				estimated += resultCopyFooterHeight + 3
			}
			resultHeight += estimated
		}
		return min(resultChromeHeight+composerExtra+resultHeight, TranslationMaxHeight)
	}
	if services := m.enabledTranslationServices(); len(services) > 0 {
		resultHeight := 8 + len(services)*servicePreviewHeight + max(0, len(services)-1)*6
		return min(resultChromeHeight+composerExtra+resultHeight, TranslationMaxHeight)
	}
	return min(TranslationHeight+composerExtra, TranslationMaxHeight)
}

func (m *Model) observeComposerHeight(height float32, c *ui.Context) {
	if height <= 0 {
		if !m.composerMeasureFrame {
			m.composerMeasureFrame = true
			c.AnimationFrame()
		}
		return
	}
	m.composerMeasureFrame = false
	if absFloat64(float64(m.composerHeight-height)) < 0.5 {
		return
	}
	hadHeight := m.composerHeight > 0
	m.composerHeight = height
	if hadHeight && m.OnLayoutResize != nil {
		m.OnLayoutResize()
	}
}

func (m *Model) observeResultHeight(id string, height float32, c *ui.Context) {
	if height <= 0 {
		c.AnimationFrame()
		return
	}
	if m.resultHeights == nil {
		m.resultHeights = make(map[string]float32)
	}
	if absFloat64(float64(m.resultHeights[id]-height)) < 0.5 {
		return
	}
	m.resultHeights[id] = height
	if m.OnLayoutResize != nil {
		m.OnLayoutResize()
	}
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
		return ""
	}
	if text := resultStreamTarget(result); text != "" {
		return text
	}
	return ""
}

func estimatedResultCardHeight(text string) int {
	if text == "" {
		return 44
	}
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
	return max(60, 42+lines*18)
}
