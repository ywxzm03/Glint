package domain

import (
	"maps"
	"time"
)

type ProviderID string

const (
	ProviderDeepL         ProviderID = "deepl"
	ProviderOpenAI        ProviderID = "openai"
	ProviderSiliconFlow   ProviderID = "siliconflow"
	ProviderYoudao        ProviderID = "youdao"
	ProviderZhipu         ProviderID = "zhipu"
	ProviderVolcengineOCR ProviderID = "volcengine-ocr"
)

type ProviderCategory string

const (
	ProviderTranslation ProviderCategory = "translate"
	ProviderOCR         ProviderCategory = "ocr"
)

type ProviderFieldKind string

const (
	ProviderFieldText     ProviderFieldKind = "text"
	ProviderFieldPassword ProviderFieldKind = "password"
	ProviderFieldSelect   ProviderFieldKind = "select"
)

type ProviderFieldKey string

const (
	FieldAPIKey    ProviderFieldKey = "api_key"
	FieldBaseURL   ProviderFieldKey = "base_url"
	FieldProtocol  ProviderFieldKey = "protocol"
	FieldModel     ProviderFieldKey = "model"
	FieldAccessKey ProviderFieldKey = "access_key"
	FieldSecretKey ProviderFieldKey = "secret_key"
	FieldMode      ProviderFieldKey = "mode"
)

const (
	ProtocolCompletions = "completions"
	ProtocolResponses   = "responses"
)

type ServiceOptions map[ProviderFieldKey]string
type CredentialValues map[ProviderFieldKey]string

type Action string

const (
	InputTranslate      Action = "input_translate"
	SelectionTranslate  Action = "selection_translate"
	ScreenshotTranslate Action = "screenshot_translate"
	ScreenshotOCR       Action = "screenshot_ocr"
)

type Failure struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

type LanguageChoice struct {
	Source string `json:"source"`
	Target string `json:"target,omitempty"`
}

type Intent struct {
	Action    Action         `json:"action"`
	Text      string         `json:"text,omitempty"`
	Languages LanguageChoice `json:"languages"`
}

type TaskRef struct {
	QueryID string `json:"query_id"`
}

func NewTaskRef(queryID string) TaskRef {
	return TaskRef{QueryID: queryID}
}

type ServiceInstance struct {
	ID         string         `json:"id"`
	ProviderID ProviderID     `json:"provider_id"`
	Name       string         `json:"name"`
	Enabled    bool           `json:"enabled"`
	Options    ServiceOptions `json:"options"`
	SecretRef  string         `json:"secret_ref,omitempty"`
}

func (s ServiceInstance) Equal(other ServiceInstance) bool {
	return s.ID == other.ID &&
		s.ProviderID == other.ProviderID &&
		s.Name == other.Name &&
		s.Enabled == other.Enabled &&
		s.SecretRef == other.SecretRef &&
		maps.Equal(s.Options, other.Options)
}

type ProviderField struct {
	Key      ProviderFieldKey  `json:"key"`
	Label    string            `json:"label"`
	Kind     ProviderFieldKind `json:"kind"`
	Required bool              `json:"required"`
	Secret   bool              `json:"secret"`
	Default  string            `json:"default,omitempty"`
	Choices  []string          `json:"choices,omitempty"`
}

type ProviderDefinition struct {
	ID       ProviderID       `json:"id"`
	Name     string           `json:"name"`
	Category ProviderCategory `json:"category"`
	Fields   []ProviderField  `json:"fields"`
}

type Region struct {
	DisplayID string  `json:"display_id"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Width     float64 `json:"width"`
	Height    float64 `json:"height"`
}

type CaptureBudget struct {
	MaxEdge        int     `json:"max_edge"`
	WarnScaleBelow float64 `json:"warn_scale_below"`
}

type Image struct {
	PNG          []byte  `json:"-"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	CaptureScale float64 `json:"capture_scale,omitempty"`
}

type UnitRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type OCRBlock struct {
	Text       string    `json:"text"`
	Bounds     *UnitRect `json:"bounds,omitempty"`
	Confidence *float64  `json:"confidence,omitempty"`
}

type OCRRequest struct {
	Image Image `json:"image"`
}

type OCRResult struct {
	Image      Image      `json:"-"`
	Text       string     `json:"text"`
	Blocks     []OCRBlock `json:"blocks,omitempty"`
	Downscaled bool       `json:"downscaled,omitempty"`
}

type OCRSummary struct {
	Text        string     `json:"text"`
	Blocks      []OCRBlock `json:"blocks,omitempty"`
	ImageWidth  int        `json:"image_width,omitempty"`
	ImageHeight int        `json:"image_height,omitempty"`
	Downscaled  bool       `json:"downscaled,omitempty"`
}

type OCRPreview struct {
	Image      Image
	Text       string
	Blocks     []OCRBlock
	Downscaled bool
}

type TranslateRequest struct {
	Text   string `json:"text"`
	Source string `json:"source"`
	Target string `json:"target"`
}

type DictionaryPhonetic struct {
	Label    string `json:"label,omitempty"`
	Value    string `json:"value"`
	Language string `json:"language,omitempty"`
}

type DictionaryPart struct {
	Part  string   `json:"part,omitempty"`
	Means []string `json:"means"`
}

type DictionaryExchange struct {
	Name  string   `json:"name"`
	Words []string `json:"words"`
}

type DictionaryPhrase struct {
	Word  string   `json:"word"`
	Means []string `json:"means,omitempty"`
}

type DictionaryEntry struct {
	Word      string               `json:"word,omitempty"`
	Phonetics []DictionaryPhonetic `json:"phonetics,omitempty"`
	Parts     []DictionaryPart     `json:"parts,omitempty"`
	Exchanges []DictionaryExchange `json:"exchanges,omitempty"`
	Phrases   []DictionaryPhrase   `json:"phrases,omitempty"`
}

func (e *DictionaryEntry) Clone() *DictionaryEntry {
	if e == nil {
		return nil
	}
	clone := *e
	if len(e.Phonetics) > 0 {
		clone.Phonetics = append([]DictionaryPhonetic(nil), e.Phonetics...)
	}
	if len(e.Parts) > 0 {
		clone.Parts = make([]DictionaryPart, len(e.Parts))
		for i, part := range e.Parts {
			clone.Parts[i] = DictionaryPart{
				Part:  part.Part,
				Means: append([]string(nil), part.Means...),
			}
		}
	}
	if len(e.Exchanges) > 0 {
		clone.Exchanges = make([]DictionaryExchange, len(e.Exchanges))
		for i, exchange := range e.Exchanges {
			clone.Exchanges[i] = DictionaryExchange{
				Name:  exchange.Name,
				Words: append([]string(nil), exchange.Words...),
			}
		}
	}
	if len(e.Phrases) > 0 {
		clone.Phrases = make([]DictionaryPhrase, len(e.Phrases))
		for i, phrase := range e.Phrases {
			clone.Phrases[i] = DictionaryPhrase{
				Word:  phrase.Word,
				Means: append([]string(nil), phrase.Means...),
			}
		}
	}
	return &clone
}

type Translation struct {
	Text       string           `json:"text"`
	Source     string           `json:"source,omitempty"`
	Target     string           `json:"target"`
	Format     string           `json:"format"`
	Dictionary *DictionaryEntry `json:"dictionary,omitempty"`
}

func (t *Translation) Clone() *Translation {
	if t == nil {
		return nil
	}
	clone := *t
	clone.Dictionary = t.Dictionary.Clone()
	return &clone
}

type ServiceResult struct {
	ServiceID   string       `json:"service_id"`
	ServiceName string       `json:"service_name"`
	Preferred   bool         `json:"preferred"`
	State       string       `json:"state"`
	PartialText string       `json:"partial_text,omitempty"`
	Output      *Translation `json:"output,omitempty"`
	Error       *Failure     `json:"error,omitempty"`
}

type TaskSnapshot struct {
	Ref        TaskRef         `json:"ref"`
	Action     Action          `json:"action"`
	State      string          `json:"state"`
	Phase      string          `json:"phase"`
	SourceText string          `json:"source_text,omitempty"`
	Source     string          `json:"source,omitempty"`
	Target     string          `json:"target,omitempty"`
	OCR        *OCRSummary     `json:"ocr,omitempty"`
	Results    []ServiceResult `json:"results,omitempty"`
	Error      *Failure        `json:"error,omitempty"`
}

type Event struct {
	Ref        TaskRef        `json:"ref"`
	Kind       string         `json:"kind"`
	Phase      string         `json:"phase,omitempty"`
	ServiceID  string         `json:"service_id,omitempty"`
	Delta      string         `json:"delta,omitempty"`
	Result     *ServiceResult `json:"result,omitempty"`
	Task       *TaskSnapshot  `json:"task,omitempty"`
	OCRPreview *OCRPreview    `json:"-"`
}

type FavoriteTranslation struct {
	ServiceID   string           `json:"service_id"`
	ProviderID  ProviderID       `json:"provider_id,omitempty"`
	ServiceName string           `json:"service_name"`
	Text        string           `json:"text"`
	Target      string           `json:"target,omitempty"`
	Dictionary  *DictionaryEntry `json:"dictionary,omitempty"`
}

type Favorite struct {
	ID           string                `json:"id"`
	SourceText   string                `json:"source_text"`
	SourceLang   string                `json:"source_lang"`
	TargetLang   string                `json:"target_lang"`
	Translations []FavoriteTranslation `json:"translations,omitempty"`
	CreatedAt    time.Time             `json:"created_at"`
}
