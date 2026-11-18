package catalog

import (
	"encoding/json"
	"testing"

	"glint/internal/domain"
)

func TestCatalogContainsBobServiceSet(t *testing.T) {
	required := []string{
		"volcengine-translate", "tencent-translate", "alibaba-translate", "baidu-translate",
		"youdao-translate", "caiyun-translate", "niutrans-translate", "google-translate",
		"microsoft-translate", "amazon-translate", "deepl",
		"zhipu", "siliconflow", "aihubmix", "sophnet", "302ai", "openai", "azure-openai",
		"claude", "gemini", "groq", "grok", "openrouter", "deepseek", "qwen", "ernie",
		"doubao", "hunyuan", "modelark", "kimi", "ollama", "lm-studio", "openai-compatible",
		"bilibili-translate", "apple-translate", "collins-dictionary",
		"vision", "volcengine-ocr", "tencent-ocr", "tencent-image-translate", "baidu-ocr",
		"youdao-ocr", "google-ocr",
	}
	for _, id := range required {
		if _, ok := Definition(id); !ok {
			t.Errorf("catalog is missing %q", id)
		}
	}
}

func TestCatalogDescriptorsAreUsable(t *testing.T) {
	for _, definition := range All() {
		if definition.ID == "" || definition.Name == "" || definition.Category == "" ||
			definition.Transport == "" {
			t.Errorf("incomplete definition: %+v", definition)
		}
	}
}

func TestKnownChatProvidersHaveOfficialDefaultEndpoints(t *testing.T) {
	for _, id := range []string{
		"zhipu", "siliconflow", "openai", "groq", "grok", "openrouter",
		"deepseek", "kimi", "modelark",
	} {
		definition, ok := Definition(id)
		if !ok {
			t.Fatalf("missing provider %q", id)
		}
		var endpointFound bool
		for _, field := range definition.Fields {
			if field.Key != "endpoint" {
				continue
			}
			endpointFound = len(field.Default) > 2
		}
		if !endpointFound {
			t.Errorf("%s has no endpoint default", id)
		}
	}
}

func TestProtocolSpecificAIProvidersExposeUsableFields(t *testing.T) {
	for id, endpoint := range map[string]string{
		"claude": "https://api.anthropic.com",
		"gemini": "https://generativelanguage.googleapis.com",
	} {
		definition, ok := Definition(id)
		if !ok {
			t.Fatalf("missing provider %q", id)
		}
		if got := fieldDefault(definition, "endpoint"); got != endpoint {
			t.Errorf("%s endpoint = %q, want %q", id, got, endpoint)
		}
	}

	azure, ok := Definition("azure-openai")
	if !ok {
		t.Fatal("missing Azure OpenAI definition")
	}
	for _, key := range []string{"endpoint", "deployment", "api_version", "prompt"} {
		if !hasField(azure, key) {
			t.Errorf("Azure OpenAI is missing %q", key)
		}
	}
	if hasField(azure, "model") {
		t.Error("Azure OpenAI should use deployment instead of a model field")
	}
}

func fieldDefault(definition domain.ProviderDefinition, key string) string {
	for _, field := range definition.Fields {
		if field.Key != key || len(field.Default) == 0 {
			continue
		}
		var value string
		_ = json.Unmarshal(field.Default, &value)
		return value
	}
	return ""
}

func hasField(definition domain.ProviderDefinition, key string) bool {
	for _, field := range definition.Fields {
		if field.Key == key {
			return true
		}
	}
	return false
}
