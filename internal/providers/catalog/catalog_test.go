package catalog

import (
	"encoding/json"
	"reflect"
	"testing"

	"glint/internal/domain"
)

func TestCatalogContainsInitialServiceSet(t *testing.T) {
	var ids []string
	for _, definition := range All() {
		ids = append(ids, definition.ID)
	}
	want := []string{"deepl", "volcengine-ocr", "zhipu"}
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
	tests := map[string][]string{
		"deepl":          {"api_key"},
		"zhipu":          {"model", "api_key"},
		"volcengine-ocr": {"access_key", "secret_key", "mode"},
	}
	for id, want := range tests {
		definition, ok := Definition(id)
		if !ok {
			t.Fatalf("missing provider %q", id)
		}
		var got []string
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
			if field.Key == "endpoint" || field.Key == "prompt" {
				t.Errorf("%s should not expose %q", definition.ID, field.Key)
			}
		}
	}
}

func TestZhipuDefaultsToGLM4Flash(t *testing.T) {
	definition, ok := Definition("zhipu")
	if !ok {
		t.Fatal("missing Zhipu definition")
	}
	if got := fieldDefault(definition, "model"); got != "glm-4-flash" {
		t.Fatalf("Zhipu model = %q, want %q", got, "glm-4-flash")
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
