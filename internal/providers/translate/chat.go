package translate

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"glint/internal/domain"
	"glint/internal/providers"
	"glint/internal/providers/httpclient"
)

type EmitFunc func(string)

const (
	defaultChatEndpoint  = "https://open.bigmodel.cn/api/paas/v4/chat/completions"
	defaultDeepLEndpoint = "https://api-free.deepl.com/v2/translate"
	defaultYoudaoBaseURL = "https://dict.youdao.com"
	maxJSONResponseBytes = 4 * 1024 * 1024
	maxSSELineBytes      = 2 * 1024 * 1024
	maxSSEEventBytes     = 2 * 1024 * 1024
	maxStreamOutputBytes = 2 * 1024 * 1024
)

// EndpointURL returns the API endpoint URL for a translation service instance.
func EndpointURL(service domain.ServiceInstance) string {
	switch service.ProviderID {
	case domain.ProviderDeepL:
		return defaultDeepLEndpoint
	case domain.ProviderYoudao:
		return defaultYoudaoBaseURL
	case domain.ProviderZhipu:
		return defaultChatEndpoint
	case domain.ProviderSiliconFlow:
		return siliconFlowBaseURL + "/chat/completions"
	case domain.ProviderOpenAI:
		protocol, err := openAIProtocol(service.Options[domain.FieldProtocol])
		if err != nil {
			return ""
		}
		endpoint, err := openAIEndpoint(service.Options[domain.FieldBaseURL], protocol)
		if err != nil {
			return ""
		}
		return endpoint
	default:
		return ""
	}
}

type Adapter interface {
	Translate(
		ctx context.Context,
		req domain.TranslateRequest,
		service domain.ServiceInstance,
		credentials domain.CredentialValues,
		emit EmitFunc,
	) (domain.Translation, error)
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model           string        `json:"model"`
	Messages        []chatMessage `json:"messages"`
	Stream          bool          `json:"stream"`
	ReasoningEffort string        `json:"reasoning_effort,omitempty"`
}

type chatDelta struct {
	Content *string `json:"content"`
}

type chatChoice struct {
	Index        int `json:"index"`
	Message      *chatMessage
	Delta        *chatDelta
	FinishReason *string `json:"finish_reason"`
}

type chatError struct {
	Message string          `json:"message"`
	Type    string          `json:"type"`
	Param   string          `json:"param"`
	Code    json.RawMessage `json:"code"`
}

type chatResponse struct {
	Choices []chatChoice `json:"choices"`
	Error   *chatError   `json:"error"`
}

type responsesReasoning struct {
	Effort string `json:"effort"`
}

type responsesRequest struct {
	Model        string              `json:"model"`
	Instructions string              `json:"instructions"`
	Input        string              `json:"input"`
	Stream       bool                `json:"stream"`
	Reasoning    *responsesReasoning `json:"reasoning,omitempty"`
}

type responsesContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type responsesOutput struct {
	Type    string             `json:"type"`
	Content []responsesContent `json:"content"`
}

type responsesIncompleteDetails struct {
	Reason string `json:"reason"`
}

type responsesResponse struct {
	Status            string                      `json:"status"`
	Output            []responsesOutput           `json:"output"`
	Error             *chatError                  `json:"error"`
	IncompleteDetails *responsesIncompleteDetails `json:"incomplete_details"`
}

type responsesStreamEvent struct {
	Type     string             `json:"type"`
	Delta    string             `json:"delta"`
	Response *responsesResponse `json:"response"`
	Error    *chatError         `json:"error"`
}

type ChatAdapter struct {
	client             *http.Client
	endpoint           string
	defaultStream      bool
	baseURLFromService bool
	reasoningEfforts   []string
}

func NewStreamingChatAdapter(client *http.Client) *ChatAdapter {
	return &ChatAdapter{
		client:        httpclient.NoRedirect(client),
		endpoint:      defaultChatEndpoint,
		defaultStream: true,
	}
}

func NewOpenAIAdapter(client *http.Client) *ChatAdapter {
	return &ChatAdapter{
		client:             httpclient.NoRedirect(client),
		defaultStream:      true,
		baseURLFromService: true,
		reasoningEfforts:   []string{"none", "minimal", "low", ""},
	}
}

func NewSiliconFlowAdapter(client *http.Client) *ChatAdapter {
	return &ChatAdapter{
		client:        httpclient.NoRedirect(client),
		endpoint:      siliconFlowBaseURL + "/chat/completions",
		defaultStream: true,
	}
}

func (a *ChatAdapter) Translate(
	ctx context.Context,
	req domain.TranslateRequest,
	service domain.ServiceInstance,
	credentials domain.CredentialValues,
	emit EmitFunc,
) (domain.Translation, error) {
	model := strings.TrimSpace(service.Options[domain.FieldModel])
	apiKey, err := providers.Credential(credentials, domain.FieldAPIKey, "API Key")
	if err != nil {
		return domain.Translation{}, err
	}
	if model == "" {
		return domain.Translation{}, errors.New("chat model is empty")
	}
	endpoint := a.endpoint
	protocol := domain.ProtocolCompletions
	if a.baseURLFromService {
		protocol, err = openAIProtocol(service.Options[domain.FieldProtocol])
		if err != nil {
			return domain.Translation{}, err
		}
		endpoint, err = openAIEndpoint(service.Options[domain.FieldBaseURL], protocol)
		if err != nil {
			return domain.Translation{}, err
		}
	}

	efforts := a.reasoningEfforts
	if len(efforts) == 0 {
		efforts = []string{""}
	}
	var lastErr error
	for _, effort := range efforts {
		result, retry, err := a.translateOnce(ctx, endpoint, protocol, model, apiKey, req, effort, emit)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if !retry {
			return domain.Translation{}, err
		}
	}
	return domain.Translation{}, lastErr
}

func (a *ChatAdapter) translateOnce(
	ctx context.Context,
	endpoint, protocol, model, apiKey string,
	req domain.TranslateRequest,
	reasoningEffort string,
	emit EmitFunc,
) (domain.Translation, bool, error) {
	if a.baseURLFromService && protocol == domain.ProtocolResponses {
		return a.translateResponsesOnce(ctx, endpoint, model, apiKey, req, reasoningEffort, emit)
	}
	return a.translateChatOnce(ctx, endpoint, model, apiKey, req, reasoningEffort, emit)
}

func (a *ChatAdapter) translateChatOnce(
	ctx context.Context,
	endpoint, model, apiKey string,
	req domain.TranslateRequest,
	reasoningEffort string,
	emit EmitFunc,
) (domain.Translation, bool, error) {
	payload := chatRequest{
		Model: model,
		Messages: []chatMessage{
			{Role: "system", Content: translationPrompt(req.Source, req.Target, "")},
			{Role: "user", Content: req.Text},
		},
		Stream:          a.defaultStream,
		ReasoningEffort: reasoningEffort,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return domain.Translation{}, false, fmt.Errorf("encode chat request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return domain.Translation{}, false, fmt.Errorf("create chat request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json, text/event-stream")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return domain.Translation{}, false, mapTransportError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return domain.Translation{}, canRetryReasoning(resp.StatusCode, rawErr, reasoningEffort, domain.ProtocolCompletions),
			httpclient.StatusError(resp)
	}
	if err := httpclient.StatusError(resp); err != nil {
		return domain.Translation{}, false, err
	}
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mediaType == "text/event-stream" {
		text, err := readChatStream(resp.Body, emit)
		if err != nil {
			return domain.Translation{}, false, err
		}
		return domain.Translation{Text: text, Source: req.Source, Target: req.Target, Format: "plain"}, false, nil
	}

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONResponseBytes+1))
	if err != nil || len(rawResp) > maxJSONResponseBytes {
		return domain.Translation{}, false, domain.NewFailureError("invalid_response", "服务返回了无法解析的结果", true)
	}
	var decoded chatResponse
	if err := json.Unmarshal(rawResp, &decoded); err != nil {
		return domain.Translation{}, false, domain.NewFailureError("invalid_response", "服务返回了无法解析的结果", true)
	}
	text, err := chatText(decoded)
	if err != nil {
		return domain.Translation{}, false, err
	}
	return domain.Translation{Text: text, Source: req.Source, Target: req.Target, Format: "plain"}, false, nil
}

func openAIProtocol(value string) (string, error) {
	switch value = strings.TrimSpace(value); value {
	case "":
		return domain.ProtocolCompletions, nil
	case domain.ProtocolCompletions, domain.ProtocolResponses:
		return value, nil
	default:
		return "", domain.NewFailureError("invalid_config", "协议格式不正确", false)
	}
}

func openAIEndpoint(baseURL, protocol string) (string, error) {
	resource := "chat/completions"
	if protocol == domain.ProtocolResponses {
		resource = "responses"
	}
	return openAIResourceEndpoint(baseURL, resource)
}

func openAIResourceEndpoint(baseURL, resource string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", domain.NewFailureError("invalid_config", "Base URL 格式不正确", false)
	}
	resourcePath, resourceQuery, _ := strings.Cut(resource, "?")
	path := strings.TrimRight(parsed.Path, "/")
	for _, suffix := range []string{"/chat/completions", "/responses", "/models"} {
		if strings.HasSuffix(path, suffix) {
			path = strings.TrimSuffix(path, suffix)
			break
		}
	}
	path = strings.TrimRight(path, "/") + "/" + strings.TrimLeft(resourcePath, "/")
	parsed.Path = path
	parsed.RawQuery = resourceQuery
	return parsed.String(), nil
}

func (a *ChatAdapter) translateResponsesOnce(
	ctx context.Context,
	endpoint, model, apiKey string,
	req domain.TranslateRequest,
	reasoningEffort string,
	emit EmitFunc,
) (domain.Translation, bool, error) {
	payload := responsesRequest{
		Model:        model,
		Instructions: translationPrompt(req.Source, req.Target, ""),
		Input:        req.Text,
		Stream:       a.defaultStream,
	}
	if reasoningEffort != "" {
		payload.Reasoning = &responsesReasoning{Effort: reasoningEffort}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return domain.Translation{}, false, fmt.Errorf("encode responses request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return domain.Translation{}, false, fmt.Errorf("create responses request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json, text/event-stream")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return domain.Translation{}, false, mapTransportError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return domain.Translation{}, canRetryReasoning(resp.StatusCode, rawErr, reasoningEffort, domain.ProtocolResponses),
			httpclient.StatusError(resp)
	}
	if err := httpclient.StatusError(resp); err != nil {
		return domain.Translation{}, false, err
	}
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mediaType == "text/event-stream" {
		text, err := readResponsesStream(resp.Body, emit)
		if err != nil {
			return domain.Translation{}, false, err
		}
		return domain.Translation{Text: text, Source: req.Source, Target: req.Target, Format: "plain"}, false, nil
	}

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONResponseBytes+1))
	if err != nil || len(rawResp) > maxJSONResponseBytes {
		return domain.Translation{}, false, domain.NewFailureError("invalid_response", "服务返回了无法解析的结果", true)
	}
	var decoded responsesResponse
	if err := json.Unmarshal(rawResp, &decoded); err != nil {
		return domain.Translation{}, false, domain.NewFailureError("invalid_response", "服务返回了无法解析的结果", true)
	}
	text, err := responsesText(decoded)
	if err != nil {
		return domain.Translation{}, false, err
	}
	return domain.Translation{Text: text, Source: req.Source, Target: req.Target, Format: "plain"}, false, nil
}

func canRetryReasoning(status int, raw []byte, effort, protocol string) bool {
	if effort == "" || (status != http.StatusBadRequest && status != http.StatusUnprocessableEntity) {
		return false
	}
	var response chatResponse
	if err := json.Unmarshal(raw, &response); err != nil || response.Error == nil {
		return false
	}
	param := strings.ToLower(strings.TrimSpace(response.Error.Param))
	if strings.Contains(param, "reasoning") {
		return true
	}
	message := strings.ToLower(response.Error.Message)
	parameter := "reasoning_effort"
	if protocol == domain.ProtocolResponses {
		parameter = "reasoning.effort"
	}
	if strings.Contains(message, parameter) || strings.Contains(message, "reasoning effort") ||
		strings.Contains(message, "reasoning.effort") {
		return true
	}
	return strings.Contains(message, strings.ToLower(effort)) &&
		(strings.Contains(message, "unsupported") ||
			strings.Contains(message, "not supported") ||
			strings.Contains(message, "invalid"))
}

func readChatStream(body io.Reader, emit EmitFunc) (string, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), maxSSELineBytes)
	var data [][]byte
	eventBytes := 0
	var text strings.Builder
	finished := false
	sawDone := false

	flush := func() error {
		if len(data) == 0 {
			return nil
		}
		payload := bytes.Join(data, []byte("\n"))
		data = data[:0]
		eventBytes = 0
		if bytes.Equal(bytes.TrimSpace(payload), []byte("[DONE]")) {
			sawDone = true
			return nil
		}
		var response chatResponse
		if err := json.Unmarshal(payload, &response); err != nil {
			return domain.NewFailureError("invalid_stream", "服务返回了无法解析的流式结果", true)
		}
		if response.Error != nil {
			return domain.NewFailureError("provider_error", "翻译服务返回了错误", false)
		}
		for _, choice := range response.Choices {
			if choice.Index != 0 {
				continue
			}
			if choice.Delta != nil && choice.Delta.Content != nil && *choice.Delta.Content != "" {
				chunk := *choice.Delta.Content
				if text.Len()+len(chunk) > maxStreamOutputBytes {
					return domain.NewFailureError("length_limited", "译文超过模型输出上限", false)
				}
				text.WriteString(chunk)
				if emit != nil {
					emit(chunk)
				}
			}
			if choice.FinishReason != nil {
				switch *choice.FinishReason {
				case "stop":
					finished = true
				case "length":
					return domain.NewFailureError("length_limited", "译文超过模型输出上限", false)
				case "content_filter":
					return domain.NewFailureError("content_filtered", "译文被服务过滤", false)
				default:
					return domain.NewFailureError("provider_incomplete", "翻译服务未正常完成", true)
				}
			}
		}
		return nil
	}

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			if err := flush(); err != nil {
				return "", err
			}
			if sawDone && finished {
				break
			}
			continue
		}
		if line[0] == ':' {
			continue
		}
		if bytes.HasPrefix(line, []byte("data:")) {
			value := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
			eventBytes += len(value)
			if eventBytes > maxSSEEventBytes {
				return "", domain.NewFailureError("length_limited", "译文超过模型输出上限", false)
			}
			data = append(data, bytes.Clone(value))
		}
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", err
		}
		return "", domain.NewFailureError("stream_failed", "读取翻译结果时连接中断", true)
	}
	if err := flush(); err != nil {
		return "", err
	}
	if !finished {
		return "", domain.NewFailureError("stream_truncated", "翻译结果没有完整结束", true)
	}
	if text.Len() == 0 {
		return "", domain.NewFailureError("empty_response", "翻译服务返回了 empty 结果", true)
	}
	return text.String(), nil
}

func readResponsesStream(body io.Reader, emit EmitFunc) (string, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), maxSSELineBytes)
	var data [][]byte
	eventBytes := 0
	var text strings.Builder
	finished := false

	flush := func() error {
		if len(data) == 0 {
			return nil
		}
		payload := bytes.Join(data, []byte("\n"))
		data = data[:0]
		eventBytes = 0
		if bytes.Equal(bytes.TrimSpace(payload), []byte("[DONE]")) {
			return nil
		}
		var event responsesStreamEvent
		if err := json.Unmarshal(payload, &event); err != nil {
			return domain.NewFailureError("invalid_stream", "服务返回了无法解析的流式结果", true)
		}
		switch event.Type {
		case "response.output_text.delta":
			if event.Delta == "" {
				return nil
			}
			if text.Len()+len(event.Delta) > maxStreamOutputBytes {
				return domain.NewFailureError("length_limited", "译文超过模型输出上限", false)
			}
			text.WriteString(event.Delta)
			if emit != nil {
				emit(event.Delta)
			}
		case "response.completed":
			finished = true
			if text.Len() == 0 && event.Response != nil {
				fallback, err := responsesText(*event.Response)
				if err != nil {
					return err
				}
				text.WriteString(fallback)
				if emit != nil {
					emit(fallback)
				}
			}
		case "response.failed":
			return domain.NewFailureError("provider_error", "翻译服务返回了错误", false)
		case "response.incomplete":
			if event.Response != nil && event.Response.IncompleteDetails != nil &&
				event.Response.IncompleteDetails.Reason == "max_output_tokens" {
				return domain.NewFailureError("length_limited", "译文超过模型输出上限", false)
			}
			return domain.NewFailureError("provider_incomplete", "翻译服务未正常完成", true)
		case "error":
			return domain.NewFailureError("provider_error", "翻译服务返回了错误", false)
		}
		return nil
	}

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			if err := flush(); err != nil {
				return "", err
			}
			if finished {
				break
			}
			continue
		}
		if line[0] == ':' || bytes.HasPrefix(line, []byte("event:")) {
			continue
		}
		if bytes.HasPrefix(line, []byte("data:")) {
			value := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
			eventBytes += len(value)
			if eventBytes > maxSSEEventBytes {
				return "", domain.NewFailureError("length_limited", "译文超过模型输出上限", false)
			}
			data = append(data, bytes.Clone(value))
		}
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", err
		}
		return "", domain.NewFailureError("stream_failed", "读取翻译结果时连接中断", true)
	}
	if err := flush(); err != nil {
		return "", err
	}
	if !finished {
		return "", domain.NewFailureError("stream_truncated", "翻译结果没有完整结束", true)
	}
	if text.Len() == 0 {
		return "", domain.NewFailureError("empty_response", "翻译服务返回了 empty 结果", true)
	}
	return text.String(), nil
}

func responsesText(response responsesResponse) (string, error) {
	if response.Error != nil {
		return "", domain.NewFailureError("provider_error", "翻译服务返回了错误", false)
	}
	if response.Status == "failed" {
		return "", domain.NewFailureError("provider_error", "翻译服务返回了错误", false)
	}
	if response.Status == "incomplete" {
		if response.IncompleteDetails != nil && response.IncompleteDetails.Reason == "max_output_tokens" {
			return "", domain.NewFailureError("length_limited", "译文超过模型输出上限", false)
		}
		return "", domain.NewFailureError("provider_incomplete", "翻译服务未正常完成", true)
	}
	var text strings.Builder
	for _, output := range response.Output {
		for _, content := range output.Content {
			if content.Type == "output_text" {
				text.WriteString(content.Text)
			}
		}
	}
	if strings.TrimSpace(text.String()) == "" {
		return "", domain.NewFailureError("empty_response", "翻译服务返回了 empty 结果", true)
	}
	return text.String(), nil
}

func chatText(response chatResponse) (string, error) {
	if response.Error != nil {
		return "", domain.NewFailureError("provider_error", "翻译服务返回了错误", false)
	}
	for _, choice := range response.Choices {
		if choice.Index != 0 || choice.Message == nil {
			continue
		}
		if choice.FinishReason == nil || *choice.FinishReason != "stop" {
			return "", domain.NewFailureError("provider_incomplete", "翻译服务未正常完成", true)
		}
		if strings.TrimSpace(choice.Message.Content) == "" {
			return "", domain.NewFailureError("empty_response", "翻译服务返回了 empty 结果", true)
		}
		return choice.Message.Content, nil
	}
	return "", domain.NewFailureError("invalid_response", "翻译服务没有返回有效结果", true)
}

func translationPrompt(source, target, custom string) string {
	if source == "" || source == "auto" {
		source = "the detected language"
	}
	direction := fmt.Sprintf("Translate from %s to %s.", source, target)
	if custom = strings.TrimSpace(custom); custom != "" {
		return custom + "\n\n" + direction
	}
	return direction + " Return only the translated text and preserve paragraph breaks."
}

func mapTransportError(err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return domain.NewFailureError("timeout", "翻译服务响应超时", true)
	}
	return domain.NewFailureError("network_failed", "无法连接翻译服务", true)
}
