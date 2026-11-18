//go:build darwin

package main

import (
	"net/http"
	"testing"

	"glint/internal/providers/translate"
)

func TestTranslationAdapterSupportsInitialProviders(t *testing.T) {
	client := &http.Client{}
	tests := map[string]any{
		"deepl": (*translate.DeepLAdapter)(nil),
		"zhipu": (*translate.ChatAdapter)(nil),
	}
	for providerID, wantType := range tests {
		adapter, err := translationAdapter(providerID, client)
		if err != nil {
			t.Fatalf("%s: %v", providerID, err)
		}
		switch wantType.(type) {
		case *translate.DeepLAdapter:
			if _, ok := adapter.(*translate.DeepLAdapter); !ok {
				t.Errorf("%s adapter = %T", providerID, adapter)
			}
		case *translate.ChatAdapter:
			if _, ok := adapter.(*translate.ChatAdapter); !ok {
				t.Errorf("%s adapter = %T", providerID, adapter)
			}
		}
	}
	for _, providerID := range []string{"apple-translate", "openai", "claude", "gemini"} {
		if _, err := translationAdapter(providerID, client); err == nil {
			t.Errorf("%s should be outside the initial scope", providerID)
		}
	}
}

func TestOCRRecognizerFactorySupportsOnlyVolcengine(t *testing.T) {
	recognizer, err := newOCRRecognizer("volcengine-ocr", nil, &http.Client{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := recognizer.(secureOCRRecognizer); !ok {
		t.Fatalf("recognizer = %T", recognizer)
	}
	if _, err := newOCRRecognizer("vision", nil, &http.Client{}); err == nil {
		t.Fatal("vision should be outside the initial scope")
	}
}
