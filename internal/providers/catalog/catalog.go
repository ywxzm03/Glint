package catalog

import (
	"encoding/json"
	"sort"

	"glint/internal/domain"
)

var definitions = map[string]domain.ProviderDefinition{
	"deepl": {
		ID: "deepl", Name: "DeepL", Category: "translate", Transport: "http", ModelMode: "none",
		Fields: []domain.ProviderField{
			{
				Key: "endpoint", Label: "接口地址", Kind: "text", Required: true,
				Default: rawString("https://api-free.deepl.com/v2/translate"),
			},
			{Key: "api_key", Label: "API Key", Kind: "password", Required: true, Secret: true},
		},
	},
	"zhipu": {
		ID: "zhipu", Name: "智谱翻译", Category: "translate", Transport: "http", ModelMode: "list_and_manual",
		Fields: []domain.ProviderField{
			{
				Key: "endpoint", Label: "接口地址", Kind: "text", Required: true,
				Default: rawString("https://open.bigmodel.cn/api/paas/v4/chat/completions"),
			},
			{Key: "model", Label: "模型", Kind: "text", Required: true},
			{Key: "prompt", Label: "翻译提示词", Kind: "text"},
			{Key: "api_key", Label: "API Key", Kind: "password", Required: true, Secret: true},
		},
	},
	"volcengine-ocr": {
		ID: "volcengine-ocr", Name: "火山 OCR", Category: "ocr", Transport: "http", ModelMode: "none",
		Fields: []domain.ProviderField{
			{Key: "access_key", Label: "Access Key", Kind: "password", Required: true, Secret: true},
			{Key: "secret_key", Label: "Secret Key", Kind: "password", Required: true, Secret: true},
			{Key: "session_token", Label: "Session Token", Kind: "password", Secret: true},
			{Key: "region", Label: "区域", Kind: "text", Default: rawString("cn-north-1")},
			{
				Key: "endpoint", Label: "接口地址", Kind: "text",
				Default: rawString("https://visual.volcengineapi.com"),
			},
			{
				Key: "mode", Label: "识别模式", Kind: "select", Default: rawString("text_block"),
				Choices: []string{"default", "text_block"},
			},
		},
	},
}

func Definition(id string) (domain.ProviderDefinition, bool) {
	definition, ok := definitions[id]
	return definition, ok
}

func All() []domain.ProviderDefinition {
	ids := make([]string, 0, len(definitions))
	for id := range definitions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	result := make([]domain.ProviderDefinition, 0, len(ids))
	for _, id := range ids {
		result = append(result, definitions[id])
	}
	return result
}

func rawString(value string) json.RawMessage {
	data, _ := json.Marshal(value)
	return data
}
