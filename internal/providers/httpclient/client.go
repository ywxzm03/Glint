package httpclient

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"glint/internal/domain"
	"glint/internal/providers"
)

func NoRedirect(base *http.Client) *http.Client {
	client := http.DefaultClient
	if base != nil {
		cloned := *base
		client = &cloned
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return client
}

func Option[T any](service domain.ServiceInstance, key string) (T, bool, error) {
	var zero T
	raw, ok := service.Options[key]
	if !ok || len(raw) == 0 {
		return zero, false, nil
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return zero, true, fmt.Errorf("decode option %s: %w", key, err)
	}
	return value, true, nil
}

func StatusError(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return providers.NewError("auth_failed", "服务鉴权失败", false)
	case http.StatusTooManyRequests:
		return providers.NewError("rate_limited", "服务请求过于频繁", true)
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return providers.NewError("timeout", "服务响应超时", true)
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return providers.NewError("provider_redirected", "服务尝试跳转到其他地址", false)
	}
	if resp.StatusCode >= 500 {
		return providers.NewError("service_unavailable", "服务暂时不可用", true)
	}
	if resp.StatusCode >= 400 {
		return providers.NewError("request_rejected", "服务拒绝了请求", false)
	}
	return nil
}

func IsContextError(err error) bool {
	return errors.Is(err, http.ErrHandlerTimeout)
}
