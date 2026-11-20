package catalog

import (
	"fmt"
	"slices"

	"glint/internal/domain"
)

func ValidateService(service domain.ServiceInstance) error {
	definition, ok := Definition(service.ProviderID)
	if !ok {
		return fmt.Errorf("unknown provider: %s", service.ProviderID)
	}
	fields := make(map[domain.ProviderFieldKey]domain.ProviderField, len(definition.Fields))
	for _, field := range definition.Fields {
		fields[field.Key] = field
	}
	for key, value := range service.Options {
		field, ok := fields[key]
		if !ok {
			return fmt.Errorf("unsupported option: %s", key)
		}
		if field.Secret {
			return fmt.Errorf("secret option is not allowed in settings: %s", key)
		}
		if field.Required && value == "" {
			return fmt.Errorf("%s is required", field.Label)
		}
		if len(field.Choices) > 0 && !slices.Contains(field.Choices, value) {
			return fmt.Errorf("invalid value for %s: %s", field.Label, value)
		}
	}
	for _, field := range definition.Fields {
		if field.Secret || !field.Required {
			continue
		}
		if service.Options[field.Key] == "" {
			return fmt.Errorf("%s is required", field.Label)
		}
	}
	return nil
}
