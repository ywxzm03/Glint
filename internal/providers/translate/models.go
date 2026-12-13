package translate

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"glint/internal/domain"
	"glint/internal/providers/httpclient"
)

type openAIModel struct {
	ID string `json:"id"`
}

type openAIModelsResponse struct {
	Data  []openAIModel `json:"data"`
	Error *chatError    `json:"error"`
}

const (
	siliconFlowBaseURL        = "https://api.siliconflow.cn/v1"
	openAIModelsResource      = "models"
	siliconFlowModelsResource = "models?sub_type=chat"
)

// ListOpenAIModels returns the model IDs exposed by an OpenAI-compatible API.
func ListOpenAIModels(
	ctx context.Context,
	client *http.Client,
	baseURL, apiKey string,
) ([]string, error) {
	return listModels(ctx, client, baseURL, openAIModelsResource, apiKey)
}

// ListSiliconFlowModels returns the chat model IDs exposed by SiliconFlow.
func ListSiliconFlowModels(
	ctx context.Context,
	client *http.Client,
	apiKey string,
) ([]string, error) {
	return listModels(ctx, client, siliconFlowBaseURL, siliconFlowModelsResource, apiKey)
}

func listModels(
	ctx context.Context,
	client *http.Client,
	baseURL, resource, apiKey string,
) ([]string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, domain.NewFailureError("invalid_config", "API Key 不能为空", false)
	}
	endpoint, err := openAIResourceEndpoint(baseURL, resource)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, domain.NewFailureError("invalid_config", "Base URL 格式不正确", false)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := httpclient.NoRedirect(client).Do(req)
	if err != nil {
		return nil, mapTransportError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		return nil, httpclient.StatusError(resp)
	}
	if err := httpclient.StatusError(resp); err != nil {
		return nil, err
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONResponseBytes+1))
	if err != nil || len(raw) > maxJSONResponseBytes {
		return nil, domain.NewFailureError("invalid_response", "服务返回了无法解析的模型列表", true)
	}
	var decoded openAIModelsResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, domain.NewFailureError("invalid_response", "服务返回了无法解析的模型列表", true)
	}
	if decoded.Error != nil {
		return nil, domain.NewFailureError("provider_error", "服务返回了模型列表错误", false)
	}
	seen := make(map[string]struct{}, len(decoded.Data))
	models := make([]string, 0, len(decoded.Data))
	for _, model := range decoded.Data {
		id := strings.TrimSpace(model.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, id)
	}
	if len(models) == 0 {
		return nil, domain.NewFailureError("invalid_response", "服务没有返回可用模型", true)
	}
	slices.Sort(models)
	return models, nil
}
