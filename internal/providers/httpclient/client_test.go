package httpclient

import (
	"errors"
	"net/http"
	"testing"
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
