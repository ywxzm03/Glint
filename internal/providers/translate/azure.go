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

type AzureOpenAIAdapter struct {
	client *http.Client
}

func NewAzureOpenAIAdapter(client *http.Client) *AzureOpenAIAdapter {
	return &AzureOpenAIAdapter{client: httpclient.NoRedirect(client)}
}

func (a *AzureOpenAIAdapter) Translate(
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
	deployment, _, err := httpclient.Option[string](service, "deployment")
	if err != nil {
		return domain.Translation{}, err
	}
	apiVersion, _, err := httpclient.Option[string](service, "api_version")
	if err != nil {
		return domain.Translation{}, err
	}
	endpoint, err = azureChatEndpoint(endpoint, deployment, apiVersion)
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
	payload := azureChatRequest{
		Messages: []azureRequestMessage{
			{Role: "system", Content: prompt},
			{Role: "user", Content: req.Text},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return domain.Translation{}, fmt.Errorf("encode Azure OpenAI request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return domain.Translation{}, fmt.Errorf("create Azure OpenAI request: %w", err)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Api-Key", credentials["api_key"])

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return domain.Translation{}, mapTransportError(err)
	}
	defer resp.Body.Close()
	if err := httpclient.StatusError(resp); err != nil {
		return domain.Translation{}, err
	}

	var decoded azureChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return domain.Translation{}, mapTransportError(err)
		}
		return domain.Translation{}, providers.NewError("invalid_response", "Azure OpenAI 返回了无法解析的结果", true)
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

func azureChatEndpoint(raw, deployment, apiVersion string) (string, error) {
	deployment = strings.TrimSpace(deployment)
	if deployment == "" {
		return "", errors.New("Azure OpenAI deployment is empty")
	}
	apiVersion = strings.TrimSpace(apiVersion)
	if apiVersion == "" {
		return "", errors.New("Azure OpenAI api_version is empty")
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid Azure OpenAI endpoint %q", raw)
	}
	path := strings.TrimRight(parsed.Path, "/")
	if deploymentIndex := strings.Index(path, "/openai/deployments/"); deploymentIndex >= 0 {
		path = path[:deploymentIndex]
	}
	path = strings.TrimSuffix(path, "/openai")
	path += "/openai/deployments/" + url.PathEscape(deployment) + "/chat/completions"
	parsed.Path = path
	parsed.RawPath = ""
	query := parsed.Query()
	query.Set("api-version", apiVersion)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

type azureChatRequest struct {
	Messages []azureRequestMessage `json:"messages"`
}

type azureRequestMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type azureChatResponse struct {
	Choices []azureChatChoice `json:"choices"`
	Error   *azureChatError   `json:"error"`
}

type azureChatChoice struct {
	Index        int                   `json:"index"`
	Message      *azureResponseMessage `json:"message"`
	FinishReason *string               `json:"finish_reason"`
}

type azureResponseMessage struct {
	Role    string  `json:"role"`
	Content string  `json:"content"`
	Refusal *string `json:"refusal"`
}

type azureChatError struct {
	Code    any    `json:"code"`
	Message string `json:"message"`
}

func (response azureChatResponse) translation() (string, error) {
	if response.Error != nil {
		return "", providers.NewError("provider_error", "Azure OpenAI 返回了错误", false)
	}
	for _, choice := range response.Choices {
		if choice.Index != 0 || choice.Message == nil {
			continue
		}
		if choice.FinishReason == nil {
			return "", providers.NewError("provider_incomplete", "Azure OpenAI 没有返回完成状态", true)
		}
		switch *choice.FinishReason {
		case "stop":
		case "length":
			return "", providers.NewError("length_limited", "译文超过模型输出上限", false)
		case "content_filter":
			return "", providers.NewError("content_filtered", "译文被服务过滤", false)
		default:
			return "", providers.NewError("provider_incomplete", "Azure OpenAI 未正常完成翻译", true)
		}
		if choice.Message.Refusal != nil && strings.TrimSpace(*choice.Message.Refusal) != "" {
			return "", providers.NewError("content_filtered", "译文被服务拒绝", false)
		}
		if strings.TrimSpace(choice.Message.Content) == "" {
			return "", providers.NewError("empty_response", "Azure OpenAI 没有返回译文", true)
		}
		return choice.Message.Content, nil
	}
	return "", providers.NewError("invalid_response", "Azure OpenAI 没有返回有效结果", true)
}

var _ Adapter = (*AzureOpenAIAdapter)(nil)
