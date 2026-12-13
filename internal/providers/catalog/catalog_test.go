package catalog

import (
	"reflect"
	"testing"

	"glint/internal/domain"
)

func TestCatalogContainsInitialServiceSet(t *testing.T) {
	var ids []domain.ProviderID
	for _, definition := range All() {
		ids = append(ids, definition.ID)
	}
	want := []domain.ProviderID{
		domain.ProviderDeepL,
		domain.ProviderOpenAI,
		domain.ProviderSiliconFlow,
		domain.ProviderVolcengineOCR,
		domain.ProviderZhipu,
	}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("provider ids = %#v, want %#v", ids, want)
	}
}

func TestCatalogDescriptorsAreUsable(t *testing.T) {
	for _, definition := range All() {
		if definition.ID == "" || definition.Name == "" || definition.Category == "" {
			t.Errorf("incomplete definition: %+v", definition)
		}
	}
}

func TestInitialProviderDefinitionsExposeRequiredFields(t *testing.T) {
	tests := map[domain.ProviderID][]domain.ProviderFieldKey{
		domain.ProviderDeepL:         {domain.FieldAPIKey},
		domain.ProviderOpenAI:        {domain.FieldBaseURL, domain.FieldAPIKey, domain.FieldProtocol, domain.FieldModel},
		domain.ProviderSiliconFlow:   {domain.FieldAPIKey, domain.FieldModel},
		domain.ProviderZhipu:         {domain.FieldModel, domain.FieldAPIKey},
		domain.ProviderVolcengineOCR: {domain.FieldAccessKey, domain.FieldSecretKey, domain.FieldMode},
	}
	for id, want := range tests {
		definition, ok := Definition(id)
		if !ok {
			t.Fatalf("missing provider %q", id)
		}
		var got []domain.ProviderFieldKey
		for _, field := range definition.Fields {
			got = append(got, field.Key)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s fields = %#v, want %#v", id, got, want)
		}
	}
}

func TestInitialProviderDefinitionsOmitInfrastructureFields(t *testing.T) {
	for _, definition := range All() {
		for _, field := range definition.Fields {
			if field.Key == domain.ProviderFieldKey("endpoint") ||
				field.Key == domain.ProviderFieldKey("prompt") {
				t.Errorf("%s should not expose %q", definition.ID, field.Key)
			}
		}
	}
}

func TestZhipuDefaultsToGLM4Flash(t *testing.T) {
	definition, ok := Definition(domain.ProviderZhipu)
	if !ok {
		t.Fatal("missing Zhipu definition")
	}
	if got := fieldDefault(definition, domain.FieldModel); got != "glm-4-flash" {
		t.Fatalf("Zhipu model = %q, want %q", got, "glm-4-flash")
	}
}

func TestOpenAIDefaultsToOfficialBaseURL(t *testing.T) {
	definition, ok := Definition(domain.ProviderOpenAI)
	if !ok {
		t.Fatal("missing OpenAI definition")
	}
	if got := fieldDefault(definition, domain.FieldBaseURL); got != "https://api.openai.com/v1" {
		t.Fatalf("OpenAI base URL = %q", got)
	}
}

func TestOpenAIDefaultsToChatCompletions(t *testing.T) {
	definition, ok := Definition(domain.ProviderOpenAI)
	if !ok {
		t.Fatal("missing OpenAI definition")
	}
	if got := fieldDefault(definition, domain.FieldProtocol); got != domain.ProtocolCompletions {
		t.Fatalf("OpenAI protocol = %q, want %q", got, domain.ProtocolCompletions)
	}
}

func TestSiliconFlowKeepsItsEndpointInternalAndSupportsModelDiscovery(t *testing.T) {
	definition, ok := Definition(domain.ProviderSiliconFlow)
	if !ok {
		t.Fatal("missing SiliconFlow definition")
	}
	if definition.Name != "硅基流动" || definition.Category != domain.ProviderTranslation {
		t.Fatalf("SiliconFlow definition = %+v", definition)
	}
	for _, field := range definition.Fields {
		if field.Key == domain.FieldBaseURL || field.Key == domain.FieldProtocol {
			t.Fatalf("SiliconFlow should keep %q internal", field.Key)
		}
	}
	if !SupportsModelDiscovery(domain.ProviderSiliconFlow) {
		t.Fatal("SiliconFlow should support model discovery")
	}
	if SupportsModelDiscovery(domain.ProviderDeepL) {
		t.Fatal("DeepL should not support model discovery")
	}
}

func fieldDefault(definition domain.ProviderDefinition, key domain.ProviderFieldKey) string {
	for _, field := range definition.Fields {
		if field.Key != key {
			continue
		}
		return field.Default
	}
	return ""
}
