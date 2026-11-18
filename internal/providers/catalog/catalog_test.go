package catalog

import "testing"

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
