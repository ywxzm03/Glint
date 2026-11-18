package preview

import (
	"encoding/json"
	"fmt"
	"strconv"

	"glint/internal/domain"
	"glint/internal/providers/catalog"
	"glint/internal/settings"
)

func cloneConfig(source settings.Config) settings.Config {
	clone := source
	clone.Services = make([]domain.ServiceInstance, len(source.Services))
	for i, service := range source.Services {
		clone.Services[i] = cloneService(service)
	}
	return clone
}

func cloneService(source domain.ServiceInstance) domain.ServiceInstance {
	clone := source
	clone.Options = make(map[string]json.RawMessage, len(source.Options))
	for key, value := range source.Options {
		clone.Options[key] = append(json.RawMessage(nil), value...)
	}
	return clone
}

func (m *Model) beginService(service domain.ServiceInstance) {
	m.AddingService = false
	m.ServiceEditing = true
	m.ServiceDraft = ptr(cloneService(service))
	m.ServiceOptions = map[string]string{}
	m.SecretValues = map[string]string{}
	definition, _ := catalog.Definition(service.ProviderID)
	for _, field := range definition.Fields {
		if field.Secret {
			continue
		}
		m.ServiceOptions[field.Key] = optionText(service.Options[field.Key])
	}
	m.SettingsNotice = ""
}

func (m *Model) beginNewService(def domain.ProviderDefinition) {
	service := domain.ServiceInstance{
		ID:         m.nextServiceID(def.ID),
		ProviderID: def.ID,
		Name:       def.Name,
		Enabled:    true,
		Options:    map[string]json.RawMessage{},
	}
	for _, field := range def.Fields {
		if field.Secret || len(field.Default) == 0 {
			continue
		}
		service.Options[field.Key] = append(json.RawMessage(nil), field.Default...)
	}
	m.beginService(service)
}

func (m *Model) saveService() {
	if m.ServiceDraft == nil {
		return
	}
	definition, ok := catalog.Definition(m.ServiceDraft.ProviderID)
	if !ok {
		m.SettingsNotice = "未知服务"
		return
	}
	service := cloneService(*m.ServiceDraft)
	for _, field := range definition.Fields {
		if field.Secret {
			continue
		}
		value, exists := m.ServiceOptions[field.Key]
		if !exists || value == "" {
			delete(service.Options, field.Key)
			continue
		}
		raw, err := optionRaw(field.Kind, value)
		if err != nil {
			m.SettingsNotice = fmt.Sprintf("%s格式不正确", field.Label)
			return
		}
		service.Options[field.Key] = raw
	}
	if m.OnSaveService != nil {
		saved, err := m.OnSaveService(service, m.SecretValues)
		if err != nil {
			m.SettingsNotice = err.Error()
			return
		}
		m.SetConfig(saved)
		m.closeServiceEditor()
		return
	}
	replaced := false
	for i := range m.Config.Services {
		if m.Config.Services[i].ID == service.ID {
			m.Config.Services[i] = service
			replaced = true
			break
		}
	}
	if !replaced {
		m.Config.Services = append(m.Config.Services, service)
	}
	m.closeServiceEditor()
}

func (m *Model) deleteService() {
	if m.ServiceDraft == nil {
		return
	}
	id := m.ServiceDraft.ID
	if m.OnDeleteService != nil {
		saved, err := m.OnDeleteService(id)
		if err != nil {
			m.SettingsNotice = err.Error()
			return
		}
		m.SetConfig(saved)
		m.closeServiceEditor()
		return
	}
	services := m.Config.Services[:0]
	for _, service := range m.Config.Services {
		if service.ID != id {
			services = append(services, service)
		}
	}
	m.Config.Services = services
	if m.Config.OCRServiceID == id {
		m.Config.OCRServiceID = ""
		for _, service := range services {
			definition, ok := catalog.Definition(service.ProviderID)
			if ok && definition.Category == "ocr" {
				m.Config.OCRServiceID = service.ID
				break
			}
		}
	}
	if m.Config.PreferredTranslationServiceID == id {
		m.Config.PreferredTranslationServiceID = ""
	}
	m.closeServiceEditor()
}

func (m *Model) closeServiceEditor() {
	m.ServiceEditing = false
	m.AddingService = false
	m.ServiceDraft = nil
	m.ServiceOptions = nil
	m.SecretValues = nil
	m.SettingsNotice = ""
}

func (m *Model) savePreferences() {
	if m.OnSavePreferences == nil {
		return
	}
	saved, err := m.OnSavePreferences(cloneConfig(m.Config))
	if err != nil {
		m.SettingsNotice = err.Error()
		return
	}
	m.SetConfig(saved)
	m.SettingsNotice = ""
}

func (m *Model) nextServiceID(providerID string) string {
	used := map[string]bool{}
	for _, service := range m.Config.Services {
		used[service.ID] = true
	}
	if !used[providerID] {
		return providerID
	}
	for i := 2; ; i++ {
		id := providerID + "-" + strconv.Itoa(i)
		if !used[id] {
			return id
		}
	}
}

func optionText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	return string(raw)
}

func optionRaw(kind, value string) (json.RawMessage, error) {
	switch kind {
	case "number":
		var number json.Number = json.Number(value)
		if _, err := number.Int64(); err != nil {
			return nil, err
		}
		return json.RawMessage(value), nil
	case "boolean":
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return nil, err
		}
		return json.Marshal(parsed)
	case "json":
		if !json.Valid([]byte(value)) {
			return nil, fmt.Errorf("invalid JSON")
		}
		return json.RawMessage(value), nil
	default:
		return json.Marshal(value)
	}
}

func ptr[T any](value T) *T {
	return &value
}
