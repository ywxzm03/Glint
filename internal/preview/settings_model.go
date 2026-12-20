package preview

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"glint/internal/domain"
	"glint/internal/providers/catalog"
	"glint/internal/settings"

	"github.com/egoist/mygo/ui"
)

func cloneService(source domain.ServiceInstance) domain.ServiceInstance {
	clone := source
	clone.Options = make(domain.ServiceOptions, len(source.Options))
	for key, value := range source.Options {
		clone.Options[key] = value
	}
	return clone
}

func serviceWithSupportedOptions(
	service domain.ServiceInstance,
	definition domain.ProviderDefinition,
) domain.ServiceInstance {
	supported := make(domain.ServiceOptions, len(definition.Fields))
	for _, field := range definition.Fields {
		if field.Secret {
			continue
		}
		if value, ok := service.Options[field.Key]; ok {
			supported[field.Key] = value
		}
	}
	service.Options = supported
	return service
}

func (m *Model) servicesByCategory(category domain.ProviderCategory) []domain.ServiceInstance {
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
		if ok && definition.Category == domain.ProviderTranslation && service.Enabled {
			services = append(services, service)
		}
	}
	return services
}

func (m *Model) beginService(service domain.ServiceInstance) {
	defer m.serviceView.Update(nextRevision)
	defer m.serviceStatus.Update(nextRevision)
	definition, _ := catalog.Definition(service.ProviderID)
	service = serviceWithSupportedOptions(service, definition)
	m.addingService.Set(false)
	m.confirmDelete.Set(false)
	m.confirmDiscard.Set(false)
	m.pendingDiscardAction = nil
	draft := cloneService(service)
	m.ServiceDraft = &draft
	m.serviceBaseline = cloneService(service)
	m.secretBaseline = domain.CredentialValues{}
	m.servicePersisted = m.hasService(service.ID)
	m.ServiceOptions = domain.ServiceOptions{}
	m.SecretValues = domain.CredentialValues{}
	m.SecretVisible = map[domain.ProviderFieldKey]bool{}
	m.SecretChanged = map[domain.ProviderFieldKey]bool{}
	m.serviceInputScrolls = make(map[domain.ProviderFieldKey]*ui.ScrollState)
	m.serviceModelOpen.Set(false)
	m.serviceModelHighlight.Set("")
	m.serviceModelListScroll = ui.NewScrollState()
	m.serviceModelFiltering = false
	m.serviceModelSuppressOpen = false
	m.invalidateServiceSecrets()
	m.invalidateServiceValidation()
	m.invalidateServiceModels()
	for _, field := range definition.Fields {
		if field.Secret {
			continue
		}
		m.ServiceOptions[field.Key] = service.Options[field.Key]
	}
	m.SettingsNotice = ""
	m.ServiceSaved = false
	if service.SecretRef == "" || m.SettingsCommands.LoadSecrets == nil {
		return
	}
	token := m.nextServiceSecretsToken()
	m.ServiceSecretsLoading = true
	m.SettingsCommands.LoadSecrets(service, token)
}

func (m *Model) FinishServiceSecrets(
	token int,
	values domain.CredentialValues,
	err error,
) {
	if token != m.serviceSecretsToken || m.ServiceDraft == nil {
		return
	}
	defer m.serviceView.Update(nextRevision)
	defer m.serviceStatus.Update(nextRevision)
	m.ServiceSecretsLoading = false
	if err != nil {
		m.ServiceDraft.SecretRef = ""
		m.SettingsNotice = m.messages().SecretsReadFailed
		return
	}
	definition, ok := catalog.Definition(m.ServiceDraft.ProviderID)
	if !ok {
		m.ServiceDraft.SecretRef = ""
		m.SettingsNotice = m.messages().UnknownService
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
		m.SettingsNotice = m.messages().SecretsIncomplete
	}
	m.secretBaseline = cloneCredentialValues(m.SecretValues)
}

func (m *Model) nextServiceSecretsToken() int {
	m.serviceSecretsToken++
	return m.serviceSecretsToken
}

func (m *Model) invalidateServiceSecrets() {
	m.nextServiceSecretsToken()
	m.ServiceSecretsLoading = false
}

func hasRequiredSecrets(definition domain.ProviderDefinition, values domain.CredentialValues) bool {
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
		Options:    domain.ServiceOptions{},
	}
	for _, field := range def.Fields {
		if field.Secret || field.Default == "" {
			continue
		}
		service.Options[field.Key] = field.Default
	}
	m.beginService(service)
}

func (m *Model) saveService() {
	defer m.serviceStatus.Update(nextRevision)
	if !m.validateServiceModelForSave() {
		return
	}
	m.persistServiceAndNotice()
}

func (m *Model) persistServiceAndNotice() {
	if err := m.persistService(); err != nil {
		m.SettingsNotice = err.Error()
		m.ServiceSaved = false
		return
	}
	m.SettingsNotice = ""
	m.ServiceSaved = true
	if !m.ServiceValidationOK {
		m.invalidateServiceValidation()
		m.ServiceSaved = true
	}
}

func (m *Model) validateServiceModelForSave() bool {
	if m.ServiceDraft == nil || !catalog.SupportsModelDiscovery(m.ServiceDraft.ProviderID) {
		return true
	}
	if !m.ServiceModelsLoaded {
		m.beginServiceModelsFetch(true)
		return false
	}
	model := strings.TrimSpace(m.ServiceOptions[domain.FieldModel])
	if !slices.Contains(m.ServiceModels, model) {
		m.ServiceModelError = m.messages().ModelNotFound
		return false
	}
	m.ServiceModelError = ""
	return true
}

func (m *Model) persistService() error {
	if m.ServiceDraft == nil {
		return nil
	}
	if m.SettingsCommands.SaveService == nil {
		return errors.New(m.messages().ServiceSaveUnavail)
	}
	service, err := m.serviceFromEditor()
	if err != nil {
		return err
	}
	saved, err := m.SettingsCommands.SaveService(service, m.secretUpdates())
	if err != nil {
		return err
	}
	m.SetConfig(saved)
	m.keepServiceEditorAfterSave(saved, service.ID)
	return nil
}

func (m *Model) currentServiceDisplayName() string {
	if m.ServiceDraft == nil {
		return ""
	}
	definition, ok := catalog.Definition(m.ServiceDraft.ProviderID)
	name := m.ServiceDraft.Name
	if ok && (name == "" || name == definition.Name) {
		return m.messages().ProviderName(string(definition.ID), definition.Name)
	}
	return name
}

func (m *Model) requestServiceSwitch(service domain.ServiceInstance) {
	if m.ServiceDraft != nil && m.ServiceDraft.ID == service.ID {
		return
	}
	if m.serviceDirty() {
		m.pendingDiscardAction = func() { m.beginService(service) }
		m.confirmDiscard.Set(true)
		return
	}
	m.beginService(service)
}

func (m *Model) requestAddService() {
	open := func() {
		m.addingService.Set(true)
		m.SettingsNotice = ""
		m.serviceStatus.Update(nextRevision)
	}
	if m.serviceDirty() {
		m.pendingDiscardAction = open
		m.confirmDiscard.Set(true)
		return
	}
	open()
}

func (m *Model) confirmDiscardService() {
	action := m.pendingDiscardAction
	m.pendingDiscardAction = nil
	m.confirmDiscard.Set(false)
	if action != nil {
		action()
	}
}

func (m *Model) cancelDiscardService() {
	m.pendingDiscardAction = nil
	m.confirmDiscard.Set(false)
}

func (m *Model) requestDeleteService() {
	if m.ServiceDraft == nil {
		return
	}
	if !m.servicePersisted {
		m.deleteService()
		return
	}
	m.confirmDelete.Set(true)
}

func (m *Model) confirmDeleteService() {
	m.confirmDelete.Set(false)
	m.deleteService()
}

func (m *Model) deleteService() {
	defer m.serviceStatus.Update(nextRevision)
	if m.ServiceDraft == nil {
		return
	}
	id := m.ServiceDraft.ID
	if !m.servicePersisted {
		m.closeServiceEditor()
		m.ensureServiceSelection()
		return
	}
	if m.SettingsCommands.DeleteService == nil {
		m.SettingsNotice = m.messages().ServiceDeleteUnavail
		return
	}
	saved, err := m.SettingsCommands.DeleteService(id)
	if err != nil {
		m.SettingsNotice = err.Error()
		return
	}
	m.SetConfig(saved)
	m.closeServiceEditor()
	m.ensureServiceSelection()
}

func (m *Model) setServiceEnabled(id string, enabled bool) {
	defer m.serviceStatus.Update(nextRevision)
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
	if m.SettingsCommands.SaveService == nil {
		m.SettingsNotice = m.messages().ServiceSaveUnavail
		return
	}
	saved, err := m.SettingsCommands.SaveService(service, nil)
	if err != nil {
		m.SettingsNotice = err.Error()
		return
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
	defer m.serviceView.Update(nextRevision)
	defer m.serviceStatus.Update(nextRevision)
	m.addingService.Set(false)
	m.confirmDelete.Set(false)
	m.confirmDiscard.Set(false)
	m.pendingDiscardAction = nil
	m.ServiceDraft = nil
	m.ServiceOptions = nil
	m.SecretValues = nil
	m.SecretVisible = nil
	m.SecretChanged = nil
	m.secretBaseline = nil
	m.invalidateServiceSecrets()
	m.invalidateServiceModels()
	m.SettingsNotice = ""
	m.ServiceSaved = false
	m.invalidateServiceValidation()
}

func (m *Model) serviceFromEditor() (domain.ServiceInstance, error) {
	definition, ok := catalog.Definition(m.ServiceDraft.ProviderID)
	if !ok {
		return domain.ServiceInstance{}, errors.New(m.messages().UnknownService)
	}
	service := cloneService(*m.ServiceDraft)
	service.Options = make(domain.ServiceOptions, len(definition.Fields))
	for _, field := range definition.Fields {
		if field.Secret {
			continue
		}
		value, exists := m.ServiceOptions[field.Key]
		if !exists || value == "" {
			continue
		}
		service.Options[field.Key] = value
	}
	return service, nil
}

func (m *Model) secretUpdates() domain.CredentialValues {
	changed := false
	for _, value := range m.SecretChanged {
		changed = changed || value
	}
	if !changed {
		return nil
	}
	values := make(domain.CredentialValues, len(m.SecretValues))
	for key, value := range m.SecretValues {
		values[key] = value
	}
	return values
}

func (m *Model) keepServiceEditorAfterSave(saved settings.Config, serviceID string) {
	defer m.serviceView.Update(nextRevision)
	defer m.serviceStatus.Update(nextRevision)
	m.SetConfig(saved)
	for _, service := range saved.Services {
		if service.ID != serviceID {
			continue
		}
		definition, _ := catalog.Definition(service.ProviderID)
		service = serviceWithSupportedOptions(service, definition)
		draft := cloneService(service)
		m.ServiceDraft = &draft
		m.serviceBaseline = cloneService(service)
		break
	}
	m.secretBaseline = cloneCredentialValues(m.SecretValues)
	m.servicePersisted = true
	m.SecretChanged = map[domain.ProviderFieldKey]bool{}
	m.SettingsNotice = ""
	m.ServiceModelError = ""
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
	return !maps.Equal(m.SecretValues, m.secretBaseline)
}

func (m *Model) storedCredentialUnavailable() bool {
	if !m.servicePersisted || m.ServiceDraft == nil ||
		m.serviceBaseline.SecretRef == "" || m.ServiceDraft.SecretRef != "" {
		return false
	}
	definition, ok := catalog.Definition(m.ServiceDraft.ProviderID)
	return ok && !hasRequiredSecrets(definition, m.SecretValues)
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
	return left.Equal(right)
}

func cloneCredentialValues(source domain.CredentialValues) domain.CredentialValues {
	if source == nil {
		return nil
	}
	clone := make(domain.CredentialValues, len(source))
	for key, value := range source {
		clone[key] = value
	}
	return clone
}

func (m *Model) beginServiceValidation() {
	defer m.serviceStatus.Update(nextRevision)
	if m.ServiceDraft == nil || m.ServiceSecretsLoading || m.storedCredentialUnavailable() {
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
	if m.SettingsCommands.ValidateService == nil {
		m.finishServiceValidationWithToken(token, errors.New(m.messages().ServiceValidateUnavail))
		return
	}
	secrets := make(domain.CredentialValues, len(m.SecretValues))
	for key, value := range m.SecretValues {
		secrets[key] = value
	}
	m.SettingsCommands.ValidateService(service, secrets, token)
}

func (m *Model) FinishServiceValidation(token int, err error) {
	m.finishServiceValidationWithToken(token, err)
}

func (m *Model) finishServiceValidationWithToken(token int, err error) {
	defer m.serviceStatus.Update(nextRevision)
	if token != m.serviceValidationToken {
		return
	}
	m.ServiceValidating = false
	if err != nil {
		m.ServiceValidationOK = false
		m.ServiceValidationMessage = m.serviceValidationError(err)
		return
	}
	m.ServiceValidationOK = true
	m.ServiceValidationMessage = m.messages().ValidationPassed
}

func (m *Model) nextServiceValidationToken() int {
	m.serviceValidationToken++
	return m.serviceValidationToken
}

func (m *Model) invalidateServiceValidation() {
	defer m.serviceStatus.Update(nextRevision)
	m.nextServiceValidationToken()
	m.ServiceSaved = false
	m.ServiceValidating = false
	m.ServiceValidationMessage = ""
	m.ServiceValidationOK = false
}

func (m *Model) beginServiceModelsFetch(saveAfter bool) bool {
	defer m.serviceStatus.Update(nextRevision)
	if m.ServiceDraft == nil || !catalog.SupportsModelDiscovery(m.ServiceDraft.ProviderID) {
		return false
	}
	if m.ServiceModelsLoading {
		m.pendingModelSave = m.pendingModelSave || saveAfter
		return true
	}
	service, err := m.serviceFromEditor()
	if err != nil {
		m.SettingsNotice = err.Error()
		m.ServiceModelsFetchFailed = true
		return false
	}
	if strings.TrimSpace(m.SecretValues[domain.FieldAPIKey]) == "" {
		m.SettingsNotice = m.messages().APIKeyRequired
		m.ServiceModelsFetchFailed = true
		return false
	}
	if m.SettingsCommands.FetchModels == nil {
		m.SettingsNotice = m.messages().FetchModelsUnavail
		m.ServiceModelsFetchFailed = true
		return false
	}
	token := m.nextServiceModelsToken()
	m.ServiceModels = nil
	m.ServiceModelsLoaded = false
	m.ServiceModelsFetchFailed = false
	m.ServiceModelsLoading = true
	m.ServiceModelError = ""
	m.SettingsNotice = ""
	m.pendingModelSave = saveAfter
	secrets := cloneCredentialValues(m.SecretValues)
	m.SettingsCommands.FetchModels(service, secrets, token)
	return true
}

func (m *Model) FinishServiceModels(token int, models []string, err error) {
	defer m.serviceStatus.Update(nextRevision)
	if token != m.serviceModelsToken || m.ServiceDraft == nil ||
		!catalog.SupportsModelDiscovery(m.ServiceDraft.ProviderID) {
		return
	}
	m.ServiceModelsLoading = false
	saveAfter := m.pendingModelSave
	m.pendingModelSave = false
	if err != nil {
		m.ServiceModels = nil
		m.ServiceModelsLoaded = false
		m.ServiceModelsFetchFailed = true
		m.SettingsNotice = m.serviceValidationError(err)
		return
	}
	m.ServiceModels = slices.Clone(models)
	m.ServiceModelsLoaded = true
	m.ServiceModelsFetchFailed = false
	m.SettingsNotice = ""
	m.ServiceModelError = ""
	if !saveAfter {
		return
	}
	if !slices.Contains(m.ServiceModels, strings.TrimSpace(m.ServiceOptions[domain.FieldModel])) {
		m.ServiceModelError = m.messages().ModelNotFound
		return
	}
	m.persistServiceAndNotice()
}

func (m *Model) nextServiceModelsToken() int {
	m.serviceModelsToken++
	return m.serviceModelsToken
}

func (m *Model) invalidateServiceModels() {
	m.nextServiceModelsToken()
	m.ServiceModels = nil
	m.ServiceModelsLoading = false
	m.ServiceModelsLoaded = false
	m.ServiceModelsFetchFailed = false
	m.ServiceModelError = ""
	m.pendingModelSave = false
}

func (m *Model) serviceValidationError(err error) string {
	var failureErr *domain.FailureError
	switch {
	case errors.As(err, &failureErr):
		return failureErr.Failure.Message
	case errors.Is(err, context.DeadlineExceeded):
		return m.messages().ValidationTimedOut
	default:
		return err.Error()
	}
}

func (m *Model) savePreferences() {
	defer m.serviceStatus.Update(nextRevision)
	if m.SettingsCommands.SavePreferences == nil {
		m.SetConfig(m.persistedConfig)
		m.SettingsNotice = m.messages().PrefsSaveUnavail
		return
	}
	saved, err := m.SettingsCommands.SavePreferences(settings.CloneConfig(m.Config))
	if err != nil {
		m.SetConfig(m.persistedConfig)
		m.SettingsNotice = err.Error()
		return
	}
	m.SetConfig(saved)
	m.SettingsNotice = ""
}

func (m *Model) setAutomaticChecks(on bool) {
	m.UpdateState.AutomaticChecks = on
	m.updateView.Update(nextRevision)
	if m.SettingsCommands.SetAutomaticChecks != nil {
		m.SettingsCommands.SetAutomaticChecks(on)
	}
}

func (m *Model) setAutomaticDownloads(on bool) {
	m.UpdateState.AutomaticDownloads = on
	m.updateView.Update(nextRevision)
	if m.SettingsCommands.SetAutomaticDownloads != nil {
		m.SettingsCommands.SetAutomaticDownloads(on)
	}
}

func (m *Model) checkForUpdates() {
	if m.SettingsCommands.CheckForUpdates != nil {
		m.SettingsCommands.CheckForUpdates()
	}
}

func (m *Model) relaunchForUpdate() {
	if m.SettingsCommands.RelaunchForUpdate != nil {
		m.SettingsCommands.RelaunchForUpdate()
	}
}

func (m *Model) nextServiceID(providerID domain.ProviderID) string {
	base := string(providerID)
	used := map[string]bool{}
	for _, service := range m.Config.Services {
		used[service.ID] = true
	}
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		id := base + "-" + strconv.Itoa(i)
		if !used[id] {
			return id
		}
	}
}
