package catalog

import (
	"encoding/json"
	"sort"

	"glint/internal/domain"
)

var definitions = map[string]domain.ProviderDefinition{}

func init() {
	addAI(
		"zhipu", "智谱 GLM",
		"siliconflow", "硅基流动",
		"aihubmix", "AIHubMix",
		"sophnet", "SophNet",
		"302ai", "302.AI",
		"openai", "OpenAI",
		"groq", "Groq",
		"grok", "Grok",
		"openrouter", "OpenRouter",
		"deepseek", "DeepSeek",
		"qwen", "通义千问",
		"ernie", "文心一言",
		"doubao", "豆包",
		"hunyuan", "混元",
		"modelark", "模力方舟",
		"kimi", "Kimi",
	)
	addHTTPTranslate("claude", "Claude", "api_key")
	addHTTPTranslate("gemini", "Gemini", "api_key")
	addDefinition(domain.ProviderDefinition{
		ID: "azure-openai", Name: "Azure OpenAI", Category: "translate", Transport: "http",
		Fields: []domain.ProviderField{
			{Key: "endpoint", Label: "资源地址", Kind: "text", Required: true},
			{Key: "deployment", Label: "部署名称", Kind: "text", Required: true},
			{Key: "api_version", Label: "API 版本", Kind: "text", Required: true},
			{Key: "prompt", Label: "翻译提示词", Kind: "text"},
			{Key: "api_key", Label: "API Key", Kind: "password", Required: true, Secret: true},
		},
		ModelMode: "manual",
	})
	addHTTPTranslate("ollama", "Ollama", "")
	addHTTPTranslate("lm-studio", "LM Studio", "")
	addHTTPTranslate("openai-compatible", "OpenAI 兼容", "api_key")
	addHTTPTranslate("deepl", "DeepL", "api_key")

	for id, name := range map[string]string{
		"volcengine-translate": "火山翻译",
		"tencent-translate":    "腾讯翻译君",
		"alibaba-translate":    "阿里翻译",
		"baidu-translate":      "百度翻译",
		"youdao-translate":     "有道翻译",
		"caiyun-translate":     "彩云小译",
		"niutrans-translate":   "小牛翻译",
		"google-translate":     "Google 翻译",
		"microsoft-translate":  "Microsoft 翻译",
		"amazon-translate":     "Amazon 翻译",
	} {
		addHTTPTranslate(id, name, "api_key")
	}

	addNativeTranslate("apple-translate", "macOS 系统翻译")
	addNativeTranslate("collins-dictionary", "简明英汉词典")
	addHTTPTranslate("bilibili-translate", "bilibili 翻译", "")

	addDefinition(domain.ProviderDefinition{
		ID: "vision", Name: "macOS 离线识别", Category: "ocr", Transport: "native", ModelMode: "none",
	})
	addDefinition(domain.ProviderDefinition{
		ID: "volcengine-ocr", Name: "火山 OCR", Category: "ocr", Transport: "http", ModelMode: "none",
		Fields: []domain.ProviderField{
			{Key: "access_key", Label: "Access Key", Kind: "password", Required: true, Secret: true},
			{Key: "secret_key", Label: "Secret Key", Kind: "password", Required: true, Secret: true},
			{Key: "session_token", Label: "Session Token", Kind: "password", Secret: true},
			{Key: "region", Label: "区域", Kind: "text", Default: rawString("cn-north-1")},
			{Key: "endpoint", Label: "接口地址", Kind: "text", Default: rawString("https://visual.volcengineapi.com")},
			{Key: "mode", Label: "识别模式", Kind: "select", Default: rawString("text_block"), Choices: []string{"default", "text_block"}},
		},
	})
	for id, name := range map[string]string{
		"tencent-ocr":             "腾讯 OCR",
		"tencent-image-translate": "腾讯图片翻译",
		"baidu-ocr":               "百度 OCR",
		"youdao-ocr":              "有道 OCR",
		"google-ocr":              "Google OCR",
	} {
		addHTTPTranslateLikeOCR(id, name)
	}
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

func addAI(pairs ...string) {
	for i := 0; i < len(pairs); i += 2 {
		addHTTPTranslate(pairs[i], pairs[i+1], "api_key")
	}
}

func addHTTPTranslate(id, name, secretKey string) {
	fields := []domain.ProviderField{
		{Key: "endpoint", Label: "接口地址", Kind: "text", Required: true},
		{Key: "model", Label: "模型", Kind: "text", Required: true},
		{Key: "prompt", Label: "翻译提示词", Kind: "text"},
	}
	if endpoint := defaultEndpoint(id); endpoint != "" {
		fields[0].Default = rawString(endpoint)
	}
	if secretKey != "" {
		fields = append(fields, domain.ProviderField{
			Key: secretKey, Label: "API Key", Kind: "password", Required: true, Secret: true,
		})
	}
	addDefinition(domain.ProviderDefinition{
		ID: id, Name: name, Category: "translate", Transport: "http",
		Fields: fields, ModelMode: "list_and_manual",
	})
}

func defaultEndpoint(id string) string {
	return map[string]string{
		"zhipu":       "https://open.bigmodel.cn/api/paas/v4/chat/completions",
		"siliconflow": "https://api.siliconflow.cn/v1/chat/completions",
		"openai":      "https://api.openai.com/v1/chat/completions",
		"groq":        "https://api.groq.com/openai/v1/chat/completions",
		"grok":        "https://api.x.ai/v1/chat/completions",
		"openrouter":  "https://openrouter.ai/api/v1/chat/completions",
		"deepseek":    "https://api.deepseek.com/chat/completions",
		"qwen":        "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions",
		"ernie":       "https://qianfan.baidubce.com/v2/chat/completions",
		"doubao":      "https://ark.cn-beijing.volces.com/api/v3/chat/completions",
		"modelark":    "https://ark.cn-beijing.volces.com/api/v3/chat/completions",
		"kimi":        "https://api.moonshot.cn/v1/chat/completions",
		"deepl":       "https://api-free.deepl.com/v2/translate",
		"claude":      "https://api.anthropic.com",
		"gemini":      "https://generativelanguage.googleapis.com",
	}[id]
}

func addNativeTranslate(id, name string) {
	addDefinition(domain.ProviderDefinition{
		ID: id, Name: name, Category: "translate", Transport: "native", ModelMode: "none",
	})
}

func addHTTPTranslateLikeOCR(id, name string) {
	addDefinition(domain.ProviderDefinition{
		ID: id, Name: name, Category: "ocr", Transport: "http", ModelMode: "none",
		Fields: []domain.ProviderField{
			{Key: "endpoint", Label: "接口地址", Kind: "text", Required: true},
			{Key: "app_id", Label: "App ID", Kind: "text", Required: true},
			{Key: "api_key", Label: "API Key", Kind: "password", Required: true, Secret: true},
		},
	})
}

func addDefinition(definition domain.ProviderDefinition) {
	definitions[definition.ID] = definition
}

func rawString(value string) json.RawMessage {
	data, _ := json.Marshal(value)
	return data
}
