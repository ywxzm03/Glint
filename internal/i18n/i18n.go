package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

const (
	SettingSystem = "system"
	LangZH        = "zh-Hans"
	LangEN        = "en"
)

var activeLocale atomic.Value

func init() {
	activeLocale.Store(LangZH)
}

// NormalizeSetting converts a stored or user-supplied language setting into one
// of SettingSystem, LangZH, or LangEN.
func NormalizeSetting(value string) string {
	trimmed := strings.TrimSpace(value)
	lower := strings.ToLower(strings.ReplaceAll(trimmed, "_", "-"))
	switch {
	case lower == "" || lower == SettingSystem:
		return SettingSystem
	case lower == "zh" || strings.HasPrefix(lower, "zh-"):
		return LangZH
	case lower == "en" || strings.HasPrefix(lower, "en-"):
		return LangEN
	default:
		return SettingSystem
	}
}

// Resolve returns the active UI language tag (LangZH or LangEN) for a language
// setting and the host/system locale reported by MyGo.
func Resolve(setting, systemLocale string) string {
	switch NormalizeSetting(setting) {
	case LangZH:
		return LangZH
	case LangEN:
		return LangEN
	default:
		lower := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(systemLocale), "_", "-"))
		if lower == "" || lower == "zh" || strings.HasPrefix(lower, "zh-") {
			return LangZH
		}
		return LangEN
	}
}

// MyGoLocaleTag converts a Glint language setting into the tag passed to
// mygo.App.SetLocale ("" follows the system language).
func MyGoLocaleTag(setting string) string {
	switch NormalizeSetting(setting) {
	case LangZH:
		return LangZH
	case LangEN:
		return LangEN
	default:
		return ""
	}
}

// SetActive updates the process-wide active UI locale used by non-view desktop
// components (menus, overlay hints, notifications).
func SetActive(locale string) {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "en") {
		activeLocale.Store(LangEN)
		return
	}
	activeLocale.Store(LangZH)
}

// Active returns the process-wide active UI locale (LangZH or LangEN).
func Active() string {
	if value, ok := activeLocale.Load().(string); ok && value != "" {
		return value
	}
	return LangZH
}

// Messages holds localized UI copy for one language.
type Messages struct {
	Locale string

	// Navigation & settings pages
	NavGeneral   string
	NavServices  string
	NavOCR       string
	NavFavorites string
	NavAbout     string

	// General settings
	ShortcutsGroup    string
	HotkeySelection   string
	HotkeySelectionD  string
	HotkeyScreenshot  string
	HotkeyScreenshotD string
	HotkeyInput       string
	HotkeyInputD      string
	TranslationGroup          string
	DefaultTargetLang         string
	KeepParagraphs            string
	KeepParagraphsD           string
	TranslationWindowPosition string
	WindowPositionCenter      string
	WindowPositionLeft        string
	WindowPositionRight       string
	WindowPositionCursor      string
	AppearanceGroup           string
	ThemeLabel        string
	ThemeLight        string
	ThemeDark         string
	ThemeSystem       string
	LanguageLabel     string
	LanguageSystem      string
	LanguageZH          string
	LanguageEN          string
	SystemGroup         string
	LaunchAtLogin       string
	LaunchAtLoginFailed string

	// OCR settings
	ScreenshotOCRGroup string
	ShortcutLabel      string
	HotkeyOCRD         string
	OutputGroup        string
	KeepOCRParagraphs  string
	KeepOCRParagraphsD string
	OCRAutoCopy        string
	OCRAutoCopyD       string

	OCRAutoTranslate           string
	OCRAutoTranslateD          string
	OCRPinOnSelectionTranslate string
	OCRTranslationProvider     string

	// About & updates
	AboutTagline       string
	UpdatesGroup       string
	AutoCheckUpdates   string
	AutoCheckBase      string
	AutoDownloads      string
	AutoDownloadsD     string
	CurrentVersion     string
	UnknownVersion     string
	CheckForUpdates    string
	RestartToUpdate    string
	UpdateAvailableFmt string
	UpdateReadyFmt     string
	UpdateReadyGeneric string
	LastCheckedPrefix  string
	JustNow            string
	MinutesAgoFmt      string
	HoursAgoFmt        string
	DaysAgoFmt         string
	LinksGroup         string
	GitHubSubtitle     string

	// Services page & editor
	ServiceGroupTranslate   string
	ServiceGroupOCR         string
	UnsavedBadge            string
	AddService              string
	DeleteService           string
	SelectServicePrompt     string
	Cancel                  string
	Back                    string
	Save                    string
	Delete                  string
	Discard                 string
	Retry                   string
	OpenSettings            string
	ConfirmDeleteServiceFmt string
	ConfirmDiscardService   string
	Validate                string
	Validating              string
	ValidationPassed        string
	ValidationTimedOut      string
	ServiceFormLabel        string
	ServiceActionsLabel     string
	NoServiceConfigNeeded   string
	DictPhrases             string
	DictPhoneticUK          string
	DictPhoneticUS          string
	LoadingSecrets          string
	SecretsReadFailed       string
	SecretsIncomplete       string
	UnknownService          string
	ServiceSaveUnavail      string
	ServiceDeleteUnavail    string
	ServiceValidateUnavail  string
	FetchModels             string
	FetchingModels          string
	ModelsFetchedFmt        string
	FetchFailed             string
	FetchModelsUnavail      string
	ModelNotFound           string
	APIKeyRequired          string
	PrefsSaveUnavail        string
	ModeGeneral             string
	ModeTextBlock           string

	// Shortcuts
	ShortcutUnset      string
	ShortcutRecording  string
	ShortcutConflict   string
	ShortcutSaveFailed string

	// Translation & OCR windows
	SourceLabel           string
	TargetLabel           string
	AutoDetect            string
	SwapLanguages         string
	OriginalTextLabel     string
	CopyOriginalText      string
	SpeakOriginalText     string
	PlayingOriginalText   string
	OriginalSpeechFailed  string
	AddFavorite           string
	RemoveFavorite        string
	DeleteFavorite        string
	ConfirmDeleteFavorite string
	FavoritesEmptyTitle   string
	FavoritesCountFmt     string
	FavoritesCountOneFmt  string
	ResultsLabel          string
	PinWindow             string
	UnpinWindow           string
	EmptyInputPrompt      string
	EmptySelectionHintF   string
	OCRImageLabel         string
	OCRTextLabel          string
	OCRRecognizing        string
	CopyOCRText           string
	SpeakOCRText          string
	PlayingOCRText        string
	OCRSpeechFailed       string

	OCRTranslate                  string
	OCRTranslating                string
	OCRTranslationLabel           string
	OCRShowOriginal               string
	OCRShowTranslation            string
	OCRTranslationFailed          string
	OCRTranslationServiceRequired string

	OCRDownscaledNotice string
	DemoSource          string
	DemoZhipuResult     string

	// Desktop chrome (menus, tray, overlay, notifications)
	MenuSettings        string
	MenuCheckUpdates    string
	MenuInput           string
	MenuSelection       string
	MenuScreenshot      string
	MenuOCR             string
	OverlayTitle        string
	OverlayHint         string
	OCRNotificationBody string

	// Parameterized labels
	SetShortcutFmt        string
	CopyTranslationFmt    string
	SpeakTranslationFmt   string
	PlayingTranslationFmt string
	SpeechPlaybackFailed  string
	ShowFieldFmt          string
	HideFieldFmt          string
	EnableServiceFmt      string
	CharCountFmt          string
	CharCountOneFmt       string
}

var zhMessages = Messages{
	Locale: LangZH,

	NavGeneral:   "通用",
	NavServices:  "服务",
	NavOCR:       "OCR",
	NavFavorites: "收藏夹",
	NavAbout:     "关于",

	ShortcutsGroup:    "快捷键",
	HotkeySelection:   "划词翻译",
	HotkeySelectionD:  "翻译当前选中的文字",
	HotkeyScreenshot:  "截图翻译",
	HotkeyScreenshotD: "框选屏幕区域并翻译",
	HotkeyInput:       "输入翻译",
	HotkeyInputD:      "打开输入翻译窗口",
	TranslationGroup:          "翻译",
	DefaultTargetLang:         "默认目标语言",
	KeepParagraphs:            "保留原文分段",
	KeepParagraphsD:           "翻译时保留换行和段落",
	TranslationWindowPosition: "翻译窗口位置",
	WindowPositionCenter:      "屏幕居中",
	WindowPositionLeft:        "屏幕左侧",
	WindowPositionRight:       "屏幕右侧",
	WindowPositionCursor:      "跟随鼠标",
	AppearanceGroup:           "外观",
	ThemeLabel:        "主题",
	ThemeLight:        "浅色",
	ThemeDark:         "深色",
	ThemeSystem:       "跟随系统",
	LanguageLabel:     "语言",
	LanguageSystem:      "跟随系统",
	LanguageZH:          "简体中文",
	LanguageEN:          "English",
	SystemGroup:         "系统",
	LaunchAtLogin:       "开机自启动",
	LaunchAtLoginFailed: "无法更新开机自启动设置",

	ScreenshotOCRGroup: "截图识别",
	ShortcutLabel:      "快捷键",
	HotkeyOCRD:         "按下后框选屏幕区域识别文字",
	OutputGroup:        "输出",
	KeepOCRParagraphs:  "保留段落结构",
	KeepOCRParagraphsD: "按屏幕中的行与段落整理结果",
	OCRAutoCopy:        "自动复制结果",
	OCRAutoCopyD:       "识别完成后写入剪贴板",

	OCRAutoTranslate:           "自动翻译",
	OCRAutoTranslateD:          "识别完成后自动翻译文字",
	OCRPinOnSelectionTranslate: "划词翻译时自动固定",
	OCRTranslationProvider:     "翻译供应商",

	AboutTagline:       "一个简洁、安静、且优雅的翻译工具",
	UpdatesGroup:       "更新",
	AutoCheckUpdates:   "自动检查更新",
	AutoCheckBase:      "每天检查一次是否有新版本",
	AutoDownloads:      "自动下载并安装",
	AutoDownloadsD:     "在后台下载新版本，下次打开时生效",
	CurrentVersion:     "当前版本",
	UnknownVersion:     "未知",
	CheckForUpdates:    "检查更新",
	RestartToUpdate:    "重启并更新",
	UpdateAvailableFmt: "发现新版本 %s",
	UpdateReadyFmt:     "新版本 %s 已就绪，重启即可生效",
	UpdateReadyGeneric: "新版本已就绪，重启即可生效",
	LastCheckedPrefix:  "；上次检查：",
	JustNow:            "刚刚",
	MinutesAgoFmt:      "%d 分钟前",
	HoursAgoFmt:        "%d 小时前",
	DaysAgoFmt:         "%d 天前",
	LinksGroup:         "相关链接",
	GitHubSubtitle:     "查看项目源码与版本发布",

	ServiceGroupTranslate:   "翻译",
	ServiceGroupOCR:         "OCR",
	UnsavedBadge:            "未保存",
	AddService:              "添加服务",
	DeleteService:           "删除服务",
	SelectServicePrompt:     "选择一个服务",
	Cancel:                  "取消",
	Back:                    "返回",
	Save:                    "保存",
	Delete:                  "删除",
	Discard:                 "放弃",
	Retry:                   "重试",
	OpenSettings:            "设置",
	ConfirmDeleteServiceFmt: "删除「%s」？",
	ConfirmDiscardService:   "当前修改尚未保存",
	Validate:                "验证",
	Validating:              "验证中…",
	ValidationPassed:        "验证通过",
	ValidationTimedOut:      "验证超时",
	ServiceFormLabel:        "服务配置表单",
	ServiceActionsLabel:     "服务操作",
	NoServiceConfigNeeded:   "无需配置密钥，可直接验证或使用",
	DictPhrases:             "相关短语",
	DictPhoneticUK:          "英",
	DictPhoneticUS:          "美",
	LoadingSecrets:          "正在读取服务密钥…",
	SecretsReadFailed:       "无法读取服务密钥，请重新输入",
	SecretsIncomplete:       "无法读取完整服务密钥，请重新输入",
	UnknownService:          "未知服务",
	ServiceSaveUnavail:      "服务保存不可用",
	ServiceDeleteUnavail:    "服务删除不可用",
	ServiceValidateUnavail:  "服务验证不可用",
	FetchModels:             "获取模型",
	FetchingModels:          "获取中…",
	ModelsFetchedFmt:        "获取到 %d 个可用模型",
	FetchFailed:             "获取失败",
	FetchModelsUnavail:      "模型列表不可用",
	ModelNotFound:           "该模型不存在",
	APIKeyRequired:          "API Key 不能为空",
	PrefsSaveUnavail:        "设置保存不可用",
	ModeGeneral:             "通用",
	ModeTextBlock:           "文本块",

	ShortcutUnset:      "未设置",
	ShortcutRecording:  "按下快捷键…",
	ShortcutConflict:   "快捷键已被占用",
	ShortcutSaveFailed: "无法保存快捷键",

	SourceLabel:           "源语言",
	TargetLabel:           "目标语言",
	AutoDetect:            "自动检测",
	SwapLanguages:         "交换语言",
	OriginalTextLabel:     "原文",
	CopyOriginalText:      "复制原文",
	SpeakOriginalText:     "朗读原文",
	PlayingOriginalText:   "正在朗读原文",
	OriginalSpeechFailed:  "无法播放原文",
	AddFavorite:           "收藏",
	RemoveFavorite:        "取消收藏",
	DeleteFavorite:        "删除收藏",
	ConfirmDeleteFavorite: "删除这条收藏？",
	FavoritesEmptyTitle:   "暂无收藏",
	FavoritesCountFmt:     "%d 项",
	FavoritesCountOneFmt:  "%d 项",
	ResultsLabel:          "翻译结果",
	PinWindow:             "固定窗口",
	UnpinWindow:           "取消固定窗口",
	EmptyInputPrompt:      "输入文字后按 Enter",
	EmptySelectionHintF:   "也可以使用 %s 翻译当前选区",
	OCRImageLabel:         "OCR 截图",
	OCRTextLabel:          "OCR 识别文本",
	OCRRecognizing:        "识别中…",
	CopyOCRText:           "复制 OCR 文本",
	SpeakOCRText:          "朗读 OCR 文本",
	PlayingOCRText:        "正在朗读 OCR 文本",
	OCRSpeechFailed:       "无法播放 OCR 文本",

	OCRTranslate:                  "翻译",
	OCRTranslating:                "正在翻译…",
	OCRTranslationLabel:           "OCR 译文",
	OCRShowOriginal:               "看原文",
	OCRShowTranslation:            "看译文",
	OCRTranslationFailed:          "翻译失败，请重试",
	OCRTranslationServiceRequired: "请先选择翻译服务",

	OCRDownscaledNotice: "选区较大，已自动压缩",
	DemoSource:          "设计不是装饰，而是让复杂的事情显得自然。",
	DemoZhipuResult:     "设计并不是装饰，而是让复杂的事情显得自然。",

	MenuSettings:        "设置…",
	MenuCheckUpdates:    "检查更新…",
	MenuInput:           "输入翻译",
	MenuSelection:       "划词翻译",
	MenuScreenshot:      "截图翻译",
	MenuOCR:             "截图 OCR",
	OverlayTitle:        "Glint 截图",
	OverlayHint:         "拖拽框选区域 · Esc 取消",
	OCRNotificationBody: "截图 OCR 已完成，点按复制识别结果",

	SetShortcutFmt:        "设置%s快捷键",
	CopyTranslationFmt:    "复制 %s 译文",
	SpeakTranslationFmt:   "朗读 %s 译文",
	PlayingTranslationFmt: "正在朗读 %s 译文",
	SpeechPlaybackFailed:  "无法播放译文",
	ShowFieldFmt:          "显示 %s",
	HideFieldFmt:          "隐藏 %s",
	EnableServiceFmt:      "启用 %s",
	CharCountFmt:          "%d 字",
	CharCountOneFmt:       "%d 字",
}

var enMessages = Messages{
	Locale: LangEN,

	NavGeneral:   "General",
	NavServices:  "Services",
	NavOCR:       "OCR",
	NavFavorites: "Favorites",
	NavAbout:     "About",

	ShortcutsGroup:    "Shortcuts",
	HotkeySelection:   "Selection Translate",
	HotkeySelectionD:  "Translate the currently selected text",
	HotkeyScreenshot:  "Screenshot Translate",
	HotkeyScreenshotD: "Capture a screen region and translate",
	HotkeyInput:       "Input Translate",
	HotkeyInputD:      "Open the translation input window",
	TranslationGroup:          "Translation",
	DefaultTargetLang:         "Default Target Language",
	KeepParagraphs:            "Keep Line Breaks",
	KeepParagraphsD:           "Preserve paragraphs and line breaks",
	TranslationWindowPosition: "Translation Window Position",
	WindowPositionCenter:      "Center",
	WindowPositionLeft:        "Left",
	WindowPositionRight:       "Right",
	WindowPositionCursor:      "Follow Cursor",
	AppearanceGroup:           "Appearance",
	ThemeLabel:        "Theme",
	ThemeLight:        "Light",
	ThemeDark:         "Dark",
	ThemeSystem:       "System",
	LanguageLabel:     "Language",
	LanguageSystem:      "Follow System",
	LanguageZH:          "简体中文",
	LanguageEN:          "English",
	SystemGroup:         "System",
	LaunchAtLogin:       "Launch at Login",
	LaunchAtLoginFailed: "Could not update launch at login setting",

	ScreenshotOCRGroup: "Screenshot OCR",
	ShortcutLabel:      "Shortcut",
	HotkeyOCRD:         "Capture a screen region to recognize text",
	OutputGroup:        "Output",
	KeepOCRParagraphs:  "Keep Paragraphs",
	KeepOCRParagraphsD: "Format output by detected lines and paragraphs",
	OCRAutoCopy:        "Auto-Copy Result",
	OCRAutoCopyD:       "Copy recognized text to clipboard automatically",

	OCRAutoTranslate:           "Auto-Translate",
	OCRAutoTranslateD:          "Translate text after recognition",
	OCRPinOnSelectionTranslate: "Pin on Selection Translate",
	OCRTranslationProvider:     "Translation Provider",

	AboutTagline:       "A minimal, quiet, and refined translation tool",
	UpdatesGroup:       "Updates",
	AutoCheckUpdates:   "Check for updates automatically",
	AutoCheckBase:      "Check for new versions once a day",
	AutoDownloads:      "Download and install automatically",
	AutoDownloadsD:     "Download updates in the background for next launch",
	CurrentVersion:     "Version",
	UnknownVersion:     "Unknown",
	CheckForUpdates:    "Check for Updates",
	RestartToUpdate:    "Restart to Update",
	UpdateAvailableFmt: "Version %s available",
	UpdateReadyFmt:     "Version %s ready to install on restart",
	UpdateReadyGeneric: "Update ready to install on restart",
	LastCheckedPrefix:  "; last checked: ",
	JustNow:            "just now",
	MinutesAgoFmt:      "%d min ago",
	HoursAgoFmt:        "%d hr ago",
	DaysAgoFmt:         "%d days ago",
	LinksGroup:         "Links",
	GitHubSubtitle:     "View source code and releases",

	ServiceGroupTranslate:   "Translation",
	ServiceGroupOCR:         "OCR",
	UnsavedBadge:            "Unsaved",
	AddService:              "Add Service",
	DeleteService:           "Delete Service",
	SelectServicePrompt:     "Select a service",
	Cancel:                  "Cancel",
	Back:                    "Back",
	Save:                    "Save",
	Delete:                  "Delete",
	Discard:                 "Discard",
	Retry:                   "Retry",
	OpenSettings:            "Settings",
	ConfirmDeleteServiceFmt: "Delete \"%s\"?",
	ConfirmDiscardService:   "Unsaved changes",
	Validate:                "Verify",
	Validating:              "Verifying…",
	ValidationPassed:        "Verified",
	ValidationTimedOut:      "Verification timed out",
	ServiceFormLabel:        "Service configuration form",
	ServiceActionsLabel:     "Service actions",
	NoServiceConfigNeeded:   "No credentials required. Ready to use.",
	DictPhrases:             "Phrases",
	DictPhoneticUK:          "UK",
	DictPhoneticUS:          "US",
	LoadingSecrets:          "Loading credentials…",
	SecretsReadFailed:       "Could not read credentials. Please enter them again.",
	SecretsIncomplete:       "Stored credentials are incomplete. Please enter them again.",
	UnknownService:          "Unknown service",
	ServiceSaveUnavail:      "Saving services is unavailable",
	ServiceDeleteUnavail:    "Deleting services is unavailable",
	ServiceValidateUnavail:  "Service verification is unavailable",
	FetchModels:             "Fetch Models",
	FetchingModels:          "Fetching…",
	ModelsFetchedFmt:        "Found %d available models",
	FetchFailed:             "Fetch failed",
	FetchModelsUnavail:      "Model list is unavailable",
	ModelNotFound:           "This model does not exist",
	APIKeyRequired:          "API Key is required",
	PrefsSaveUnavail:        "Saving preferences is unavailable",
	ModeGeneral:             "General",
	ModeTextBlock:           "Text Block",

	ShortcutUnset:      "Not Set",
	ShortcutRecording:  "Press shortcut…",
	ShortcutConflict:   "Shortcut is already in use",
	ShortcutSaveFailed: "Could not save shortcut",

	SourceLabel:           "Source Language",
	TargetLabel:           "Target Language",
	AutoDetect:            "Auto Detect",
	SwapLanguages:         "Swap Languages",
	OriginalTextLabel:     "Source Text",
	CopyOriginalText:      "Copy source text",
	SpeakOriginalText:     "Read source text aloud",
	PlayingOriginalText:   "Reading source text aloud",
	OriginalSpeechFailed:  "Could not play source text",
	AddFavorite:           "Add to favorites",
	RemoveFavorite:        "Remove from favorites",
	DeleteFavorite:        "Delete favorite",
	ConfirmDeleteFavorite: "Delete this favorite?",
	FavoritesEmptyTitle:   "No favorites yet",
	FavoritesCountFmt:     "%d items",
	FavoritesCountOneFmt:  "%d item",
	ResultsLabel:          "Translation Results",
	PinWindow:             "Pin Window",
	UnpinWindow:           "Unpin Window",
	EmptyInputPrompt:      "Type text and press Enter",
	EmptySelectionHintF:   "Or press %s to translate your selection",
	OCRImageLabel:         "OCR Screenshot",
	OCRTextLabel:          "Recognized OCR Text",
	OCRRecognizing:        "Recognizing…",
	CopyOCRText:           "Copy OCR Text",
	SpeakOCRText:          "Read OCR text aloud",
	PlayingOCRText:        "Reading OCR text aloud",
	OCRSpeechFailed:       "Could not play OCR text",

	OCRTranslate:                  "Translate",
	OCRTranslating:                "Translating…",
	OCRTranslationLabel:           "OCR Translation",
	OCRShowOriginal:               "Original",
	OCRShowTranslation:            "Translation",
	OCRTranslationFailed:          "Translation failed. Try again.",
	OCRTranslationServiceRequired: "Select a translation service",

	OCRDownscaledNotice: "Large region scaled down",
	DemoSource:          "Design is not decoration; it makes complex things feel natural.",
	DemoZhipuResult:     "设计并不是装饰，而是让复杂的事情显得自然。",

	MenuSettings:        "Settings…",
	MenuCheckUpdates:    "Check for Updates…",
	MenuInput:           "Input Translate",
	MenuSelection:       "Selection Translate",
	MenuScreenshot:      "Screenshot Translate",
	MenuOCR:             "Screenshot OCR",
	OverlayTitle:        "Glint Capture",
	OverlayHint:         "Drag to select · Esc to cancel",
	OCRNotificationBody: "Screenshot OCR complete. Click to copy the result.",

	SetShortcutFmt:        "Set %s shortcut",
	CopyTranslationFmt:    "Copy %s translation",
	SpeakTranslationFmt:   "Read %s translation aloud",
	PlayingTranslationFmt: "Reading %s translation aloud",
	SpeechPlaybackFailed:  "Could not play translation",
	ShowFieldFmt:          "Show %s",
	HideFieldFmt:          "Hide %s",
	EnableServiceFmt:      "Enable %s",
	CharCountFmt:          "%d chars",
	CharCountOneFmt:       "%d char",
}

// For returns the localized message table for locale (LangEN or LangZH).
func For(locale string) Messages {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "en") {
		return enMessages
	}
	return zhMessages
}

// Current returns the localized message table for the active process locale.
func Current() Messages {
	return For(Active())
}

func (m Messages) IsEnglish() bool {
	return m.Locale == LangEN
}

func (m Messages) SetShortcutLabel(name string) string {
	return fmt.Sprintf(m.SetShortcutFmt, name)
}

func (m Messages) CopyTranslationLabel(provider string) string {
	return fmt.Sprintf(m.CopyTranslationFmt, provider)
}

func (m Messages) SpeakTranslationLabel(provider string) string {
	return fmt.Sprintf(m.SpeakTranslationFmt, provider)
}

func (m Messages) PlayingTranslationLabel(provider string) string {
	return fmt.Sprintf(m.PlayingTranslationFmt, provider)
}

func (m Messages) ShowFieldLabel(field string) string {
	return fmt.Sprintf(m.ShowFieldFmt, field)
}

func (m Messages) HideFieldLabel(field string) string {
	return fmt.Sprintf(m.HideFieldFmt, field)
}

func (m Messages) EnableServiceLabel(name string) string {
	return fmt.Sprintf(m.EnableServiceFmt, name)
}

func (m Messages) SelectionHint(shortcut string) string {
	return fmt.Sprintf(m.EmptySelectionHintF, shortcut)
}

func (m Messages) CharacterCount(count int) string {
	if count == 1 {
		return fmt.Sprintf(m.CharCountOneFmt, count)
	}
	return fmt.Sprintf(m.CharCountFmt, count)
}

func (m Messages) FavoritesCount(count int) string {
	if count == 1 {
		return fmt.Sprintf(m.FavoritesCountOneFmt, count)
	}
	return fmt.Sprintf(m.FavoritesCountFmt, count)
}

func (m Messages) FavoriteTimestamp(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	if m.IsEnglish() {
		return at.Format("Jan 2, 2006 15:04:05")
	}
	return at.Format("2006年1月2日 15:04:05")
}

func (m Messages) UpdateCheckSubtitle(now, lastCheck time.Time) string {
	if lastCheck.IsZero() {
		return m.AutoCheckBase
	}
	elapsed := now.Sub(lastCheck)
	var ago string
	switch {
	case elapsed < time.Minute:
		ago = m.JustNow
	case elapsed < time.Hour:
		ago = fmt.Sprintf(m.MinutesAgoFmt, int(elapsed/time.Minute))
	case elapsed < 24*time.Hour:
		ago = fmt.Sprintf(m.HoursAgoFmt, int(elapsed/time.Hour))
	default:
		ago = fmt.Sprintf(m.DaysAgoFmt, int(elapsed/(24*time.Hour)))
	}
	return m.AutoCheckBase + m.LastCheckedPrefix + ago
}

func (m Messages) UpdateVersionDetail(available string, installed bool) string {
	available = strings.TrimSpace(available)
	if installed {
		if available != "" {
			return fmt.Sprintf(m.UpdateReadyFmt, available)
		}
		return m.UpdateReadyGeneric
	}
	if available != "" {
		return fmt.Sprintf(m.UpdateAvailableFmt, available)
	}
	return ""
}

func (m Messages) LanguageOptionLabel(setting string) string {
	switch NormalizeSetting(setting) {
	case LangZH:
		return m.LanguageZH
	case LangEN:
		return m.LanguageEN
	default:
		return m.LanguageSystem
	}
}

func (m Messages) ThemeOptionLabel(theme string) string {
	switch theme {
	case "light":
		return m.ThemeLight
	case "system":
		return m.ThemeSystem
	default:
		return m.ThemeDark
	}
}

func (m Messages) ConfirmDeleteService(name string) string {
	return fmt.Sprintf(m.ConfirmDeleteServiceFmt, name)
}

func (m Messages) FailureMessage(code, fallback string) string {
	if !m.IsEnglish() {
		if fallback != "" {
			return fallback
		}
		return "操作失败"
	}
	switch code {
	case "no_translation_service":
		return "Enable a translation service first"
	case "ocr_unavailable":
		return "Enable an OCR service first"
	case "ocr_no_text":
		return "No text found in screenshot"
	case "empty_input":
		return "Enter text to translate"
	case "selection_unavailable":
		return "Could not read current selection"
	case "selection_cancelled":
		return "Selection cancelled"
	case "capture_failed":
		return "Could not capture screenshot"
	case "permission_denied":
		return "Grant permission in system settings"
	case "language_unknown":
		return "Could not detect source language"
	case "translator_unavailable":
		return "Translation service unavailable"
	case "provider_unavailable":
		return "Translation service configuration incomplete"
	case "empty_response":
		return "Translation service returned empty text"
	case "credential_unavailable":
		return "Re-enter service credentials"
	case "timeout":
		return "Operation timed out"
	case "canceled":
		return "Operation cancelled"
	case "invalid_action":
		return "Unsupported action"
	case "operation_failed":
		return "Operation failed"
	case "unsupported_language":
		return "Language not supported by this provider"
	default:
		if fallback != "" {
			return fallback
		}
		return "Operation failed"
	}
}

func (m Messages) ProviderName(providerID, fallback string) string {
	if !m.IsEnglish() {
		return fallback
	}
	switch providerID {
	case "siliconflow":
		return "SiliconFlow"
	case "zhipu":
		return "Zhipu Translate"
	case "volcengine-ocr":
		return "Volcengine OCR"
	case "youdao":
		return "Youdao Translate"
	default:
		return fallback
	}
}

func (m Messages) ProviderFieldLabel(fieldKey, fallback string) string {
	if !m.IsEnglish() {
		return fallback
	}
	switch fieldKey {
	case "model":
		return "Model"
	case "protocol":
		return "Protocol"
	case "mode":
		return "Recognition Mode"
	default:
		return fallback
	}
}

func (m Messages) WindowPositionOptionLabel(position string) string {
	switch position {
	case "center":
		return m.WindowPositionCenter
	case "left":
		return m.WindowPositionLeft
	case "right":
		return m.WindowPositionRight
	default:
		return m.WindowPositionCursor
	}
}
