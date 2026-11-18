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

const (
	claudeDefaultEndpoint = "https://api.anthropic.com"
	claudeAPIVersion      = "2023-06-01"
	claudeMaxTokens       = 4096
)

type ClaudeAdapter struct {
	client *http.Client
}

func NewClaudeAdapter(client *http.Client) *ClaudeAdapter {
	return &ClaudeAdapter{client: httpclient.NoRedirect(client)}
}

func (a *ClaudeAdapter) Translate(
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
		endpoint = claudeDefaultEndpoint
	}
	endpoint, err = claudeMessagesEndpoint(endpoint)
	if err != nil {
		return domain.Translation{}, err
	}
	model, _, err := httpclient.Option[string](service, "model")
	if err != nil {
		return domain.Translation{}, err
	}
	if strings.TrimSpace(model) == "" {
		return domain.Translation{}, errors.New("Claude model is empty")
	}
	prompt, _, err := httpclient.Option[string](service, "prompt")
	if err != nil {
		return domain.Translation{}, err
	}
	if strings.TrimSpace(prompt) == "" {
		prompt = defaultTranslationPrompt(req.Source, req.Target)
	}
	payload := claudeRequest{
		Model:     model,
		MaxTokens: claudeMaxTokens,
		System:    prompt,
		Messages: []claudeMessage{
			{Role: "user", Content: req.Text},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return domain.Translation{}, fmt.Errorf("encode Claude request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return domain.Translation{}, fmt.Errorf("create Claude request: %w", err)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Api-Key", credentials["api_key"])
	httpReq.Header.Set("Anthropic-Version", claudeAPIVersion)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return domain.Translation{}, mapTransportError(err)
	}
	defer resp.Body.Close()
	if err := httpclient.StatusError(resp); err != nil {
		return domain.Translation{}, err
	}

	var decoded claudeResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return domain.Translation{}, mapTransportError(err)
		}
		return domain.Translation{}, providers.NewError("invalid_response", "Claude 返回了无法解析的结果", true)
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

func claudeMessagesEndpoint(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid Claude endpoint %q", raw)
	}
	path := strings.TrimRight(parsed.Path, "/")
	switch {
	case strings.HasSuffix(path, "/v1/messages"):
	case strings.HasSuffix(path, "/v1"):
		path += "/messages"
	default:
		path += "/v1/messages"
	}
	parsed.Path = path
	parsed.RawPath = ""
	return parsed.String(), nil
}

type claudeRequest struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens"`
	System    string          `json:"system"`
	Messages  []claudeMessage `json:"messages"`
}

type claudeMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type claudeResponse struct {
	Type       string          `json:"type"`
	Content    []claudeContent `json:"content"`
	StopReason *string         `json:"stop_reason"`
	Error      *claudeAPIError `json:"error"`
}

type claudeContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type claudeAPIError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

func (response claudeResponse) translation() (string, error) {
	if response.Error != nil {
		return "", providers.NewError("provider_error", "Claude 返回了错误", false)
	}
	if response.StopReason == nil {
		return "", providers.NewError("provider_incomplete", "Claude 没有返回完成状态", true)
	}
	switch *response.StopReason {
	case "end_turn":
	case "max_tokens", "model_context_window_exceeded":
		return "", providers.NewError("length_limited", "译文超过模型输出上限", false)
	case "refusal":
		return "", providers.NewError("content_filtered", "译文被服务拒绝", false)
	default:
		return "", providers.NewError("provider_incomplete", "Claude 未正常完成翻译", true)
	}

	var text strings.Builder
	for _, block := range response.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	if strings.TrimSpace(text.String()) == "" {
		return "", providers.NewError("empty_response", "Claude 没有返回译文", true)
	}
	return text.String(), nil
}

var _ Adapter = (*ClaudeAdapter)(nil)
