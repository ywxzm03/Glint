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
	SettingsWidth             = 680
	SettingsHeight            = 480
	TranslationWidth          = 400
	TranslationHeight         = 293
	TranslationMaxHeight      = 560
	OCRResultWidth            = 860
	OCRResultHeight           = 480
	settingsRailWidth         = 184
	settingsTopPadding        = 34
	translationTopPadding     = 12
	translationBottomPadding  = 8
	translationHeaderHeight   = 24
	translationLanguageHeight = 34
	composerBaseHeight        = 96
	composerMarginY           = 1
	resultHeaderHeight        = 26
	resultCardPaddingY        = 5
	resultCardBorder          = 1
	resultHeaderOnlyHeight    = resultHeaderHeight + 2*(resultCardPaddingY+resultCardBorder)
	resultBodyGap             = 3
	resultListPaddingY        = 4
	resultListGap             = 6
	resultChevronSize         = 19
	servicePreviewChevronSize = 19
	resultCopyFooterHeight    = 22
	servicePreviewHeight      = 42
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

type SettingsCommands struct {
	SavePreferences  func(settings.Config) (settings.Config, error)
	SaveService      func(domain.ServiceInstance, domain.CredentialValues) (settings.Config, error)
	DeleteService    func(string) (settings.Config, error)
	LoadSecrets      func(domain.ServiceInstance, int)
	ValidateService  func(domain.ServiceInstance, domain.CredentialValues, int)
	SetShortcutEvent func(bool)
	CommitShortcut   func(time.Time)
}

type Model struct {
	Section     Section
	Draft       string
	ShowDemo    bool
	Dark        bool
	Task        *domain.TaskSnapshot
	OnSubmit    func(string)
	Pinned      bool
	OnPinChange func(bool)

	OCRResultPinned      bool
	OnOCRResultPinChange func(bool)

	OnLayoutResize func()

	streams              map[string]*StreamingText
	streamQuery          string
	composerHeight       float32
	composerMeasureFrame bool
	pendingPaste         string
	languages            domain.LanguageChoice

	resultsScroll          ui.ScrollState
	resultsScrollActivity  scrollActivity
	composerScrollActivity scrollActivity
	resultLayouts          map[string]resultLayout
	ocrResultImage         *ui.Bitmap
	ocrResultImageWidth    int
	ocrResultImageHeight   int
	ocrResultText          string
	ocrResultBlocks        []domain.OCRBlock

	Config                   settings.Config
	persistedConfig          settings.Config
	ServiceDraft             *domain.ServiceInstance
	ServiceOptions           domain.ServiceOptions
	SecretValues             domain.CredentialValues
	SecretVisible            map[domain.ProviderFieldKey]bool
	SecretChanged            map[domain.ProviderFieldKey]bool
	ServiceSecretsLoading    bool
	SettingsNotice           string
	ServiceValidating        bool
	ServiceValidationMessage string
	ServiceValidationOK      bool
	SettingsCommands         SettingsCommands

	addingService          bool
	serviceSecretsToken    int
	serviceValidationToken int
	serviceBaseline        domain.ServiceInstance
	secretBaseline         domain.CredentialValues
	servicePersisted       bool
	shortcutCapture        shortcutTarget
	shortcutCandidate      string
	shortcutReadyAt        time.Time
	shortcutError          string
}

type resultLayout struct {
	expandedHeight float32
	collapsed      bool
	opening        bool
}

func NewModel() *Model {
	cfg := settings.DefaultConfig()
	return &Model{
		Section:         SectionGeneral,
		Dark:            true,
		Config:          cfg,
		persistedConfig: settings.CloneConfig(cfg),
	}
}

func (m *Model) SetConfig(cfg settings.Config) {
	m.Config = settings.CloneConfig(cfg)
	m.persistedConfig = settings.CloneConfig(cfg)
	m.Dark = cfg.Theme != "light"
}

func (m *Model) ShowTranslationDemo() {
	m.Draft = "设计不是装饰，而是让复杂的事情显得自然。"
	m.ShowDemo = true
}

func (m *Model) PrepareInputTranslation() {
	m.prepareFreshTranslation()
}

func (m *Model) PrepareExternalTranslation() {
	m.prepareFreshTranslation()
}

func (m *Model) prepareFreshTranslation() {
	m.Draft = ""
	m.ShowDemo = false
	m.ResetTask()
	m.composerHeight = 0
	m.composerMeasureFrame = false
	m.pendingPaste = ""
	m.composerScrollActivity = scrollActivity{}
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
		m.resultLayouts = nil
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

func (m *Model) ApplyDelta(serviceID, delta string, now time.Time) bool {
	if m.Task == nil {
		return false
	}
	for index := range m.Task.Results {
		result := &m.Task.Results[index]
		if result.ServiceID != serviceID {
			continue
		}
		result.State = "streaming"
		if m.streams == nil {
			m.streams = make(map[string]*StreamingText)
		}
		stream := m.streams[serviceID]
		if stream == nil {
			stream = NewStreamingText()
			stream.SetTarget(result.PartialText, now)
			m.streams[serviceID] = stream
		}
		stream.AppendTarget(delta, now)
		return true
	}
	return false
}

func (m *Model) ApplyServiceResult(result domain.ServiceResult, now time.Time) bool {
	if m.Task == nil {
		return false
	}
	for index := range m.Task.Results {
		if m.Task.Results[index].ServiceID != result.ServiceID {
			continue
		}
		m.Task.Results[index] = result
		if target := resultStreamTarget(result); target != "" {
			if m.streams == nil {
				m.streams = make(map[string]*StreamingText)
			}
			stream := m.streams[result.ServiceID]
			if stream == nil {
				stream = NewStreamingText()
				m.streams[result.ServiceID] = stream
			}
			stream.SetTarget(target, now)
		}
		return true
	}
	return false
}

func (m *Model) ResetTask() {
	m.Task = nil
	m.streams = nil
	m.streamQuery = ""
	m.resultsScroll = ui.ScrollState{}
	m.resultLayouts = nil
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
	return min(m.translationNaturalHeight(now), TranslationMaxHeight)
}

func (m *Model) translationChromeHeight() int {
	composerHeight := max(composerBaseHeight, int(math.Ceil(float64(m.composerHeight))))
	return translationTopPadding + translationHeaderHeight + composerHeight + 2*composerMarginY + translationLanguageHeight + translationBottomPadding
}

func (m *Model) translationNaturalHeight(now time.Time) int {
	chrome := m.translationChromeHeight()
	if m.Task != nil && len(m.Task.Results) > 0 {
		resultHeight := 2 * resultListPaddingY
		for index, result := range m.Task.Results {
			if index > 0 {
				resultHeight += resultListGap
			}
			layout := m.resultLayouts[result.ServiceID]
			if layout.collapsed {
				resultHeight += resultHeaderOnlyHeight
				continue
			}
			if layout.expandedHeight > 0 {
				resultHeight += int(math.Ceil(float64(layout.expandedHeight)))
				continue
			}
			text := resultTextAt(result, m.streams, now)
			estimated := estimatedResultCardHeight(text)
			if result.State == "succeeded" && result.Output != nil && text != "" {
				estimated += resultCopyFooterHeight
			}
			resultHeight += estimated
		}
		return chrome + resultHeight
	}
	if services := m.enabledTranslationServices(); len(services) > 0 {
		return chrome + 2*resultListPaddingY + len(services)*servicePreviewHeight + (len(services)-1)*resultListGap
	}
	return TranslationHeight + max(0, int(math.Ceil(float64(m.composerHeight-composerBaseHeight))))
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

func (m *Model) setResultLayout(id string, layout resultLayout) {
	previous := m.resultLayouts[id]
	if layout == previous {
		return
	}
	if m.resultLayouts == nil {
		m.resultLayouts = make(map[string]resultLayout)
	}
	m.resultLayouts[id] = layout
	if m.OnLayoutResize != nil && (previous.collapsed != layout.collapsed || previous.expandedHeight != layout.expandedHeight) {
		m.OnLayoutResize()
	}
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
		return resultHeaderOnlyHeight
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
	return resultHeaderOnlyHeight + resultBodyGap + lines*18
}
