package translate

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"glint/internal/domain"
)

func encryptYoudaoTestPayload(t *testing.T, plaintext, aesKey, aesIV string) string {
	t.Helper()
	keySum := md5.Sum([]byte(aesKey))
	ivSum := md5.Sum([]byte(aesIV))
	block, err := aes.NewCipher(keySum[:])
	if err != nil {
		t.Fatal(err)
	}
	pad := aes.BlockSize - (len(plaintext) % aes.BlockSize)
	padded := append([]byte(plaintext), bytes.Repeat([]byte{byte(pad)}, pad)...)
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, ivSum[:]).CryptBlocks(ciphertext, padded)
	encoded := base64.StdEncoding.EncodeToString(ciphertext)
	encoded = strings.ReplaceAll(encoded, "+", "-")
	encoded = strings.ReplaceAll(encoded, "/", "_")
	return encoded
}

func TestYoudaoAdapterWebTranslateAndKeyCaching(t *testing.T) {
	const (
		secretKey = "secret-key-1"
		aesKey    = "aes-key-1"
		aesIV     = "aes-iv-1"
	)
	var keyCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != youdaoTranslateReferer {
			t.Errorf("Referer = %q", r.Header.Get("Referer"))
		}
		switch r.URL.Path {
		case "/webtranslate/key":
			keyCalls.Add(1)
			q := r.URL.Query()
			if q.Get("keyid") != "webfanyi-key-getter" {
				t.Errorf("keyid = %q", q.Get("keyid"))
			}
			wantSign := youdaoSign(q.Get("mysticTime"), youdaoDefaultKey)
			if q.Get("sign") != wantSign {
				t.Errorf("key sign = %q, want %q", q.Get("sign"), wantSign)
			}
			_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"secretKey":"` + secretKey + `","aesKey":"` + aesKey + `","aesIv":"` + aesIV + `"}}`))
		case "/webtranslate":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("i") != "Hello world" || r.Form.Get("from") != "en" || r.Form.Get("to") != "zh-CHS" {
				t.Errorf("form = %v", r.Form)
			}
			wantSign := youdaoSign(r.Form.Get("mysticTime"), secretKey)
			if r.Form.Get("sign") != wantSign {
				t.Errorf("translate sign = %q, want %q", r.Form.Get("sign"), wantSign)
			}
			payload := `{"code":0,"type":"en2zh-CHS","translateResult":[[{"src":"Hello world","tgt":"你好世界"}]]}`
			_, _ = w.Write([]byte(encryptYoudaoTestPayload(t, payload, aesKey, aesIV)))
		case "/jsonapi_s":
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	adapter := NewYoudaoAdapter(server.Client())
	adapter.baseURL = server.URL
	adapter.now = func() time.Time { return time.UnixMilli(1735872379000) }

	req := domain.TranslateRequest{Text: "Hello world", Source: "en", Target: "zh-Hans"}
	for range 2 {
		result, err := adapter.Translate(context.Background(), req, domain.ServiceInstance{ProviderID: domain.ProviderYoudao}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if result.Text != "你好世界" {
			t.Fatalf("result.Text = %q, want 你好世界", result.Text)
		}
	}
	if keyCalls.Load() != 1 {
		t.Fatalf("key calls = %d, want 1 (cached)", keyCalls.Load())
	}
}

func TestYoudaoAdapterFormatsDictionaryEntryForWords(t *testing.T) {
	const (
		secretKey = "secret-key"
		aesKey    = "aes-key"
		aesIV     = "aes-iv"
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/webtranslate/key":
			_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"secretKey":"` + secretKey + `","aesKey":"` + aesKey + `","aesIv":"` + aesIV + `"}}`))
		case "/webtranslate":
			payload := `{"code":0,"type":"en2zh-CHS","translateResult":[[{"src":"good","tgt":"好"}]]}`
			_, _ = w.Write([]byte(encryptYoudaoTestPayload(t, payload, aesKey, aesIV)))
		case "/jsonapi_s":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("q") != "good" || r.Form.Get("le") != "en" || r.Form.Get("t") != "1" {
				t.Errorf("dict form = %v", r.Form)
			}
			_, _ = w.Write([]byte(`{
				"ec": {
					"exam_type": ["CET4", "IELTS"],
					"word": {
						"ukphone": "ɡʊd",
						"usphone": "ɡʊd",
						"trs": [
							{"pos": "adj.", "tran": "好的；优良的"},
							{"pos": "n.", "tran": "好处；善行"}
						],
						"wfs": [
							{"wf": {"name": "比较级", "value": "better"}},
							{"wf": {"name": "最高级", "value": "best"}}
						]
					}
				},
				"web_trans": {
					"web-translation": [
						{"key": "good", "trans": [{"value": "好的"}]},
						{"key": "Very Good", "trans": [{"value": "很好"}, {"value": "非常好"}]}
					]
				}
			}`))
		}
	}))
	defer server.Close()

	adapter := NewYoudaoAdapter(server.Client())
	adapter.baseURL = server.URL
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "good", Source: "en", Target: "zh-Hans"},
		domain.ServiceInstance{ProviderID: domain.ProviderYoudao},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	wantText := "英 /ɡʊd/   美 /ɡʊd/\nadj. 好的；优良的\nn. 好处；善行"
	if result.Text != wantText {
		t.Fatalf("result.Text =\n%s\nwant:\n%s", result.Text, wantText)
	}
	entry := result.Dictionary
	if entry == nil || len(entry.Phonetics) != 2 || len(entry.Parts) != 2 ||
		len(entry.Exchanges) != 2 || len(entry.Phrases) != 1 {
		t.Fatalf("dictionary entry = %+v", entry)
	}
	if len(entry.Exchanges[0].Words) != 1 || entry.Exchanges[0].Words[0] != "better" {
		t.Fatalf("exchanges[0] = %+v", entry.Exchanges[0])
	}
	if entry.Phrases[0].Word != "Very Good" || len(entry.Phrases[0].Means) != 2 {
		t.Fatalf("phrases[0] = %+v", entry.Phrases[0])
	}
}

func TestYoudaoAdapterRefreshesExpiredCachedKey(t *testing.T) {
	var keyVersion atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/webtranslate/key":
			v := keyVersion.Add(1)
			if v == 1 {
				_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"secretKey":"old-secret","aesKey":"old-aes","aesIv":"old-iv"}}`))
			} else {
				_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"secretKey":"new-secret","aesKey":"new-aes","aesIv":"new-iv"}}`))
			}
		case "/webtranslate":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("sign") == youdaoSign(r.Form.Get("mysticTime"), "new-secret") {
				payload := `{"code":0,"type":"en2zh-CHS","translateResult":[[{"src":"hi","tgt":"嗨"}]]}`
				_, _ = w.Write([]byte(encryptYoudaoTestPayload(t, payload, "new-aes", "new-iv")))
				return
			}
			_, _ = w.Write([]byte(encryptYoudaoTestPayload(t, `{"code":50}`, "old-aes", "old-iv")))
		case "/jsonapi_s":
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer server.Close()

	adapter := NewYoudaoAdapter(server.Client())
	adapter.baseURL = server.URL
	adapter.cached = &youdaoKeyData{SecretKey: "old-secret", AESKey: "old-aes", AESIV: "old-iv"}
	keyVersion.Store(1)

	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "hi", Source: "en", Target: "zh-Hans"},
		domain.ServiceInstance{ProviderID: domain.ProviderYoudao},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "嗨" || keyVersion.Load() != 2 {
		t.Fatalf("result = %+v keyVersion = %d", result, keyVersion.Load())
	}
}

func TestYoudaoAdapterRejectsUnsupportedLanguage(t *testing.T) {
	adapter := NewYoudaoAdapter(http.DefaultClient)
	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "pl"},
		domain.ServiceInstance{ProviderID: domain.ProviderYoudao},
		nil,
		nil,
	)
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "unsupported_language" {
		t.Fatalf("err = %v, want unsupported_language", err)
	}
}

func TestYoudaoAdapterUsesDictionaryForMisdetectedShortWord(t *testing.T) {
	const (
		secretKey = "secret-key"
		aesKey    = "aes-key"
		aesIV     = "aes-iv"
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/webtranslate/key":
			_, _ = w.Write([]byte(`{"code":0,"msg":"OK","data":{"secretKey":"` + secretKey + `","aesKey":"` + aesKey + `","aesIv":"` + aesIV + `"}}`))
		case "/webtranslate":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("from") != "auto" {
				t.Errorf("webtranslate from = %q, want auto", r.Form.Get("from"))
			}
			payload := `{"code":0,"type":"en2zh-CHS","translateResult":[[{"src":"bus","tgt":"公共汽车"}]]}`
			_, _ = w.Write([]byte(encryptYoudaoTestPayload(t, payload, aesKey, aesIV)))
		case "/jsonapi_s":
			_, _ = w.Write([]byte(`{
				"ec": {
					"word": {
						"ukphone": "bʌs",
						"usphone": "bʌs",
						"trs": [{"pos": "n.", "tran": "公共汽车"}]
					}
				},
				"ee": {
					"word": {
						"trs": [{"pos": "n.", "tr": [{"tran": "a vehicle carrying many passengers"}]}]
					}
				}
			}`))
		}
	}))
	defer server.Close()

	adapter := NewYoudaoAdapter(server.Client())
	adapter.baseURL = server.URL

	// Misdetected as "nl" (Dutch) when translating to Chinese: should still show EC dictionary.
	zhResult, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "bus", Source: "nl", Target: "zh-Hans"},
		domain.ServiceInstance{ProviderID: domain.ProviderYoudao},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if want := "英 /bʌs/   美 /bʌs/\nn. 公共汽车"; zhResult.Text != want {
		t.Fatalf("zhResult.Text =\n%s\nwant:\n%s", zhResult.Text, want)
	}

	// Misdetected as "nl" when target is English: should show EE dictionary with phonetics.
	enResult, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "bus", Source: "nl", Target: "en"},
		domain.ServiceInstance{ProviderID: domain.ProviderYoudao},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if want := "英 /bʌs/   美 /bʌs/\nn. a vehicle carrying many passengers"; enResult.Text != want {
		t.Fatalf("enResult.Text =\n%s\nwant:\n%s", enResult.Text, want)
	}

	// Misdetected as unsupported source "tr" ("apple" on macOS): falls back to auto and succeeds.
	trResult, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "apple", Source: "tr", Target: "zh-Hans"},
		domain.ServiceInstance{ProviderID: domain.ProviderYoudao},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if want := "英 /bʌs/   美 /bʌs/\nn. 公共汽车"; trResult.Text != want {
		t.Fatalf("trResult.Text = %q, want %q", trResult.Text, want)
	}
}
