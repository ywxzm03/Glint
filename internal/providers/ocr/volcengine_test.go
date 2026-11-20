package ocr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"glint/internal/domain"
)

func TestVolcengineOCRRequestAndResponse(t *testing.T) {
	imageData := testPNG(t, 320, 256)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("Action") != "MultiLanguageOCR" ||
			r.URL.Query().Get("Version") != "2022-08-31" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		if got := r.Header.Get("X-Date"); got == "" {
			t.Error("missing X-Date")
		}
		if got := r.Header.Get("X-Content-Sha256"); got == "" {
			t.Error("missing X-Content-Sha256")
		}
		if got := r.Header.Get("Authorization"); !strings.HasPrefix(got, "HMAC-SHA256 Credential=AK/") {
			t.Errorf("authorization = %q", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Fatal(err)
		}
		if form.Get("image_base64") == "" || form.Get("mode") != "text_block" {
			t.Fatalf("form keys = %#v", form)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 10000,
			"data": {"ocr_infos": [
				{"lang":"en","prob":"0.98","rect":[[20,10],[220,10],[220,40],[20,40]],"text":"Hello"},
				{"lang":"zh","prob":0.97,"rect":[[20,50],[180,50],[180,80],[20,80]],"text":"世界"}
			]},
			"message":"Success",
			"status":10000
		}`))
	}))
	defer server.Close()

	adapter := NewVolcengineOCRAdapter(server.Client())
	result, err := adapter.Recognize(
		context.Background(),
		domain.OCRRequest{Image: domain.Image{PNG: imageData, Width: 320, Height: 256}},
		serviceWithOptions(t, map[string]any{"endpoint": server.URL, "mode": "text_block"}),
		map[string]string{"access_key": "AK", "secret_key": "SK"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "Hello\n世界" || len(result.Blocks) != 2 {
		t.Fatalf("result = %+v", result)
	}
	bounds := result.Blocks[0].Bounds
	if bounds == nil || bounds.X != 0.0625 || bounds.Y != 10.0/256.0 ||
		bounds.Width != 0.625 || bounds.Height != 30.0/256.0 {
		t.Fatalf("bounds = %+v", bounds)
	}
}

func TestVolcengineOCRRejectsInvalidOptionalMetadata(t *testing.T) {
	decoded := volcengineData{OCRInfos: []volcengineLine{
		{
			Text: "negative confidence",
			Rect: [][2]float64{{10, 10}, {30, 10}, {30, 20}, {10, 20}},
			Prob: json.RawMessage(`-0.1`),
		},
		{
			Text: "oversize confidence",
			Rect: [][2]float64{{10, 30}, {30, 30}, {30, 40}, {10, 40}},
			Prob: json.RawMessage(`1.1`),
		},
		{
			Text: "negative coordinates",
			Rect: [][2]float64{{-1, 50}, {30, 50}, {30, 60}, {-1, 60}},
			Prob: json.RawMessage(`0.9`),
		},
		{
			Text: "oversize coordinates",
			Rect: [][2]float64{{10, 70}, {101, 70}, {101, 80}, {10, 80}},
			Prob: json.RawMessage(`0.9`),
		},
	}}

	result := decoded.result(100, 100)
	if len(result.Blocks) != 4 {
		t.Fatalf("block count = %d", len(result.Blocks))
	}
	if result.Blocks[0].Confidence != nil || result.Blocks[1].Confidence != nil {
		t.Fatalf("out-of-range confidence = %v, %v", result.Blocks[0].Confidence, result.Blocks[1].Confidence)
	}
	if result.Blocks[2].Bounds != nil || result.Blocks[3].Bounds != nil {
		t.Fatalf("out-of-range bounds = %v, %v", result.Blocks[2].Bounds, result.Blocks[3].Bounds)
	}
}

func TestVolcengineAuthorizationUsesRootPathWithoutExplicitPath(t *testing.T) {
	req, err := http.NewRequest(
		http.MethodPost,
		"https://visual.volcengineapi.com?Action=MultiLanguageOCR&Version=2022-08-31",
		strings.NewReader("hello"),
	)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = req.URL.Host
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	signVolcengine(
		req,
		[]byte("hello"),
		map[string]string{"access_key": "AKLTEXAMPLE", "secret_key": "SECRET"},
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	)

	const want = "HMAC-SHA256 Credential=AKLTEXAMPLE/20260101/cn-north-1/cv/request, " +
		"SignedHeaders=content-type;host;x-content-sha256;x-date, " +
		"Signature=a51d001c41328c1361c6785aa9e4556b89fe1455768e54581d3034bd514f4e0c"
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("authorization = %q, want %q", got, want)
	}
}

func TestVolcengineOCRRejectsOversizeBeforeRequest(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	defer server.Close()

	adapter := NewVolcengineOCRAdapter(server.Client())
	_, err := adapter.Recognize(
		context.Background(),
		domain.OCRRequest{Image: domain.Image{PNG: []byte("x"), Width: 4096, Height: 200}},
		serviceWithOptions(t, map[string]any{"endpoint": server.URL}),
		map[string]string{"access_key": "AK", "secret_key": "SK"},
	)
	var providerErr *Error
	if !errors.As(err, &providerErr) || providerErr.Failure.Code != "image_too_large" {
		t.Fatalf("error = %v", err)
	}
	if called {
		t.Fatal("server was called for an oversized image")
	}
}

func TestVolcengineOCRUpscalesSmallScreenshots(t *testing.T) {
	imageData := testPNG(t, 200, 100)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Fatal(err)
		}
		encoded := form.Get("image_base64")
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		config, err := png.DecodeConfig(bytes.NewReader(decoded))
		if err != nil {
			t.Fatal(err)
		}
		if config.Width < 256 || config.Height < 256 {
			t.Fatalf("uploaded image = %dx%d", config.Width, config.Height)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":10000,"data":{"ocr_infos":[{"text":"Hello","rect":[],"prob":0.99}]},"status":10000}`))
	}))
	defer server.Close()

	adapter := NewVolcengineOCRAdapter(server.Client())
	result, err := adapter.Recognize(
		context.Background(),
		domain.OCRRequest{Image: domain.Image{PNG: imageData, Width: 200, Height: 100}},
		serviceWithOptions(t, map[string]any{"endpoint": server.URL}),
		map[string]string{"access_key": "AK", "secret_key": "SK"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "Hello" {
		t.Fatalf("result = %+v", result)
	}
}

func serviceWithOptions(t *testing.T, values map[string]any) domain.ServiceInstance {
	t.Helper()
	options := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		options[key] = data
	}
	return domain.ServiceInstance{ID: "ocr-1", ProviderID: "volcengine-ocr", Name: "Volcengine OCR", Enabled: true, Options: options}
}

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var builder strings.Builder
	writer := base64Writer{builder: &builder}
	if err := png.Encode(writer, img); err != nil {
		t.Fatal(err)
	}
	return []byte(builder.String())
}

type base64Writer struct {
	builder *strings.Builder
}

func (w base64Writer) Write(data []byte) (int, error) {
	return w.builder.Write(data)
}
