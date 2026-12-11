package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"glint/internal/domain"
	"glint/internal/providers"
	"glint/internal/providers/httpclient"
)

type DeepLAdapter struct {
	client   *http.Client
	endpoint string
}

func NewDeepLAdapter(client *http.Client) *DeepLAdapter {
	return &DeepLAdapter{
		client:   httpclient.NoRedirect(client),
		endpoint: "https://api-free.deepl.com/v2/translate",
	}
}

func (a *DeepLAdapter) Translate(
	ctx context.Context,
	req domain.TranslateRequest,
	service domain.ServiceInstance,
	credentials domain.CredentialValues,
	_ EmitFunc,
) (domain.Translation, error) {
	apiKey, err := providers.Credential(credentials, domain.FieldAPIKey, "API Key")
	if err != nil {
		return domain.Translation{}, err
	}
	target := strings.ToUpper(req.Target)
	switch target {
	case "EN":
		target = "EN-US"
	case "PT":
		target = "PT-PT"
	}
	form := url.Values{"text": {req.Text}, "target_lang": {target}}
	switch source := strings.ToUpper(req.Source); source {
	case "ZH-HANS", "ZH-HANT":
		form.Set("source_lang", "ZH")
	case "", "AUTO":
	default:
		form.Set("source_lang", source)
	}
	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		a.endpoint,
		bytes.NewBufferString(form.Encode()),
	)
	if err != nil {
		return domain.Translation{}, fmt.Errorf("create DeepL request: %w", err)
	}
	httpReq.Header.Set("Authorization", "DeepL-Auth-Key "+apiKey)
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return domain.Translation{}, mapTransportError(err)
	}
	defer resp.Body.Close()
	if err := httpclient.StatusError(resp); err != nil {
		return domain.Translation{}, err
	}
	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONResponseBytes+1))
	if err != nil || len(rawResp) > maxJSONResponseBytes {
		return domain.Translation{}, domain.NewFailureError("invalid_response", "DeepL 返回了无法解析的结果", true)
	}
	var decoded struct {
		Translations []struct {
			DetectedSourceLanguage string `json:"detected_source_language"`
			Text                   string `json:"text"`
		} `json:"translations"`
	}
	if err := json.Unmarshal(rawResp, &decoded); err != nil {
		return domain.Translation{}, domain.NewFailureError("invalid_response", "DeepL 返回了无法解析的结果", true)
	}
	if len(decoded.Translations) == 0 || strings.TrimSpace(decoded.Translations[0].Text) == "" {
		return domain.Translation{}, domain.NewFailureError("empty_response", "DeepL 没有返回译文", true)
	}
	translation := decoded.Translations[0]
	if translation.DetectedSourceLanguage == "" {
		translation.DetectedSourceLanguage = req.Source
	}
	return domain.Translation{
		Text:   translation.Text,
		Source: strings.ToLower(translation.DetectedSourceLanguage),
		Target: req.Target,
		Format: "plain",
	}, nil
}

var _ Adapter = (*DeepLAdapter)(nil)
