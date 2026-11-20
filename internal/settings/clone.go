package settings

import (
	"encoding/json"

	"glint/internal/domain"
)

func CloneConfig(source Config) Config {
	clone := source
	if source.Services == nil {
		return clone
	}

	clone.Services = make([]domain.ServiceInstance, len(source.Services))
	for index, service := range source.Services {
		clonedService := service
		if service.Options != nil {
			clonedService.Options = make(map[string]json.RawMessage, len(service.Options))
			for key, value := range service.Options {
				clonedService.Options[key] = append(json.RawMessage(nil), value...)
			}
		}
		clone.Services[index] = clonedService
	}
	return clone
}
