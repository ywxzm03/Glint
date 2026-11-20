package httpclient

import (
	"net/http"

	"glint/internal/domain"
)

func NoRedirect(base *http.Client) *http.Client {
	client := http.DefaultClient
	if base != nil {
		client = base
	}
	cloned := *client
	cloned.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &cloned
}

func StatusError(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return domain.NewFailureError("auth_failed", "服务鉴权失败", false)
	case http.StatusTooManyRequests:
		return domain.NewFailureError("rate_limited", "服务请求过于频繁", true)
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return domain.NewFailureError("timeout", "服务响应超时", true)
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return domain.NewFailureError("provider_redirected", "服务尝试跳转到其他地址", false)
	}
	if resp.StatusCode >= 500 {
		return domain.NewFailureError("service_unavailable", "服务暂时不可用", true)
	}
	if resp.StatusCode >= 400 {
		return domain.NewFailureError("request_rejected", "服务拒绝了请求", false)
	}
	return nil
}
