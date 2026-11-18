package domain

import "encoding/json"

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
	QueryID  string `json:"query_id"`
	Revision uint64 `json:"revision"`
}

func NewTaskRef(queryID string) TaskRef {
	return TaskRef{QueryID: queryID, Revision: 1}
}

type ServiceInstance struct {
	ID         string                     `json:"id"`
	ProviderID string                     `json:"provider_id"`
	Name       string                     `json:"name"`
	Enabled    bool                       `json:"enabled"`
	Options    map[string]json.RawMessage `json:"options"`
	SecretRef  string                     `json:"secret_ref,omitempty"`
}

type ProviderField struct {
	Key      string          `json:"key"`
	Label    string          `json:"label"`
	Kind     string          `json:"kind"`
	Required bool            `json:"required"`
	Secret   bool            `json:"secret"`
	Default  json.RawMessage `json:"default,omitempty"`
	Choices  []string        `json:"choices,omitempty"`
}

type ProviderDefinition struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Category  string          `json:"category"`
	Transport string          `json:"transport"`
	Fields    []ProviderField `json:"fields"`
	ModelMode string          `json:"model_mode"`
}

type Display struct {
	ID     string  `json:"id"`
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type Region struct {
	DisplayID string  `json:"display_id"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Width     float64 `json:"width"`
	Height    float64 `json:"height"`
}

type Image struct {
	PNG    []byte `json:"-"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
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
	Image    Image  `json:"image"`
	Language string `json:"language"`
}

type OCRResult struct {
	Text   string     `json:"text"`
	Blocks []OCRBlock `json:"blocks,omitempty"`
}

type TranslateRequest struct {
	Text   string `json:"text"`
	Source string `json:"source"`
	Target string `json:"target"`
}

type Translation struct {
	Text   string `json:"text"`
	Source string `json:"source,omitempty"`
	Target string `json:"target"`
	Format string `json:"format"`
}

type ServiceResult struct {
	ServiceID   string       `json:"service_id"`
	ServiceName string       `json:"service_name"`
	Preferred   bool         `json:"preferred"`
	Attempt     uint64       `json:"attempt"`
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
	OCR        *OCRResult      `json:"ocr,omitempty"`
	Results    []ServiceResult `json:"results,omitempty"`
	Error      *Failure        `json:"error,omitempty"`
}

type Event struct {
	Ref       TaskRef        `json:"ref"`
	Kind      string         `json:"kind"`
	Phase     string         `json:"phase,omitempty"`
	ServiceID string         `json:"service_id,omitempty"`
	Attempt   uint64         `json:"attempt,omitempty"`
	Delta     string         `json:"delta,omitempty"`
	Result    *ServiceResult `json:"result,omitempty"`
	Task      *TaskSnapshot  `json:"task,omitempty"`
}
