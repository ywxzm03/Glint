package translate

import (
	"context"
	"errors"
	"testing"

	"glint/internal/domain"
)

func TestAppleTranslateAdapterUsesNativeResult(t *testing.T) {
	var request domain.TranslateRequest
	adapter := NewAppleTranslateAdapter(func(
		_ context.Context,
		text string,
		source string,
		target string,
	) (string, error) {
		request = domain.TranslateRequest{Text: text, Source: source, Target: target}
		return "你好", nil
	})

	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		domain.ServiceInstance{ProviderID: "apple-translate"},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if request.Text != "Hello" || request.Source != "en" || request.Target != "zh-Hans" {
		t.Fatalf("native request = %+v", request)
	}
	if result.Text != "你好" || result.Source != "en" ||
		result.Target != "zh-Hans" || result.Format != "plain" {
		t.Fatalf("result = %+v", result)
	}
}

func TestAppleTranslateAdapterRejectsEmptyNativeResult(t *testing.T) {
	adapter := NewAppleTranslateAdapter(func(
		context.Context,
		string,
		string,
		string,
	) (string, error) {
		return " \n ", nil
	})

	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		domain.ServiceInstance{ProviderID: "apple-translate"},
		nil,
		nil,
	)
	var providerErr *Error
	if !errors.As(err, &providerErr) || providerErr.Failure.Code != "empty_response" {
		t.Fatalf("error = %v", err)
	}
}
