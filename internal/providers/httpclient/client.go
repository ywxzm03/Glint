package httpclient

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"glint/internal/domain"
)

const (
	defaultWarmFreshness = 30 * time.Second
	defaultWarmTimeout   = 5 * time.Second
)

// NewClient returns an HTTP client configured for persistent HTTP/2 keep-alive
// connections shared across OCR and translation providers.
func NewClient(timeout time.Duration) *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       120 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}
}

// Warmer establishes pooled TCP/TLS/HTTP2 connections to provider origins ahead
// of actual API requests (e.g. while the user is selecting a screenshot region).
type Warmer struct {
	client    *http.Client
	freshness time.Duration
	now       func() time.Time

	mu       sync.Mutex
	inFlight map[string]struct{}
	warmedAt map[string]time.Time
}

func NewWarmer(client *http.Client) *Warmer {
	return &Warmer{
		client:    NoRedirect(client),
		freshness: defaultWarmFreshness,
		now:       time.Now,
		inFlight:  make(map[string]struct{}),
		warmedAt:  make(map[string]time.Time),
	}
}

// Prewarm issues best-effort concurrent HEAD probes to the distinct origins of
// rawURLs so DNS, TCP, and TLS handshakes finish before the real request runs.
func (w *Warmer) Prewarm(ctx context.Context, rawURLs ...string) {
	if w == nil || len(rawURLs) == 0 {
		return
	}
	seen := make(map[string]struct{}, len(rawURLs))
	for _, raw := range rawURLs {
		origin := originURL(raw)
		if origin == "" {
			continue
		}
		if _, dup := seen[origin]; dup {
			continue
		}
		seen[origin] = struct{}{}
		if !w.beginOrigin(origin) {
			continue
		}
		go w.warmOrigin(ctx, origin)
	}
}

func (w *Warmer) beginOrigin(origin string) bool {
	now := w.now()
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, active := w.inFlight[origin]; active {
		return false
	}
	if last, ok := w.warmedAt[origin]; ok && now.Sub(last) < w.freshness {
		return false
	}
	w.inFlight[origin] = struct{}{}
	return true
}

func (w *Warmer) warmOrigin(parent context.Context, origin string) {
	succeeded := false
	defer func() {
		w.mu.Lock()
		delete(w.inFlight, origin)
		if succeeded {
			w.warmedAt[origin] = w.now()
		}
		w.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(parent, defaultWarmTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, origin+"/", nil)
	if err != nil {
		return
	}
	resp, err := w.client.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	succeeded = true
}

func originURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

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
