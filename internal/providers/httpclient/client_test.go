package httpclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestNoRedirectDoesNotModifyDefaultClient(t *testing.T) {
	original := http.DefaultClient
	originalRedirect := errors.New("original redirect policy")
	http.DefaultClient = &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return originalRedirect
		},
	}
	t.Cleanup(func() {
		http.DefaultClient = original
	})

	client := NoRedirect(nil)
	if client == http.DefaultClient {
		t.Fatal("NoRedirect returned http.DefaultClient")
	}
	if err := http.DefaultClient.CheckRedirect(nil, nil); !errors.Is(err, originalRedirect) {
		t.Fatalf("default redirect error = %v", err)
	}
	if err := client.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("redirect error = %v", err)
	}
}

func TestNoRedirectClonesProvidedClient(t *testing.T) {
	originalRedirect := errors.New("original redirect policy")
	base := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return originalRedirect
		},
	}

	client := NoRedirect(base)
	if client == base {
		t.Fatal("NoRedirect returned the provided client")
	}
	if err := base.CheckRedirect(nil, nil); !errors.Is(err, originalRedirect) {
		t.Fatalf("provided redirect error = %v", err)
	}
	if err := client.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("redirect error = %v", err)
	}
}

func TestWarmerDeduplicatesOriginsAndRespectsFreshness(t *testing.T) {
	var hits atomic.Int32
	done := make(chan struct{}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("method = %s, want HEAD", r.Method)
		}
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		done <- struct{}{}
	}))
	defer server.Close()

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	warmer := NewWarmer(server.Client())
	warmer.now = func() time.Time { return now }

	warmer.Prewarm(context.Background(), server.URL+"/v1/chat", server.URL+"/v2/translate", "invalid-url")
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("warmer did not probe origin")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		warmer.mu.Lock()
		_, active := warmer.inFlight[server.URL]
		warmer.mu.Unlock()
		if !active {
			break
		}
		time.Sleep(time.Millisecond)
	}

	warmer.Prewarm(context.Background(), server.URL+"/again")
	if got := hits.Load(); got != 1 {
		t.Fatalf("hits within freshness = %d, want 1", got)
	}

	now = now.Add(defaultWarmFreshness + time.Second)
	warmer.Prewarm(context.Background(), server.URL+"/after-ttl")
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("warmer did not re-probe after freshness window")
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("hits after freshness = %d, want 2", got)
	}
}
