package translate

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"glint/internal/domain"
	"glint/internal/providers/httpclient"
)

const (
	youdaoTranslateReferer   = "https://fanyi.youdao.com"
	youdaoClient             = "fanyideskweb"
	youdaoProduct            = "webfanyi"
	youdaoAppVersion         = "1.0.0"
	youdaoVendor             = "web"
	youdaoPointParam         = "client,mysticTime,product"
	youdaoKeyFrom            = "fanyi.web"
	youdaoDefaultKey         = "asdjnjfenknafdfsdfsd"
	youdaoDictSignKey        = "Mk6hqtUp33DGGtoS63tTJbMUYjRrG1Lu"
	youdaoUserAgent   = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	youdaoCookie      = "OUTFOX_SEARCH_USER_ID=1796239350@10.110.96.157;"
	maxYoudaoWebPhrases = 3
)

type youdaoKeyData struct {
	SecretKey string `json:"secretKey"`
	AESKey    string `json:"aesKey"`
	AESIV     string `json:"aesIv"`
}

type youdaoKeyResponse struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Data youdaoKeyData `json:"data"`
}

type youdaoTranslateItem struct {
	Src string `json:"src"`
	Tgt string `json:"tgt"`
}

type youdaoTranslateResponse struct {
	Code            int                     `json:"code"`
	Type            string                  `json:"type"`
	TranslateResult [][]youdaoTranslateItem `json:"translateResult"`
}

type youdaoDictMode uint8

const (
	youdaoDictNone youdaoDictMode = iota
	youdaoDictEC
	youdaoDictCE
	youdaoDictEE
)

type youdaoDictResponse struct {
	EC *struct {
		Word *struct {
			USPhone string `json:"usphone"`
			UKPhone string `json:"ukphone"`
			Trs     []struct {
				Pos  string `json:"pos"`
				Tran string `json:"tran"`
			} `json:"trs"`
			Wfs []struct {
				Wf *struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"wf"`
			} `json:"wfs"`
		} `json:"word"`
	} `json:"ec"`
	CE *struct {
		Word *struct {
			Phone string `json:"phone"`
			Trs   []struct {
				Text string `json:"#text"`
				Tran string `json:"#tran"`
			} `json:"trs"`
		} `json:"word"`
	} `json:"ce"`
	EE *struct {
		Word *struct {
			Trs []struct {
				Pos string `json:"pos"`
				Tr  []struct {
					Tran string `json:"tran"`
				} `json:"tr"`
			} `json:"trs"`
		} `json:"word"`
	} `json:"ee"`
	WebTrans *struct {
		WebTranslation []struct {
			Key   string `json:"key"`
			Trans []struct {
				Value string `json:"value"`
			} `json:"trans"`
		} `json:"web-translation"`
	} `json:"web_trans"`
}

type YoudaoAdapter struct {
	client  *http.Client
	baseURL string
	now     func() time.Time

	keyMu  sync.Mutex
	cached *youdaoKeyData
}

func NewYoudaoAdapter(client *http.Client) *YoudaoAdapter {
	return &YoudaoAdapter{
		client:  httpclient.NoRedirect(client),
		baseURL: defaultYoudaoBaseURL,
		now:     time.Now,
	}
}

func (a *YoudaoAdapter) Translate(
	ctx context.Context,
	req domain.TranslateRequest,
	_ domain.ServiceInstance,
	_ domain.CredentialValues,
	_ EmitFunc,
) (domain.Translation, error) {
	fromCode, ok := youdaoLanguageCode(req.Source, true)
	if !ok {
		// Fall back to auto-detection when the OS detector emits an unsupported code for short words.
		fromCode = "auto"
	}
	toCode, ok := youdaoLanguageCode(req.Target, false)
	if !ok {
		return domain.Translation{}, domain.NewFailureError("unsupported_language", "有道翻译暂不支持该语言", false)
	}

	// Short ASCII words are frequently misclassified by OS detectors (e.g. "bus" -> "nl");
	// let Youdao detect the source language instead of forcing a misdetected Latin locale.
	webFrom := fromCode
	if isShortASCIIWordOrPhrase(req.Text) && isLatinYoudaoLanguage(fromCode) && fromCode != "en" {
		webFrom = "auto"
	}

	var (
		webText   string
		webType   string
		webErr    error
		dictEntry *domain.DictionaryEntry
		wg        sync.WaitGroup
	)

	// 1. Run web translation and optional dictionary lookup concurrently.
	wg.Add(1)
	go func() {
		defer wg.Done()
		webText, webType, webErr = a.webTranslate(ctx, req.Text, webFrom, toCode)
	}()

	if dictLang, mode := youdaoDictQuery(fromCode, toCode, req.Text); mode != youdaoDictNone {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dictEntry = a.queryDictionary(ctx, req.Text, dictLang, mode)
		}()
	}
	wg.Wait()

	// 2. Prefer structured dictionary entry for word lookups, falling back to web translation.
	text := formatDictionaryPlainText(dictEntry)
	if text == "" {
		dictEntry = nil
		if webErr != nil {
			return domain.Translation{}, webErr
		}
		text = webText
	}
	if strings.TrimSpace(text) == "" {
		return domain.Translation{}, domain.NewFailureError("empty_response", "有道翻译没有返回译文", true)
	}

	source := req.Source
	if source == "" || strings.EqualFold(source, "auto") {
		if detected := youdaoSourceFromType(webType); detected != "" {
			source = detected
		}
	}
	return domain.Translation{
		Text:       text,
		Source:     source,
		Target:     req.Target,
		Format:     "plain",
		Dictionary: dictEntry,
	}, nil
}

func (a *YoudaoAdapter) webTranslate(
	ctx context.Context,
	text string,
	fromCode string,
	toCode string,
) (string, string, error) {
	key, fromCache, err := a.loadKey(ctx, false)
	if err != nil {
		return "", "", err
	}
	translated, pairType, err := a.postWebTranslate(ctx, text, fromCode, toCode, key)
	if err != nil && fromCache && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		// Retry once with a fresh dynamic key when a cached key expires.
		key, _, keyErr := a.loadKey(ctx, true)
		if keyErr == nil {
			translated, pairType, err = a.postWebTranslate(ctx, text, fromCode, toCode, key)
		}
	}
	return translated, pairType, err
}

func (a *YoudaoAdapter) loadKey(ctx context.Context, forceRefresh bool) (youdaoKeyData, bool, error) {
	a.keyMu.Lock()
	if !forceRefresh && a.cached != nil {
		key := *a.cached
		a.keyMu.Unlock()
		return key, true, nil
	}
	a.keyMu.Unlock()

	key, err := a.fetchKey(ctx)
	if err != nil {
		return youdaoKeyData{}, false, err
	}
	a.keyMu.Lock()
	a.cached = &key
	a.keyMu.Unlock()
	return key, false, nil
}

func (a *YoudaoAdapter) fetchKey(ctx context.Context) (youdaoKeyData, error) {
	timestamp := strconv.FormatInt(a.now().UnixMilli(), 10)
	params := youdaoCommonParams(timestamp, "webfanyi-key-getter", youdaoSign(timestamp, youdaoDefaultKey))
	endpoint := strings.TrimRight(a.baseURL, "/") + "/webtranslate/key?" + params.Encode()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return youdaoKeyData{}, fmt.Errorf("create Youdao key request: %w", err)
	}
	applyYoudaoHeaders(httpReq)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return youdaoKeyData{}, mapTransportError(err)
	}
	defer resp.Body.Close()
	if err := httpclient.StatusError(resp); err != nil {
		return youdaoKeyData{}, err
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONResponseBytes+1))
	if err != nil || len(raw) > maxJSONResponseBytes {
		return youdaoKeyData{}, domain.NewFailureError("invalid_response", "有道翻译返回了无法解析的结果", true)
	}
	var decoded youdaoKeyResponse
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Code != 0 ||
		decoded.Data.SecretKey == "" || decoded.Data.AESKey == "" || decoded.Data.AESIV == "" {
		return youdaoKeyData{}, domain.NewFailureError("invalid_response", "有道翻译返回了无法解析的结果", true)
	}
	return decoded.Data, nil
}

func (a *YoudaoAdapter) postWebTranslate(
	ctx context.Context,
	text string,
	fromCode string,
	toCode string,
	key youdaoKeyData,
) (string, string, error) {
	timestamp := strconv.FormatInt(a.now().UnixMilli(), 10)
	form := youdaoCommonParams(timestamp, "webfanyi", youdaoSign(timestamp, key.SecretKey))
	form.Set("i", text)
	form.Set("from", fromCode)
	form.Set("to", toCode)
	form.Set("dictResult", "false")

	endpoint := strings.TrimRight(a.baseURL, "/") + "/webtranslate"
	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewBufferString(form.Encode()),
	)
	if err != nil {
		return "", "", fmt.Errorf("create Youdao translate request: %w", err)
	}
	applyYoudaoHeaders(httpReq)
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return "", "", mapTransportError(err)
	}
	defer resp.Body.Close()
	if err := httpclient.StatusError(resp); err != nil {
		return "", "", err
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONResponseBytes+1))
	if err != nil || len(raw) > maxJSONResponseBytes {
		return "", "", domain.NewFailureError("invalid_response", "有道翻译返回了无法解析的结果", true)
	}

	plaintext, err := decryptYoudaoAES(string(raw), key.AESKey, key.AESIV)
	if err != nil {
		return "", "", domain.NewFailureError("invalid_response", "有道翻译返回了无法解析的结果", true)
	}
	var decoded youdaoTranslateResponse
	if err := json.Unmarshal(plaintext, &decoded); err != nil || decoded.Code != 0 {
		return "", "", domain.NewFailureError("invalid_response", "有道翻译返回了无法解析的结果", true)
	}
	paragraphs := make([]string, 0, len(decoded.TranslateResult))
	for _, group := range decoded.TranslateResult {
		var line strings.Builder
		for _, item := range group {
			line.WriteString(item.Tgt)
		}
		paragraphs = append(paragraphs, line.String())
	}
	return strings.Join(paragraphs, "\n"), decoded.Type, nil
}

func (a *YoudaoAdapter) queryDictionary(
	ctx context.Context,
	text string,
	foreignLang string,
	mode youdaoDictMode,
) *domain.DictionaryEntry {
	ww := text + "webdict"
	timeMod := utf8.RuneCountInString(ww) % 10
	salt := md5Hex(ww)
	sign := md5Hex(fmt.Sprintf("web%s%d%s%s", text, timeMod, youdaoDictSignKey, salt))

	form := url.Values{
		"q":       {text},
		"le":      {foreignLang},
		"client":  {"web"},
		"t":       {strconv.Itoa(timeMod)},
		"sign":    {sign},
		"keyfrom": {"webdict"},
	}
	endpoint := strings.TrimRight(a.baseURL, "/") + "/jsonapi_s?doctype=json&jsonversion=4"
	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewBufferString(form.Encode()),
	)
	if err != nil {
		return nil
	}
	applyYoudaoHeaders(httpReq)
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONResponseBytes+1))
	if err != nil || len(raw) > maxJSONResponseBytes {
		return nil
	}
	var decoded youdaoDictResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil
	}
	return parseYoudaoDictionary(decoded, mode, text)
}

func parseYoudaoDictionary(
	resp youdaoDictResponse,
	mode youdaoDictMode,
	queryText string,
) *domain.DictionaryEntry {
	entry := &domain.DictionaryEntry{Word: strings.TrimSpace(queryText)}

	switch mode {
	case youdaoDictEC:
		if resp.EC == nil || resp.EC.Word == nil {
			return nil
		}
		word := resp.EC.Word
		entry.Phonetics = extractYoudaoEnglishPhonetics(word.UKPhone, word.USPhone)
		for _, tr := range word.Trs {
			meaning := strings.TrimSpace(tr.Tran)
			if meaning == "" {
				continue
			}
			entry.Parts = append(entry.Parts, domain.DictionaryPart{
				Part:  strings.TrimSpace(tr.Pos),
				Means: []string{meaning},
			})
		}
		if len(entry.Parts) == 0 {
			return nil
		}
		entry.Exchanges = extractYoudaoExchanges(resp)
		entry.Phrases = extractYoudaoWebPhrases(resp, queryText)
		return entry

	case youdaoDictEE:
		if resp.EE == nil || resp.EE.Word == nil {
			return nil
		}
		if resp.EC != nil && resp.EC.Word != nil {
			entry.Phonetics = extractYoudaoEnglishPhonetics(resp.EC.Word.UKPhone, resp.EC.Word.USPhone)
		}
		for _, group := range resp.EE.Word.Trs {
			var means []string
			for _, item := range group.Tr {
				tran := strings.TrimSpace(item.Tran)
				if tran == "" {
					continue
				}
				means = append(means, tran)
				if len(means) >= 2 {
					break
				}
			}
			if len(means) > 0 {
				entry.Parts = append(entry.Parts, domain.DictionaryPart{
					Part:  strings.TrimSpace(group.Pos),
					Means: means,
				})
			}
		}
		if len(entry.Parts) == 0 {
			return nil
		}
		entry.Exchanges = extractYoudaoExchanges(resp)
		entry.Phrases = extractYoudaoWebPhrases(resp, queryText)
		return entry

	case youdaoDictCE:
		if resp.CE == nil || resp.CE.Word == nil {
			return nil
		}
		word := resp.CE.Word
		if phone := strings.TrimSpace(word.Phone); phone != "" {
			entry.Phonetics = []domain.DictionaryPhonetic{{
				Value:    phone,
				Language: "zh-Hans",
			}}
		}
		for _, tr := range word.Trs {
			text := strings.TrimSpace(tr.Text)
			tran := strings.TrimRight(strings.TrimSpace(tr.Tran), "；;")
			switch {
			case text != "" && tran != "":
				entry.Phrases = append(entry.Phrases, domain.DictionaryPhrase{
					Word:  text,
					Means: []string{tran},
				})
			case text != "":
				entry.Phrases = append(entry.Phrases, domain.DictionaryPhrase{
					Word: text,
				})
			case tran != "":
				entry.Parts = append(entry.Parts, domain.DictionaryPart{
					Means: []string{tran},
				})
			}
		}
		if len(entry.Phrases) == 0 && len(entry.Parts) == 0 {
			return nil
		}
		return entry
	}
	return nil
}

func extractYoudaoEnglishPhonetics(ukPhone, usPhone string) []domain.DictionaryPhonetic {
	var phonetics []domain.DictionaryPhonetic
	if uk := strings.TrimSpace(ukPhone); uk != "" {
		phonetics = append(phonetics, domain.DictionaryPhonetic{
			Label:    "UK",
			Value:    uk,
			Language: "en-GB",
		})
	}
	if us := strings.TrimSpace(usPhone); us != "" {
		phonetics = append(phonetics, domain.DictionaryPhonetic{
			Label:    "US",
			Value:    us,
			Language: "en-US",
		})
	}
	return phonetics
}

func extractYoudaoExchanges(resp youdaoDictResponse) []domain.DictionaryExchange {
	if resp.EC == nil || resp.EC.Word == nil {
		return nil
	}
	var exchanges []domain.DictionaryExchange
	for _, item := range resp.EC.Word.Wfs {
		if item.Wf == nil {
			continue
		}
		name := strings.TrimSpace(item.Wf.Name)
		if name == "" {
			continue
		}
		raw := strings.ReplaceAll(item.Wf.Value, "或", "/")
		var words []string
		for _, part := range strings.Split(raw, "/") {
			if word := strings.TrimSpace(part); word != "" {
				words = append(words, word)
			}
		}
		if len(words) > 0 {
			exchanges = append(exchanges, domain.DictionaryExchange{Name: name, Words: words})
		}
	}
	return exchanges
}

func extractYoudaoWebPhrases(resp youdaoDictResponse, queryText string) []domain.DictionaryPhrase {
	if resp.WebTrans == nil {
		return nil
	}
	query := strings.TrimSpace(queryText)
	var phrases []domain.DictionaryPhrase
	for _, item := range resp.WebTrans.WebTranslation {
		if len(phrases) >= maxYoudaoWebPhrases {
			break
		}
		word := strings.TrimSpace(item.Key)
		if word == "" || strings.EqualFold(word, query) {
			continue
		}
		var means []string
		for _, tr := range item.Trans {
			if value := strings.TrimSpace(tr.Value); value != "" {
				means = append(means, value)
				if len(means) >= 3 {
					break
				}
			}
		}
		if len(means) == 0 {
			continue
		}
		phrases = append(phrases, domain.DictionaryPhrase{
			Word:  word,
			Means: means,
		})
	}
	return phrases
}

func formatDictionaryPlainText(entry *domain.DictionaryEntry) string {
	if entry == nil || (len(entry.Parts) == 0 && len(entry.Phrases) == 0) {
		return ""
	}
	var lines []string
	if len(entry.Phonetics) > 0 {
		phones := make([]string, 0, len(entry.Phonetics))
		for _, p := range entry.Phonetics {
			switch p.Label {
			case "UK":
				phones = append(phones, "英 /"+p.Value+"/")
			case "US":
				phones = append(phones, "美 /"+p.Value+"/")
			case "":
				phones = append(phones, "["+p.Value+"]")
			default:
				phones = append(phones, p.Label+" /"+p.Value+"/")
			}
		}
		lines = append(lines, strings.Join(phones, "   "))
	}
	for _, part := range entry.Parts {
		for _, mean := range part.Means {
			if part.Part != "" {
				lines = append(lines, part.Part+" "+mean)
			} else {
				lines = append(lines, mean)
			}
		}
	}
	if len(entry.Parts) == 0 {
		for _, phrase := range entry.Phrases {
			if len(phrase.Means) > 0 {
				lines = append(lines, phrase.Word+"  "+strings.Join(phrase.Means, "；"))
			} else {
				lines = append(lines, phrase.Word)
			}
		}
	}
	return strings.Join(lines, "\n")
}

func youdaoCommonParams(timestamp, keyID, sign string) url.Values {
	return url.Values{
		"client":     {youdaoClient},
		"product":    {youdaoProduct},
		"appVersion": {youdaoAppVersion},
		"vendor":     {youdaoVendor},
		"pointParam": {youdaoPointParam},
		"keyfrom":    {youdaoKeyFrom},
		"keyid":      {keyID},
		"sign":       {sign},
		"mysticTime": {timestamp},
	}
}

func applyYoudaoHeaders(req *http.Request) {
	req.Header.Set("User-Agent", youdaoUserAgent)
	req.Header.Set("Referer", youdaoTranslateReferer)
	req.Header.Set("Cookie", youdaoCookie)
}

func youdaoSign(timestamp, key string) string {
	return md5Hex(fmt.Sprintf("client=%s&mysticTime=%s&product=%s&key=%s",
		youdaoClient, timestamp, youdaoProduct, key))
}

func md5Hex(value string) string {
	sum := md5.Sum([]byte(value))
	return hex.EncodeToString(sum[:])
}

func decryptYoudaoAES(encryptedText, aesKey, aesIV string) ([]byte, error) {
	normalized := strings.TrimSpace(encryptedText)
	normalized = strings.ReplaceAll(normalized, "-", "+")
	normalized = strings.ReplaceAll(normalized, "_", "/")
	if rem := len(normalized) % 4; rem != 0 {
		normalized += strings.Repeat("=", 4-rem)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(normalized)
	if err != nil || len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, errors.New("invalid Youdao ciphertext")
	}

	keySum := md5.Sum([]byte(aesKey))
	ivSum := md5.Sum([]byte(aesIV))
	block, _ := aes.NewCipher(keySum[:])
	plaintext := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, ivSum[:]).CryptBlocks(plaintext, ciphertext)
	return unpadPKCS7(plaintext, aes.BlockSize)
}

func unpadPKCS7(data []byte, blockSize int) ([]byte, error) {
	pad := int(data[len(data)-1])
	if pad == 0 || pad > blockSize {
		return nil, errors.New("invalid PKCS7 padding")
	}
	for _, b := range data[len(data)-pad:] {
		if int(b) != pad {
			return nil, errors.New("invalid PKCS7 padding bytes")
		}
	}
	return data[:len(data)-pad], nil
}

func youdaoLanguageCode(language string, allowAuto bool) (string, bool) {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(language), "_", "-"))
	switch normalized {
	case "", "auto":
		if allowAuto {
			return "auto", true
		}
		return "", false
	case "zh", "zh-hans", "zh-cn", "zh-sg", "zh-chs":
		return "zh-CHS", true
	case "zh-hant", "zh-tw", "zh-hk", "zh-cht":
		return "zh-CHT", true
	case "en", "ja", "ko", "fr", "es", "pt", "it", "de", "ru", "ar", "th", "nl", "id", "vi":
		return normalized, true
	default:
		return "", false
	}
}

func youdaoDictQuery(fromCode, toCode, text string) (string, youdaoDictMode) {
	isChinese := func(code string) bool {
		return code == "zh-CHS" || code == "zh-CHT"
	}
	if isChinese(fromCode) && !isChinese(toCode) {
		switch toCode {
		case "en", "ja", "fr", "ko":
			return toCode, youdaoDictCE
		default:
			return "", youdaoDictNone
		}
	}
	if isChinese(toCode) && !isChinese(fromCode) {
		switch fromCode {
		case "en", "ja", "fr", "ko":
			return fromCode, youdaoDictEC
		case "auto":
			if isShortASCIIWordOrPhrase(text) {
				return "en", youdaoDictEC
			}
			return "", youdaoDictNone
		default:
			if isShortASCIIWordOrPhrase(text) && isLatinYoudaoLanguage(fromCode) {
				return "en", youdaoDictEC
			}
			return "", youdaoDictNone
		}
	}
	if toCode == "en" && isShortASCIIWordOrPhrase(text) &&
		(fromCode == "en" || fromCode == "auto" || isLatinYoudaoLanguage(fromCode)) {
		return "en", youdaoDictEE
	}
	return "", youdaoDictNone
}

func isLatinYoudaoLanguage(code string) bool {
	switch code {
	case "en", "fr", "es", "pt", "it", "de", "nl", "id", "vi":
		return true
	default:
		return false
	}
}

func isShortASCIIWordOrPhrase(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || len(trimmed) > 48 {
		return false
	}
	hasLetter := false
	spaces := 0
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			hasLetter = true
		case c == ' ':
			spaces++
			if spaces > 2 {
				return false
			}
		case c == '-' || c == '\'':
		default:
			return false
		}
	}
	return hasLetter
}

func youdaoSourceFromType(pairType string) string {
	from, _, ok := strings.Cut(pairType, "2")
	if !ok {
		return ""
	}
	switch from {
	case "zh-CHS":
		return "zh-Hans"
	case "zh-CHT":
		return "zh-Hant"
	default:
		return strings.ToLower(from)
	}
}

var _ Adapter = (*YoudaoAdapter)(nil)
