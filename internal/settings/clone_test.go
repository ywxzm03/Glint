package settings

import (
	"reflect"
	"testing"

	"glint/internal/domain"
)

func TestCloneConfigCopiesServicesAndOptions(t *testing.T) {
	source := DefaultConfig()
	source.Services = []domain.ServiceInstance{{
		ID:         "translate",
		ProviderID: domain.ProviderZhipu,
		Name:       "Original",
		Enabled:    true,
		Options: domain.ServiceOptions{
			domain.FieldModel: "before",
		},
		SecretRef: "services/translate",
	}}

	clone := CloneConfig(source)
	if !reflect.DeepEqual(clone, source) {
		t.Fatalf("clone = %#v, want equivalent config", clone)
	}

	clone.Services[0].Name = "Changed"
	clone.Services[0].Options[domain.FieldModel] = "after"
	clone.Services = append(clone.Services, domain.ServiceInstance{ID: "extra"})

	if source.Services[0].Name != "Original" {
		t.Fatalf("source service name = %q", source.Services[0].Name)
	}
	if got := source.Services[0].Options[domain.FieldModel]; got != "before" {
		t.Fatalf("source endpoint option = %s", got)
	}
	if len(source.Services) != 1 {
		t.Fatalf("source services length = %d", len(source.Services))
	}
}
