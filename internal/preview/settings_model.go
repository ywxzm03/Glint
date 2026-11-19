package preview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"glint/internal/domain"
	"glint/internal/providers"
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

func serviceWithSupportedOptions(
	service domain.ServiceInstance,
	definition domain.ProviderDefinition,
) domain.ServiceInstance {
	supported := make(map[string]json.RawMessage, len(definition.Fields))
	for _, field := range definition.Fields {
		if field.Secret {
			continue
		}
		if value, ok := service.Options[field.Key]; ok {
			supported[field.Key] = append(json.RawMessage(nil), value...)
		}
	}
	service.Options = supported
	return service
}

func (m *Model) servicesByCategory(category string) []domain.ServiceInstance {
	var services []domain.ServiceInstance
	for _, service := range m.Config.Services {
		definition, ok := catalog.Definition(service.ProviderID)
		if ok && definition.Category == category {
			services = append(services, service)
		}
	}
	return services
}

func (m *Model) ensureServiceSelection() {
	if m.ServiceDraft != nil {
		return
	}
	for _, service := range m.Config.Services {
		m.beginService(service)
		return
	}
}

func (m *Model) enabledTranslationServices() []domain.ServiceInstance {
	var services []domain.ServiceInstance
	for _, service := range m.Config.Services {
		definition, ok := catalog.Definition(service.ProviderID)
		if ok && definition.Category == "translate" && service.Enabled {
			services = append(services, service)
		}
	}
	return services
}

func (m *Model) beginService(service domain.ServiceInstance) {
	definition, _ := catalog.Definition(service.ProviderID)
	service = serviceWithSupportedOptions(service, definition)
	m.addingService = false
	m.ServiceDraft = ptr(cloneService(service))
	m.serviceBaseline = cloneService(service)
	m.secretBaseline = map[string]string{}
	m.servicePersisted = m.hasService(service.ID)
	m.ServiceOptions = map[string]string{}
	m.SecretValues = map[string]string{}
	m.SecretVisible = map[string]bool{}
	m.SecretChanged = map[string]bool{}
	m.invalidateServiceValidation()
	for _, field := range definition.Fields {
		if field.Secret {
			continue
		}
		m.ServiceOptions[field.Key] = optionText(service.Options[field.Key])
	}
	m.SettingsNotice = ""
	if service.SecretRef == "" || m.OnLoadServiceSecrets == nil {
		return
	}
	values, err := m.OnLoadServiceSecrets(service)
	if err != nil {
		m.ServiceDraft.SecretRef = ""
		m.SettingsNotice = "无法读取服务密钥，请重新输入"
		return
	}
	for _, field := range definition.Fields {
		if !field.Secret {
			continue
		}
		if value := values[field.Key]; value != "" {
			m.SecretValues[field.Key] = value
		}
	}
	if !hasRequiredSecrets(definition, m.SecretValues) {
		m.ServiceDraft.SecretRef = ""
		m.SettingsNotice = "无法读取完整服务密钥，请重新输入"
	}
	m.secretBaseline = cloneStringMap(m.SecretValues)
}

func hasRequiredSecrets(definition domain.ProviderDefinition, values map[string]string) bool {
	for _, field := range definition.Fields {
		if field.Secret && field.Required && values[field.Key] == "" {
			return false
		}
	}
	return true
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
	if err := m.persistService(); err != nil {
		m.SettingsNotice = err.Error()
		return
	}
	m.SettingsNotice = ""
	m.invalidateServiceValidation()
}

func (m *Model) persistService() error {
	if m.ServiceDraft == nil {
		return nil
	}
	service, err := m.serviceFromEditor()
	if err != nil {
		return err
	}
	if m.OnSaveService != nil {
		saved, err := m.OnSaveService(service, m.secretUpdates())
		if err != nil {
			return err
		}
		m.SetConfig(saved)
		m.keepServiceEditorAfterSave(saved, service.ID)
		return nil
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
	m.keepServiceEditorAfterSave(m.Config, service.ID)
	return nil
}

func (m *Model) deleteService() {
	if m.ServiceDraft == nil {
		return
	}
	id := m.ServiceDraft.ID
	if !m.servicePersisted {
		m.closeServiceEditor()
		m.ensureServiceSelection()
		return
	}
	if m.OnDeleteService != nil {
		saved, err := m.OnDeleteService(id)
		if err != nil {
			m.SettingsNotice = err.Error()
			return
		}
		m.SetConfig(saved)
		m.closeServiceEditor()
		m.ensureServiceSelection()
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
	m.ensureServiceSelection()
}

func (m *Model) setServiceEnabled(id string, enabled bool) {
	index := -1
	for i, service := range m.Config.Services {
		if service.ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	service := cloneService(m.Config.Services[index])
	service.Enabled = enabled
	saved := cloneConfig(m.Config)
	saved.Services[index] = service
	if m.OnSaveService != nil {
		next, err := m.OnSaveService(service, nil)
		if err != nil {
			m.SettingsNotice = err.Error()
			return
		}
		saved = next
	}
	m.SetConfig(saved)
	if m.ServiceDraft != nil && m.ServiceDraft.ID == id {
		m.ServiceDraft.Enabled = enabled
		if m.servicePersisted {
			m.serviceBaseline.Enabled = enabled
		}
		m.invalidateServiceValidation()
	}
	m.SettingsNotice = ""
}

func (m *Model) closeServiceEditor() {
	m.addingService = false
	m.ServiceDraft = nil
	m.ServiceOptions = nil
	m.SecretValues = nil
	m.SecretVisible = nil
	m.SecretChanged = nil
	m.secretBaseline = nil
	m.SettingsNotice = ""
	m.invalidateServiceValidation()
}

func (m *Model) serviceFromEditor() (domain.ServiceInstance, error) {
	definition, ok := catalog.Definition(m.ServiceDraft.ProviderID)
	if !ok {
		return domain.ServiceInstance{}, errors.New("未知服务")
	}
	service := cloneService(*m.ServiceDraft)
	service.Options = make(map[string]json.RawMessage, len(definition.Fields))
	for _, field := range definition.Fields {
		if field.Secret {
			continue
		}
		value, exists := m.ServiceOptions[field.Key]
		if !exists || value == "" {
			continue
		}
		raw, err := optionRaw(field.Kind, value)
		if err != nil {
			return domain.ServiceInstance{}, fmt.Errorf("%s格式不正确", field.Label)
		}
		service.Options[field.Key] = raw
	}
	return service, nil
}

func (m *Model) secretUpdates() map[string]string {
	changed := false
	for _, value := range m.SecretChanged {
		changed = changed || value
	}
	if !changed {
		return nil
	}
	values := make(map[string]string, len(m.SecretValues))
	for key, value := range m.SecretValues {
		values[key] = value
	}
	return values
}

func (m *Model) keepServiceEditorAfterSave(saved settings.Config, serviceID string) {
	m.SetConfig(saved)
	for _, service := range saved.Services {
		if service.ID != serviceID {
			continue
		}
		definition, _ := catalog.Definition(service.ProviderID)
		service = serviceWithSupportedOptions(service, definition)
		m.ServiceDraft = ptr(cloneService(service))
		m.serviceBaseline = cloneService(service)
		break
	}
	m.secretBaseline = cloneStringMap(m.SecretValues)
	m.servicePersisted = true
	m.SecretChanged = map[string]bool{}
	m.SettingsNotice = ""
}

func (m *Model) serviceDirty() bool {
	if m.ServiceDraft == nil {
		return false
	}
	if !m.servicePersisted {
		return true
	}
	current, err := m.serviceFromEditor()
	if err != nil || !sameService(current, m.serviceBaseline) {
		return true
	}
	return !sameStringMap(m.SecretValues, m.secretBaseline)
}

func (m *Model) hasService(id string) bool {
	for _, service := range m.Config.Services {
		if service.ID == id {
			return true
		}
	}
	return false
}

func sameService(left, right domain.ServiceInstance) bool {
	if left.ID != right.ID ||
		left.ProviderID != right.ProviderID ||
		left.Name != right.Name ||
		left.Enabled != right.Enabled ||
		left.SecretRef != right.SecretRef ||
		len(left.Options) != len(right.Options) {
		return false
	}
	for key, leftValue := range left.Options {
		rightValue, ok := right.Options[key]
		if !ok || !bytes.Equal(leftValue, rightValue) {
			return false
		}
	}
	return true
}

func sameStringMap(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, leftValue := range left {
		if right[key] != leftValue {
			return false
		}
	}
	return true
}

func cloneStringMap(source map[string]string) map[string]string {
	if source == nil {
		return nil
	}
	clone := make(map[string]string, len(source))
	for key, value := range source {
		clone[key] = value
	}
	return clone
}

func (m *Model) beginServiceValidation() {
	if m.ServiceDraft == nil {
		return
	}
	service, err := m.serviceFromEditor()
	if err != nil {
		m.finishServiceValidationWithToken(m.nextServiceValidationToken(), err)
		return
	}
	token := m.nextServiceValidationToken()
	m.ServiceValidating = true
	m.ServiceValidationMessage = ""
	m.ServiceValidationOK = false
	if m.OnValidateService == nil {
		m.finishServiceValidationWithToken(token, errors.New("服务验证不可用"))
		return
	}
	secrets := make(map[string]string, len(m.SecretValues))
	for key, value := range m.SecretValues {
		secrets[key] = value
	}
	m.OnValidateService(service, secrets, token)
}

func (m *Model) FinishServiceValidation(token int, err error) {
	m.finishServiceValidationWithToken(token, err)
}

func (m *Model) finishServiceValidationWithToken(token int, err error) {
	if token != m.serviceValidationToken {
		return
	}
	m.ServiceValidating = false
	if err != nil {
		m.ServiceValidationOK = false
		m.ServiceValidationMessage = serviceValidationError(err)
		return
	}
	m.ServiceValidationOK = true
	m.ServiceValidationMessage = "验证通过"
}

func (m *Model) nextServiceValidationToken() int {
	m.serviceValidationToken++
	return m.serviceValidationToken
}

func (m *Model) invalidateServiceValidation() {
	m.nextServiceValidationToken()
	m.ServiceValidating = false
	m.ServiceValidationMessage = ""
	m.ServiceValidationOK = false
}

func serviceValidationError(err error) string {
	var providerErr *providers.Error
	switch {
	case errors.As(err, &providerErr):
		return providerErr.Failure.Message
	case errors.Is(err, context.DeadlineExceeded):
		return "验证超时"
	default:
		return err.Error()
	}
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
