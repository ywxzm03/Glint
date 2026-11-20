package settings

import (
	"encoding/json"
	"reflect"
	"testing"

	"glint/internal/domain"
)

func TestCloneConfigCopiesServicesAndOptions(t *testing.T) {
	source := DefaultConfig()
	source.Services = []domain.ServiceInstance{{
		ID:         "translate",
		ProviderID: "chat",
		Name:       "Original",
		Enabled:    true,
		Options: map[string]json.RawMessage{
			"endpoint": json.RawMessage(`"before"`),
		},
		SecretRef: "services/translate",
	}}

	clone := CloneConfig(source)
	if !reflect.DeepEqual(clone, source) {
		t.Fatalf("clone = %#v, want equivalent config", clone)
	}

	clone.Services[0].Name = "Changed"
	clone.Services[0].Options["endpoint"][1] = 'a'
	clone.Services = append(clone.Services, domain.ServiceInstance{ID: "extra"})

	if source.Services[0].Name != "Original" {
		t.Fatalf("source service name = %q", source.Services[0].Name)
	}
	if got := string(source.Services[0].Options["endpoint"]); got != `"before"` {
		t.Fatalf("source endpoint option = %s", got)
	}
	if len(source.Services) != 1 {
		t.Fatalf("source services length = %d", len(source.Services))
	}
}
