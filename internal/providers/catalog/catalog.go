package catalog

import (
	"slices"

	"glint/internal/domain"
)

var definitions = map[domain.ProviderID]domain.ProviderDefinition{
	domain.ProviderDeepL: {
		ID: domain.ProviderDeepL, Name: "DeepL", Category: domain.ProviderTranslation,
		Fields: []domain.ProviderField{
			{Key: domain.FieldAPIKey, Label: "API Key", Kind: domain.ProviderFieldPassword, Required: true, Secret: true},
		},
	},
	domain.ProviderOpenAI: {
		ID: domain.ProviderOpenAI, Name: "OpenAI", Category: domain.ProviderTranslation,
		Fields: []domain.ProviderField{
			{
				Key: domain.FieldBaseURL, Label: "Base URL", Kind: domain.ProviderFieldText, Required: true,
				Default: "https://api.openai.com/v1",
			},
			{Key: domain.FieldAPIKey, Label: "API Key", Kind: domain.ProviderFieldPassword, Required: true, Secret: true},
			{
				Key: domain.FieldProtocol, Label: "协议", Kind: domain.ProviderFieldSelect, Required: true,
				Default: domain.ProtocolCompletions,
				Choices: []string{domain.ProtocolCompletions, domain.ProtocolResponses},
			},
			{Key: domain.FieldModel, Label: "模型", Kind: domain.ProviderFieldText, Required: true},
		},
	},
	domain.ProviderSiliconFlow: {
		ID: domain.ProviderSiliconFlow, Name: "硅基流动", Category: domain.ProviderTranslation,
		Fields: []domain.ProviderField{
			{Key: domain.FieldAPIKey, Label: "API Key", Kind: domain.ProviderFieldPassword, Required: true, Secret: true},
			{Key: domain.FieldModel, Label: "模型", Kind: domain.ProviderFieldText, Required: true},
		},
	},
	domain.ProviderZhipu: {
		ID: domain.ProviderZhipu, Name: "智谱翻译", Category: domain.ProviderTranslation,
		Fields: []domain.ProviderField{
			{
				Key: domain.FieldModel, Label: "模型", Kind: domain.ProviderFieldText, Required: true,
				Default: "glm-4-flash",
			},
			{Key: domain.FieldAPIKey, Label: "API Key", Kind: domain.ProviderFieldPassword, Required: true, Secret: true},
		},
	},
	domain.ProviderVolcengineOCR: {
		ID: domain.ProviderVolcengineOCR, Name: "火山 OCR", Category: domain.ProviderOCR,
		Fields: []domain.ProviderField{
			{Key: domain.FieldAccessKey, Label: "Access Key", Kind: domain.ProviderFieldPassword, Required: true, Secret: true},
			{Key: domain.FieldSecretKey, Label: "Secret Key", Kind: domain.ProviderFieldPassword, Required: true, Secret: true},
			{
				Key: domain.FieldMode, Label: "识别模式", Kind: domain.ProviderFieldSelect, Default: "text_block",
				Choices: []string{"default", "text_block"},
			},
		},
	},
}

func Definition(id domain.ProviderID) (domain.ProviderDefinition, bool) {
	definition, ok := definitions[id]
	return definition, ok
}

func All() []domain.ProviderDefinition {
	ids := make([]domain.ProviderID, 0, len(definitions))
	for id := range definitions {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	result := make([]domain.ProviderDefinition, 0, len(ids))
	for _, id := range ids {
		result = append(result, definitions[id])
	}
	return result
}

func SupportsModelDiscovery(id domain.ProviderID) bool {
	switch id {
	case domain.ProviderOpenAI, domain.ProviderSiliconFlow:
		return true
	default:
		return false
	}
}
