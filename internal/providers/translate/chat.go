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

type Error = providers.Error

type EmitFunc func(string)

const defaultChatEndpoint = "https://open.bigmodel.cn/api/paas/v4/chat/completions"

type Adapter interface {
	Translate(
		ctx context.Context,
		req domain.TranslateRequest,
		service domain.ServiceInstance,
		credentials map[string]string,
		emit EmitFunc,
	) (domain.Translation, error)
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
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
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    any    `json:"code"`
}

type chatResponse struct {
	Choices []chatChoice `json:"choices"`
	Error   *chatError   `json:"error"`
}

type ChatAdapter struct {
	client        *http.Client
	defaultStream bool
}

func newChatAdapter(client *http.Client) *ChatAdapter {
	return &ChatAdapter{client: httpclient.NoRedirect(client)}
}

func NewStreamingChatAdapter(client *http.Client) *ChatAdapter {
	return &ChatAdapter{client: httpclient.NoRedirect(client), defaultStream: true}
}

func (a *ChatAdapter) Translate(
	ctx context.Context,
	req domain.TranslateRequest,
	service domain.ServiceInstance,
	credentials map[string]string,
	emit EmitFunc,
) (domain.Translation, error) {
	endpoint, err := resolveChatEndpoint(service)
	if err != nil {
		return domain.Translation{}, err
	}
	model, _, err := httpclient.Option[string](service, "model")
	if err != nil {
		return domain.Translation{}, err
	}
	prompt, _, err := httpclient.Option[string](service, "prompt")
	if err != nil {
		return domain.Translation{}, err
	}
	stream, configuredStream, err := httpclient.Option[bool](service, "stream")
	if err != nil {
		return domain.Translation{}, err
	}
	if !configuredStream {
		stream = a.defaultStream
	}
	if strings.TrimSpace(model) == "" {
		return domain.Translation{}, errors.New("chat model is empty")
	}
	payload := chatRequest{
		Model: model,
		Messages: []chatMessage{
			{Role: "system", Content: translationPrompt(req.Source, req.Target, prompt)},
			{Role: "user", Content: req.Text},
		},
		Stream: stream,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return domain.Translation{}, fmt.Errorf("encode chat request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return domain.Translation{}, fmt.Errorf("create chat request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json, text/event-stream")
	if apiKey := credentials["api_key"]; apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return domain.Translation{}, mapTransportError(err)
	}
	defer resp.Body.Close()
	if err := httpclient.StatusError(resp); err != nil {
		return domain.Translation{}, err
	}
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if stream || mediaType == "text/event-stream" {
		text, err := readChatStream(resp.Body, emit)
		if err != nil {
			return domain.Translation{}, err
		}
		return domain.Translation{Text: text, Source: req.Source, Target: req.Target, Format: "plain"}, nil
	}

	var decoded chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return domain.Translation{}, providers.NewError("invalid_response", "服务返回了无法解析的结果", true)
	}
	text, err := chatText(decoded)
	if err != nil {
		return domain.Translation{}, err
	}
	return domain.Translation{Text: text, Source: req.Source, Target: req.Target, Format: "plain"}, nil
}

func resolveChatEndpoint(service domain.ServiceInstance) (string, error) {
	endpoint, _, err := httpclient.Option[string](service, "endpoint")
	if err != nil {
		return "", err
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		endpoint = defaultChatEndpoint
	}
	if _, err := url.ParseRequestURI(endpoint); err != nil {
		return "", fmt.Errorf("invalid chat endpoint: %w", err)
	}
	return endpoint, nil
}

func readChatStream(body io.Reader, emit EmitFunc) (string, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	var data [][]byte
	var text strings.Builder
	finished := false
	sawDone := false

	flush := func() error {
		if len(data) == 0 {
			return nil
		}
		payload := bytes.Join(data, []byte("\n"))
		data = data[:0]
		if bytes.Equal(bytes.TrimSpace(payload), []byte("[DONE]")) {
			sawDone = true
			return nil
		}
		var response chatResponse
		if err := json.Unmarshal(payload, &response); err != nil {
			return providers.NewError("invalid_stream", "服务返回了无法解析的流式结果", true)
		}
		if response.Error != nil {
			return providers.NewError("provider_error", "翻译服务返回了错误", false)
		}
		for _, choice := range response.Choices {
			if choice.Index != 0 {
				continue
			}
			if choice.Delta != nil && choice.Delta.Content != nil && *choice.Delta.Content != "" {
				text.WriteString(*choice.Delta.Content)
				if emit != nil {
					emit(*choice.Delta.Content)
				}
			}
			if choice.FinishReason != nil {
				switch *choice.FinishReason {
				case "stop":
					finished = true
				case "length":
					return providers.NewError("length_limited", "译文超过模型输出上限", false)
				case "content_filter":
					return providers.NewError("content_filtered", "译文被服务过滤", false)
				default:
					return providers.NewError("provider_incomplete", "翻译服务未正常完成", true)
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
			data = append(data, value)
		}
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", err
		}
		return "", providers.NewError("stream_failed", "读取翻译结果时连接中断", true)
	}
	if err := flush(); err != nil {
		return "", err
	}
	if !finished {
		return "", providers.NewError("stream_truncated", "翻译结果没有完整结束", true)
	}
	if text.Len() == 0 {
		return "", providers.NewError("empty_response", "翻译服务返回了 empty 结果", true)
	}
	return text.String(), nil
}

func chatText(response chatResponse) (string, error) {
	if response.Error != nil {
		return "", providers.NewError("provider_error", "翻译服务返回了错误", false)
	}
	for _, choice := range response.Choices {
		if choice.Index != 0 || choice.Message == nil {
			continue
		}
		if choice.FinishReason == nil || *choice.FinishReason != "stop" {
			return "", providers.NewError("provider_incomplete", "翻译服务未正常完成", true)
		}
		if strings.TrimSpace(choice.Message.Content) == "" {
			return "", providers.NewError("empty_response", "翻译服务返回了 empty 结果", true)
		}
		return choice.Message.Content, nil
	}
	return "", providers.NewError("invalid_response", "翻译服务没有返回有效结果", true)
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
		return providers.NewError("timeout", "翻译服务响应超时", true)
	}
	return providers.NewError("network_failed", "无法连接翻译服务", true)
}
