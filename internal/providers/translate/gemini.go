package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"glint/internal/domain"
	"glint/internal/providers"
	"glint/internal/providers/httpclient"
)

const geminiDefaultEndpoint = "https://generativelanguage.googleapis.com"

type GeminiAdapter struct {
	client *http.Client
}

func NewGeminiAdapter(client *http.Client) *GeminiAdapter {
	return &GeminiAdapter{client: httpclient.NoRedirect(client)}
}

func (a *GeminiAdapter) Translate(
	ctx context.Context,
	req domain.TranslateRequest,
	service domain.ServiceInstance,
	credentials map[string]string,
	_ EmitFunc,
) (domain.Translation, error) {
	endpoint, _, err := httpclient.Option[string](service, "endpoint")
	if err != nil {
		return domain.Translation{}, err
	}
	if strings.TrimSpace(endpoint) == "" {
		endpoint = geminiDefaultEndpoint
	}
	model, _, err := httpclient.Option[string](service, "model")
	if err != nil {
		return domain.Translation{}, err
	}
	endpoint, err = geminiGenerateContentEndpoint(endpoint, model)
	if err != nil {
		return domain.Translation{}, err
	}
	prompt, _, err := httpclient.Option[string](service, "prompt")
	if err != nil {
		return domain.Translation{}, err
	}
	if strings.TrimSpace(prompt) == "" {
		prompt = defaultTranslationPrompt(req.Source, req.Target)
	}
	payload := geminiRequest{
		SystemInstruction: geminiContent{
			Parts: []geminiPart{{Text: prompt}},
		},
		Contents: []geminiContent{{
			Role:  "user",
			Parts: []geminiPart{{Text: req.Text}},
		}},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return domain.Translation{}, fmt.Errorf("encode Gemini request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return domain.Translation{}, fmt.Errorf("create Gemini request: %w", err)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Goog-Api-Key", credentials["api_key"])

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return domain.Translation{}, mapTransportError(err)
	}
	defer resp.Body.Close()
	if err := httpclient.StatusError(resp); err != nil {
		return domain.Translation{}, err
	}

	var decoded geminiResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return domain.Translation{}, mapTransportError(err)
		}
		return domain.Translation{}, providers.NewError("invalid_response", "Gemini 返回了无法解析的结果", true)
	}
	text, err := decoded.translation()
	if err != nil {
		return domain.Translation{}, err
	}
	return domain.Translation{
		Text:   text,
		Source: req.Source,
		Target: req.Target,
		Format: "plain",
	}, nil
}

func geminiGenerateContentEndpoint(raw, model string) (string, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return "", errors.New("Gemini model is empty")
	}
	modelID := strings.TrimPrefix(model, "models/")
	if modelID == "" || strings.Contains(modelID, "/") {
		return "", fmt.Errorf("invalid Gemini model %q", model)
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid Gemini endpoint %q", raw)
	}
	path := strings.TrimRight(parsed.Path, "/")
	if modelIndex := strings.Index(path, "/models/"); modelIndex >= 0 {
		path = path[:modelIndex]
	}
	path = strings.TrimSuffix(path, "/v1beta")
	parsed.Path = path + "/v1beta/models/" + url.PathEscape(modelID) + ":generateContent"
	parsed.RawPath = ""
	return parsed.String(), nil
}

type geminiRequest struct {
	SystemInstruction geminiContent   `json:"systemInstruction"`
	Contents          []geminiContent `json:"contents"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text    string `json:"text,omitempty"`
	Thought bool   `json:"thought,omitempty"`
}

type geminiResponse struct {
	Candidates     []geminiCandidate     `json:"candidates"`
	PromptFeedback *geminiPromptFeedback `json:"promptFeedback"`
	Error          *geminiAPIError       `json:"error"`
}

type geminiCandidate struct {
	Content      geminiContent `json:"content"`
	FinishReason string        `json:"finishReason"`
	Index        int           `json:"index"`
}

type geminiPromptFeedback struct {
	BlockReason string `json:"blockReason"`
}

type geminiAPIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

func (response geminiResponse) translation() (string, error) {
	if response.Error != nil {
		return "", providers.NewError("provider_error", "Gemini 返回了错误", false)
	}
	if response.PromptFeedback != nil &&
		response.PromptFeedback.BlockReason != "" &&
		response.PromptFeedback.BlockReason != "BLOCK_REASON_UNSPECIFIED" {
		return "", providers.NewError("content_filtered", "原文被 Gemini 内容策略拦截", false)
	}
	for _, candidate := range response.Candidates {
		if candidate.Index != 0 {
			continue
		}
		switch candidate.FinishReason {
		case "STOP":
		case "MAX_TOKENS":
			return "", providers.NewError("length_limited", "译文超过模型输出上限", false)
		case "SAFETY", "RECITATION", "LANGUAGE", "BLOCKLIST", "PROHIBITED_CONTENT",
			"SPII", "IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT", "IMAGE_RECITATION",
			"PUP_LIMITED_DISABLED":
			return "", providers.NewError("content_filtered", "译文被 Gemini 内容策略拦截", false)
		default:
			return "", providers.NewError("provider_incomplete", "Gemini 未正常完成翻译", true)
		}

		var text strings.Builder
		for _, part := range candidate.Content.Parts {
			if !part.Thought {
				text.WriteString(part.Text)
			}
		}
		if strings.TrimSpace(text.String()) == "" {
			return "", providers.NewError("empty_response", "Gemini 没有返回译文", true)
		}
		return text.String(), nil
	}
	return "", providers.NewError("invalid_response", "Gemini 没有返回有效结果", true)
}

var _ Adapter = (*GeminiAdapter)(nil)
