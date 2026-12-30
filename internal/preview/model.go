package preview

import (
	"image"
	"math"
	"strings"
	"time"
	"unicode"

	"glint/internal/domain"
	"glint/internal/i18n"
	"glint/internal/settings"
	"glint/internal/textutil"

	"github.com/egoist/mygo/ui"
)

const (
	SettingsWidth             = 835
	SettingsHeight            = 640
	TranslationWidth          = 416
	TranslationHeight         = 312
	TranslationMaxHeight      = 580
	OCRResultWidth            = 880
	OCRResultHeight           = 500
	settingsRailWidth         = 188
	settingsTopPadding        = 34
	translationTopPadding     = 10
	translationBottomPadding  = 8
	translationHeaderHeight   = 24
	translationLanguageHeight = 34
	composerBaseHeight        = 102
	composerMinLines          = 3
	composerMaxLines          = 7
	composerLineHeight        = 20
	composerMarginY           = 4
	resultHeaderHeight        = 24
	resultCardPaddingY        = 8
	resultCardBorder          = 1
	resultHeaderOnlyHeight    = resultHeaderHeight + 2*(resultCardPaddingY+resultCardBorder)
	resultBodyGap             = 6
	resultListPaddingY        = 4
	resultListGap             = 8
	resultChevronSize         = 16
	servicePreviewHeight      = 40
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
	SectionFavorites
	SectionAbout
)

type UpdateState struct {
	AutomaticChecks    bool
	AutomaticDownloads bool
	LastCheck          time.Time
	AvailableVersion   string
	Installed          bool
}

type SettingsCommands struct {
	SavePreferences       func(settings.Config) (settings.Config, error)
	SaveService           func(domain.ServiceInstance, domain.CredentialValues) (settings.Config, error)
	DeleteService         func(string) (settings.Config, error)
	LoadSecrets           func(domain.ServiceInstance, int)
	ValidateService       func(domain.ServiceInstance, domain.CredentialValues, int)
	FetchModels           func(domain.ServiceInstance, domain.CredentialValues, int)
	SetShortcutEvent      func(bool)
	CommitShortcut        func(time.Time)
	SetLaunchAtLogin      func(bool) error
	SetAutomaticChecks    func(bool)
	SetAutomaticDownloads func(bool)
	CheckForUpdates       func()
	RelaunchForUpdate     func()
}

type Model struct {
	Section          Section
	Draft            string
	ShowDemo         bool
	Dark             bool
	systemDark       bool
	Locale           string
	systemLocale     string
	Task             *domain.TaskSnapshot
	OnSubmit         func(string)
	OnLookupWord     func(string)
	OnSpeak          func(text, language string, started func(), finished func(error))
	OnOpenSettings   func(Section)
	OnAddFavorite    func(domain.Favorite) ([]domain.Favorite, error)
	OnDeleteFavorite func(string) ([]domain.Favorite, error)
	Pinned           bool
	OnPinChange      func(bool)

	OCRResultPinned      bool
	OnOCRResultPinChange func(bool)
	OnOCRTranslate       func(domain.TranslateRequest, func(string, error)) func()
	OnOCRRetry           func()

	OnLayoutResize func()

	streams            map[string]*StreamingText
	streamQuery        string
	translationVisible bool
	composerHeight     float32
	languages          domain.LanguageChoice
	swapCount          int
	copiedAt           map[string]time.Time
	speechView         *ui.Signal[speechPlayback]

	resultsScroll          *ui.ScrollState
	resultsScrollActivity  scrollActivity
	composerScrollActivity scrollActivity
	resultLayouts          map[string]resultLayout
	ocrResultImage         *ui.Bitmap
	ocrResultImageWidth    int
	ocrResultImageHeight   int
	ocrResultText          string
	ocrResultBlocks        []domain.OCRBlock
	ocrResultDownscaled    bool
	ocrRecognizing         bool
	ocrError               *domain.Failure
	ocrTranslation         *ui.Signal[ocrTranslationState]
	ocrTranslationCancel   func()
	ocrTranslationRequest  uint64

	darkView      *ui.Signal[bool]
	localeView    *ui.Signal[string]
	sectionView   *ui.Signal[Section]
	draftView     *ui.Signal[string]
	languagesView *ui.Signal[uint64]
	resultsView   *ui.Signal[uint64]
	configView    *ui.Signal[uint64]
	serviceView   *ui.Signal[uint64]
	serviceStatus *ui.Signal[uint64]
	shortcutView  *ui.Signal[uint64]
	ocrView           *ui.Signal[uint64]
	ocrPinnedView     *ui.Signal[bool]
	updateView        *ui.Signal[uint64]
	launchAtLoginView *ui.Signal[uint64]
	LaunchAtLogin     bool
	favoritesView *ui.Signal[uint64]

	Favorites               []domain.Favorite
	selectedFavoriteID      string
	pendingDeleteFavoriteID string
	confirmDeleteFavorite   *ui.Signal[bool]
	favoriteSeq             uint64

	AppVersion               string
	UpdateState              UpdateState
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
	ServiceModels            []string
	ServiceModelsLoading     bool
	ServiceModelsLoaded      bool
	ServiceModelsFetchFailed bool
	ServiceModelError        string
	serviceInputScrolls      map[domain.ProviderFieldKey]*ui.ScrollState
	serviceModelOpen         *ui.Signal[bool]
	serviceModelHighlight    *ui.Signal[string]
	serviceModelListScroll   *ui.ScrollState
	serviceModelFiltering    bool
	serviceModelSuppressOpen bool
	SettingsCommands         SettingsCommands

	addingService          *ui.Signal[bool]
	confirmDelete          *ui.Signal[bool]
	confirmDiscard         *ui.Signal[bool]
	pendingDiscardAction   func()
	serviceSecretsToken    int
	serviceValidationToken int
	serviceModelsToken     int
	pendingModelSave       bool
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
}

func NewModel() *Model {
	cfg := settings.DefaultConfig()
	return &Model{
		Section:                SectionGeneral,
		Dark:                   true,
		systemDark:             true,
		Locale:                 i18n.LangZH,
		UpdateState:            UpdateState{AutomaticChecks: true},
		Config:                 cfg,
		persistedConfig:        settings.CloneConfig(cfg),
		darkView:               ui.NewSignal(true),
		localeView:             ui.NewSignal(i18n.LangZH),
		sectionView:            ui.NewSignal(SectionGeneral),
		draftView:              ui.NewSignal(""),
		languagesView:          ui.NewSignal(uint64(0)),
		resultsView:            ui.NewSignal(uint64(0)),
		speechView:             ui.NewSignal(speechPlayback{}),
		configView:             ui.NewSignal(uint64(0)),
		serviceView:            ui.NewSignal(uint64(0)),
		serviceStatus:          ui.NewSignal(uint64(0)),
		shortcutView:           ui.NewSignal(uint64(0)),
		ocrView:                ui.NewSignal(uint64(0)),
		ocrPinnedView:          ui.NewSignal(false),
		ocrTranslation:         ui.NewSignal(ocrTranslationState{}),
		updateView:             ui.NewSignal(uint64(0)),
		launchAtLoginView:      ui.NewSignal(uint64(0)),
		favoritesView:          ui.NewSignal(uint64(0)),
		resultsScroll:          ui.NewScrollState(),
		serviceInputScrolls:    make(map[domain.ProviderFieldKey]*ui.ScrollState),
		serviceModelOpen:       ui.NewSignal(false),
		serviceModelHighlight:  ui.NewSignal(""),
		serviceModelListScroll: ui.NewScrollState(),
		addingService:          ui.NewSignal(false),
		confirmDelete:          ui.NewSignal(false),
		confirmDiscard:         ui.NewSignal(false),
		confirmDeleteFavorite:  ui.NewSignal(false),
		translationVisible:     true,
	}
}

func (m *Model) SetTranslationVisible(visible bool) {
	if m.translationVisible == visible {
		return
	}
	m.translationVisible = visible
	if visible {
		m.resultsView.Update(nextRevision)
	}
}

func (m *Model) TranslationVisible() bool {
	return m.translationVisible
}

func nextRevision(revision uint64) uint64 { return revision + 1 }

func (m *Model) serviceInputScrollState(key domain.ProviderFieldKey) *ui.ScrollState {
	if m.serviceInputScrolls == nil {
		m.serviceInputScrolls = make(map[domain.ProviderFieldKey]*ui.ScrollState)
	}
	state := m.serviceInputScrolls[key]
	if state == nil {
		state = ui.NewScrollState()
		m.serviceInputScrolls[key] = state
	}
	return state
}

func (m *Model) SetDraft(text string) {
	if m.Draft != text {
		m.composerHeight = 0
	}
	m.Draft = text
	m.draftView.Set(text)
}

func (m *Model) SetSection(section Section) {
	if m.Section != section {
		m.CancelShortcutCapture()
		if m.Section == SectionFavorites {
			m.cancelDeleteFavorite()
			m.resetFavoritesSpeech()
		}
	}
	m.Section = section
	if m.sectionView != nil {
		m.sectionView.Set(section)
	}
}

func (m *Model) openSettings(section Section) {
	if m.OnOpenSettings != nil {
		m.OnOpenSettings(section)
	}
}

func (m *Model) providerIDForService(serviceID string) domain.ProviderID {
	switch serviceID {
	case "demo-zhipu":
		return domain.ProviderZhipu
	case "demo-deepl":
		return domain.ProviderDeepL
	}
	for _, service := range m.Config.Services {
		if service.ID == serviceID {
			return service.ProviderID
		}
	}
	return ""
}

func (m *Model) retryTranslation() {
	text := strings.TrimSpace(m.Draft)
	if text == "" && m.Task != nil {
		text = strings.TrimSpace(m.Task.SourceText)
	}
	if text != "" {
		m.submitDraft(text)
	}
}

func (m *Model) localizedResultTarget(result domain.ServiceResult) string {
	if result.Error != nil {
		return m.messages().FailureMessage(result.Error.Code, result.Error.Message)
	}
	return resultStreamTarget(result)
}

func (m *Model) localizedResultTextAt(result domain.ServiceResult, now time.Time) string {
	if result.Error != nil {
		return m.messages().FailureMessage(result.Error.Code, result.Error.Message)
	}
	return resultTextAt(result, m.streams, now)
}

func (m *Model) SetConfig(cfg settings.Config) {
	m.Config = settings.CloneConfig(cfg)
	m.persistedConfig = settings.CloneConfig(cfg)
	m.syncDarkMode()
	m.syncLocale()
	m.configView.Update(nextRevision)
}

func (m *Model) SetAppVersion(version string) {
	m.AppVersion = version
	m.updateView.Update(nextRevision)
}

func (m *Model) SetUpdateState(state UpdateState) {
	m.UpdateState = state
	m.updateView.Update(nextRevision)
}

func (m *Model) SetLaunchAtLogin(enabled bool) {
	m.LaunchAtLogin = enabled
	m.launchAtLoginView.Update(nextRevision)
}

func (m *Model) setLaunchAtLogin(enabled bool) {
	defer m.serviceStatus.Update(nextRevision)
	defer m.launchAtLoginView.Update(nextRevision)
	if m.SettingsCommands.SetLaunchAtLogin == nil {
		m.SettingsNotice = m.messages().LaunchAtLoginFailed
		return
	}
	if err := m.SettingsCommands.SetLaunchAtLogin(enabled); err != nil {
		m.SettingsNotice = m.messages().LaunchAtLoginFailed
		return
	}
	m.LaunchAtLogin = enabled
	m.SettingsNotice = ""
}

// SetSystemDark updates the resolved appearance used when Theme is "system".
func (m *Model) SetSystemDark(dark bool) {
	m.systemDark = dark
	m.syncDarkMode()
}

// SetSystemLocale updates the resolved system locale used when Language is "system".
func (m *Model) SetSystemLocale(locale string) {
	m.systemLocale = locale
	m.syncLocale()
}

func (m *Model) syncLocale() {
	m.Locale = i18n.Resolve(m.Config.Language, m.systemLocale)
	m.localeView.Set(m.Locale)
}

func (m *Model) messages() i18n.Messages {
	return i18n.For(m.Locale)
}

func (m *Model) syncDarkMode() {
	switch m.Config.Theme {
	case "light":
		m.Dark = false
	case "system":
		m.Dark = m.systemDark
	default:
		m.Dark = true
	}
	m.darkView.Set(m.Dark)
}

func (m *Model) ShowTranslationDemo() {
	m.SetDraft(m.messages().DemoSource)
	m.ShowDemo = true
	m.resultsView.Update(nextRevision)
}

func (m *Model) PrepareInputTranslation() {
	m.prepareFreshTranslation()
}

func (m *Model) PrepareExternalTranslation() {
	m.prepareFreshTranslation()
}

// PrepareLookup resets the translation pane for a word jumped to from a dictionary link
// and adjusts the language pair so English/Chinese lookups translate cleanly.
func (m *Model) PrepareLookup(word string) {
	trimmed := strings.TrimSpace(word)
	m.ShowDemo = false
	m.ResetTask()
	m.composerHeight = 0
	m.composerScrollActivity = scrollActivity{}
	m.SetDraft(trimmed)

	current := m.TranslationLanguages()
	next := domain.LanguageChoice{Source: automaticLanguage, Target: current.Target}
	detected := textutil.DetectScriptLanguage(trimmed)
	switch {
	case strings.HasPrefix(detected, "zh-") && strings.HasPrefix(next.Target, "zh-"):
		next.Target = defaultSwapFallback
	case detected == "" && next.Target == "en" && isASCIIWordText(trimmed):
		if m.Config.DefaultTarget != "" && m.Config.DefaultTarget != "en" && m.Config.DefaultTarget != automaticLanguage {
			next.Target = m.Config.DefaultTarget
		} else {
			next.Target = "zh-Hans"
		}
	}
	m.languages = next
	if m.languagesView != nil {
		m.languagesView.Update(nextRevision)
	}
	if m.favoritesView != nil {
		m.favoritesView.Update(nextRevision)
	}
}

func (m *Model) lookupWord(word string) {
	trimmed := strings.TrimSpace(word)
	if trimmed == "" {
		return
	}
	if m.OnLookupWord != nil {
		m.OnLookupWord(trimmed)
		return
	}
	m.PrepareLookup(trimmed)
	m.submitDraft(trimmed)
}

func isASCIIWordText(text string) bool {
	hasLetter := false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			hasLetter = true
		} else if c > 127 {
			return false
		}
	}
	return hasLetter
}

func (m *Model) prepareFreshTranslation() {
	m.SetDraft("")
	m.ShowDemo = false
	m.ResetTask()
	m.composerHeight = 0
	m.composerScrollActivity = scrollActivity{}
}

func (m *Model) SetTask(task *domain.TaskSnapshot, now time.Time) {
	if task == nil {
		m.ResetTask()
		return
	}
	if task.Ref.QueryID != m.streamQuery {
		m.resetTranslationSpeech()
		m.streams = make(map[string]*StreamingText)
		m.streamQuery = task.Ref.QueryID

		m.resultsScroll.ScrollTo(0, 0)
		m.resultLayouts = nil
		m.copiedAt = nil
	} else if m.streams == nil {
		m.streams = make(map[string]*StreamingText)
	}
	m.Task = task

	current := make(map[string]struct{}, len(task.Results))
	for _, result := range task.Results {
		if result.Output != nil && result.Output.Dictionary != nil {
			continue
		}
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
	m.resultsView.Update(nextRevision)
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
		m.resultsView.Update(nextRevision)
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
		if result.Output != nil && result.Output.Dictionary != nil {
			delete(m.streams, result.ServiceID)
		} else if target := resultStreamTarget(result); target != "" {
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
		m.resultsView.Update(nextRevision)
		return true
	}
	return false
}

func (m *Model) ResetTask() {
	m.Task = nil
	m.streams = nil
	m.streamQuery = ""
	m.resetTranslationSpeech()

	m.resultsScroll.ScrollTo(0, 0)
	m.resultLayouts = nil
	m.copiedAt = nil
	m.resultsView.Update(nextRevision)
}

func (m *Model) markCopied(key string, now time.Time) {
	if m.copiedAt == nil {
		m.copiedAt = make(map[string]time.Time)
	}
	m.copiedAt[key] = now
}

func (m *Model) isRecentlyCopied(key string, now time.Time) bool {
	if m.copiedAt == nil {
		return false
	}
	at, ok := m.copiedAt[key]
	if !ok {
		return false
	}
	if now.Sub(at) < copyFeedbackDuration {
		return true
	}
	delete(m.copiedAt, key)
	return false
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

func (m *Model) effectiveComposerHeight() int {
	if m.composerHeight > 0 {
		return max(composerBaseHeight, int(math.Ceil(float64(m.composerHeight))))
	}
	return estimatedComposerHeight(m.Draft)
}

func (m *Model) translationChromeHeight() int {
	return translationTopPadding + translationHeaderHeight + m.effectiveComposerHeight() + 2*composerMarginY + translationLanguageHeight + translationBottomPadding
}

func (m *Model) translationNaturalHeight(now time.Time) int {
	chrome := m.translationChromeHeight()
	if m.Task != nil && len(m.Task.Results) > 0 {
		resultHeight := 2 * resultListPaddingY
		for index, result := range m.Task.Results {
			if index > 0 {
				resultHeight += resultListGap
			}
			resultHeight += m.serviceResultCardHeight(result, now)
		}
		return chrome + resultHeight
	}
	if m.Task != nil && m.Task.Error != nil {
		errText := m.messages().FailureMessage(m.Task.Error.Code, m.Task.Error.Message)
		return chrome + 2*resultListPaddingY + m.resultCardHeight("task-error", errText)
	}
	if services := m.enabledTranslationServices(); len(services) > 0 {
		return chrome + 2*resultListPaddingY + len(services)*servicePreviewHeight + (len(services)-1)*resultListGap
	}
	return TranslationHeight + (m.effectiveComposerHeight() - composerBaseHeight)
}

func (m *Model) serviceResultCardHeight(result domain.ServiceResult, now time.Time) int {
	layout := m.resultLayouts[result.ServiceID]
	if layout.collapsed {
		return resultHeaderOnlyHeight
	}
	if layout.expandedHeight > 0 {
		return int(math.Ceil(float64(layout.expandedHeight)))
	}
	if result.Error == nil && result.Output != nil && result.Output.Dictionary != nil {
		return estimatedDictionaryCardHeight(result.Output.Dictionary)
	}
	return estimatedResultCardHeight(m.localizedResultTextAt(result, now))
}

func (m *Model) resultCardHeight(id, text string) int {
	layout := m.resultLayouts[id]
	if layout.collapsed {
		return resultHeaderOnlyHeight
	}
	if layout.expandedHeight > 0 {
		return int(math.Ceil(float64(layout.expandedHeight)))
	}
	return estimatedResultCardHeight(text)
}

func (m *Model) observeComposerHeight(height float32) {
	if height <= 0 {
		return
	}
	if m.composerHeight > 0 && absFloat64(float64(m.composerHeight-height)) < 0.5 {
		return
	}
	previous := m.effectiveComposerHeight()
	m.composerHeight = height
	if m.effectiveComposerHeight() != previous && m.OnLayoutResize != nil {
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
	defer tester.Close()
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

func estimatedComposerHeight(text string) int {
	if text == "" {
		return composerBaseHeight
	}
	const unitsPerLine = 56
	lines := max(composerMinLines, min(composerMaxLines, estimatedLineCount(text, unitsPerLine)))
	return composerBaseHeight + (lines-composerMinLines)*composerLineHeight
}

func estimatedResultCardHeight(text string) int {
	if text == "" {
		return resultHeaderOnlyHeight
	}
	const unitsPerLine = 56
	return resultHeaderOnlyHeight + resultBodyGap + estimatedLineCount(text, unitsPerLine)*21
}

func estimatedLineCount(text string, unitsPerLine int) int {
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
	return lines
}
