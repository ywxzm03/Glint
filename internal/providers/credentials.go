package providers

import (
	"strings"

	"glint/internal/domain"
)

func Credential(
	credentials domain.CredentialValues,
	key domain.ProviderFieldKey,
	label string,
) (string, error) {
	value := strings.TrimSpace(credentials[key])
	if value == "" {
		return "", domain.NewFailureError("credential_unavailable", label+" 需要重新输入", false)
	}
	return value, nil
}

func RequiredCredentialsPresent(
	fields []domain.ProviderField,
	credentials domain.CredentialValues,
) bool {
	for _, field := range fields {
		if field.Secret && field.Required && strings.TrimSpace(credentials[field.Key]) == "" {
			return false
		}
	}
	return true
}
