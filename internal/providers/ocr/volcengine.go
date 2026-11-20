package ocr

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"glint/internal/domain"
	"glint/internal/providers"
	"glint/internal/providers/httpclient"

	xdraw "golang.org/x/image/draw"
)

const (
	volcengineMinImageEdge = 256
	volcengineMaxImageEdge = 2048
)

type Adapter interface {
	Recognize(
		ctx context.Context,
		req domain.OCRRequest,
		service domain.ServiceInstance,
		credentials domain.CredentialValues,
	) (domain.OCRResult, error)
}

type VolcengineOCRAdapter struct {
	client   *http.Client
	endpoint string
	now      func() time.Time
}

func NewVolcengineOCRAdapter(client *http.Client) *VolcengineOCRAdapter {
	return &VolcengineOCRAdapter{
		client:   httpclient.NoRedirect(client),
		endpoint: "https://visual.volcengineapi.com",
		now:      func() time.Time { return time.Now().UTC() },
	}
}

func (a *VolcengineOCRAdapter) Recognize(
	ctx context.Context,
	req domain.OCRRequest,
	service domain.ServiceInstance,
	credentials domain.CredentialValues,
) (domain.OCRResult, error) {
	accessKey, err := providers.Credential(credentials, domain.FieldAccessKey, "Access Key")
	if err != nil {
		return domain.OCRResult{}, err
	}
	secretKey, err := providers.Credential(credentials, domain.FieldSecretKey, "Secret Key")
	if err != nil {
		return domain.OCRResult{}, err
	}
	preparedImage, err := prepareVolcengineImage(req.Image)
	if err != nil {
		return domain.OCRResult{}, err
	}

	mode := service.Options[domain.FieldMode]
	if mode == "" {
		mode = "text_block"
	}
	form := url.Values{
		"image_base64":      {base64.StdEncoding.EncodeToString(preparedImage.PNG)},
		"mode":              {mode},
		"filter_thresh":     {"20"},
		"approximate_pixel": {"0"},
	}
	body := []byte(form.Encode())
	if len(body) > 8*1024*1024 {
		return domain.OCRResult{}, domain.NewFailureError("image_too_large", "截图编码后超过火山 OCR 的 8 MB 限制", false)
	}

	apiURL, err := url.Parse(a.endpoint)
	if err != nil {
		return domain.OCRResult{}, fmt.Errorf("parse Volcengine endpoint: %w", err)
	}
	query := apiURL.Query()
	query.Set("Action", "MultiLanguageOCR")
	query.Set("Version", "2022-08-31")
	apiURL.RawQuery = query.Encode()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL.String(), strings.NewReader(string(body)))
	if err != nil {
		return domain.OCRResult{}, fmt.Errorf("create Volcengine request: %w", err)
	}
	httpReq.Host = apiURL.Host
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	signVolcengine(httpReq, body, accessKey, secretKey, a.now())

	resp, err := a.client.Do(httpReq)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return domain.OCRResult{}, err
		}
		return domain.OCRResult{}, domain.NewFailureError("network_failed", "无法连接火山 OCR", true)
	}
	defer resp.Body.Close()
	if err := httpclient.StatusError(resp); err != nil {
		return domain.OCRResult{}, err
	}

	var decoded volcengineResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return domain.OCRResult{}, domain.NewFailureError("invalid_response", "火山 OCR 返回了无法解析的结果", true)
	}
	if decoded.Code != 10000 || decoded.Status != 10000 {
		code := "provider_error"
		if decoded.Code == 50205 {
			code = "image_too_large"
		}
		return domain.OCRResult{}, domain.NewFailureError(code, "火山 OCR 识别失败", false)
	}
	return decoded.Data.result(preparedImage.Width, preparedImage.Height), nil
}

func prepareVolcengineImage(source domain.Image) (domain.Image, error) {
	if source.Width <= 0 || source.Height <= 0 {
		return domain.Image{}, domain.NewFailureError("invalid_image", "截图尺寸无效", false)
	}
	if source.Width > volcengineMaxImageEdge || source.Height > volcengineMaxImageEdge {
		return domain.Image{}, domain.NewFailureError("image_too_large", "火山 OCR 要求图片边长不超过 2048 像素", false)
	}
	config, err := png.DecodeConfig(bytes.NewReader(source.PNG))
	if err != nil {
		return domain.Image{}, domain.NewFailureError("invalid_image", "截图数据损坏", false)
	}
	if config.Width != source.Width || config.Height != source.Height {
		return domain.Image{}, domain.NewFailureError("invalid_image", "截图尺寸与实际像素不一致", false)
	}
	if source.Width >= volcengineMinImageEdge && source.Height >= volcengineMinImageEdge {
		return source, nil
	}

	decoded, err := png.Decode(bytes.NewReader(source.PNG))
	if err != nil {
		return domain.Image{}, domain.NewFailureError("invalid_image", "截图数据损坏", false)
	}
	scaleW := float64(volcengineMinImageEdge) / float64(source.Width)
	scaleH := float64(volcengineMinImageEdge) / float64(source.Height)
	maxScaleW := float64(volcengineMaxImageEdge) / float64(source.Width)
	maxScaleH := float64(volcengineMaxImageEdge) / float64(source.Height)
	scale := math.Min(math.Max(scaleW, scaleH), math.Min(maxScaleW, maxScaleH))
	targetWidth := max(1, int(math.Round(float64(source.Width)*scale)))
	targetHeight := max(1, int(math.Round(float64(source.Height)*scale)))
	canvasWidth := max(volcengineMinImageEdge, targetWidth)
	canvasHeight := max(volcengineMinImageEdge, targetHeight)
	canvas := image.NewNRGBA(image.Rect(0, 0, canvasWidth, canvasHeight))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	targetRect := image.Rect(
		(canvasWidth-targetWidth)/2,
		(canvasHeight-targetHeight)/2,
		(canvasWidth-targetWidth)/2+targetWidth,
		(canvasHeight-targetHeight)/2+targetHeight,
	)
	xdraw.CatmullRom.Scale(canvas, targetRect, decoded, decoded.Bounds(), draw.Over, nil)

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, canvas); err != nil {
		return domain.Image{}, fmt.Errorf("encode normalized Volcengine image: %w", err)
	}
	return domain.Image{
		PNG:    encoded.Bytes(),
		Width:  canvasWidth,
		Height: canvasHeight,
	}, nil
}

type volcengineResponse struct {
	Code   int            `json:"code"`
	Status int            `json:"status"`
	Data   volcengineData `json:"data"`
}

type volcengineData struct {
	OCRInfos []volcengineLine `json:"ocr_infos"`
}

type volcengineLine struct {
	Text string          `json:"text"`
	Rect [][2]float64    `json:"rect"`
	Prob json.RawMessage `json:"prob"`
}

func (data volcengineData) result(width, height int) domain.OCRResult {
	result := domain.OCRResult{Blocks: make([]domain.OCRBlock, 0, len(data.OCRInfos))}
	lines := make([]string, 0, len(data.OCRInfos))
	for _, line := range data.OCRInfos {
		if line.Text == "" {
			continue
		}
		lines = append(lines, line.Text)
		block := domain.OCRBlock{Text: line.Text, Bounds: normalizeRect(line.Rect, width, height)}
		if confidence, ok := parseConfidence(line.Prob); ok {
			block.Confidence = &confidence
		}
		result.Blocks = append(result.Blocks, block)
	}
	result.Text = strings.Join(lines, "\n")
	return result
}

func normalizeRect(points [][2]float64, width, height int) *domain.UnitRect {
	if len(points) < 4 || width <= 0 || height <= 0 {
		return nil
	}
	minX, minY := points[0][0], points[0][1]
	maxX, maxY := minX, minY
	for _, point := range points[1:] {
		if point[0] < minX {
			minX = point[0]
		}
		if point[1] < minY {
			minY = point[1]
		}
		if point[0] > maxX {
			maxX = point[0]
		}
		if point[1] > maxY {
			maxY = point[1]
		}
	}
	if minX < 0 || minY < 0 || maxX > float64(width) || maxY > float64(height) {
		return nil
	}
	return &domain.UnitRect{
		X:      minX / float64(width),
		Y:      minY / float64(height),
		Width:  (maxX - minX) / float64(width),
		Height: (maxY - minY) / float64(height),
	}
}

func parseConfidence(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var number float64
	if err := json.Unmarshal(raw, &number); err == nil {
		return number, number >= 0 && number <= 1
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return 0, false
	}
	number, err := strconv.ParseFloat(text, 64)
	return number, err == nil && number >= 0 && number <= 1
}

func signVolcengine(
	req *http.Request,
	body []byte,
	accessKey string,
	secretKey string,
	now time.Time,
) {
	date := now.Format("20060102T150405Z")
	shortDate := date[:8]
	region := "cn-north-1"
	service := "cv"
	bodyHash := sha256Hex(body)
	req.Header.Set("X-Date", date)
	req.Header.Set("X-Content-Sha256", bodyHash)
	signedHeaders := signedHeaderNames()
	canonicalHeaders := canonicalHeaders(req, signedHeaders)
	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI(req.URL),
		normalizeQuery(req.URL.Query()),
		canonicalHeaders,
		strings.Join(signedHeaders, ";"),
		bodyHash,
	}, "\n")
	credentialScope := shortDate + "/" + region + "/" + service + "/request"
	stringToSign := strings.Join([]string{
		"HMAC-SHA256",
		date,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	key := hmacSHA256([]byte(secretKey), shortDate)
	key = hmacSHA256(key, region)
	key = hmacSHA256(key, service)
	key = hmacSHA256(key, "request")
	signature := hex.EncodeToString(hmacSHA256(key, stringToSign))
	req.Header.Set("Authorization", "HMAC-SHA256 Credential="+accessKey+"/"+credentialScope+
		", SignedHeaders="+strings.Join(signedHeaders, ";")+", Signature="+signature)
}

func canonicalURI(u *url.URL) string {
	path := u.EscapedPath()
	if path == "" {
		return "/"
	}
	return path
}

func signedHeaderNames() []string {
	names := []string{"content-type", "host", "x-content-sha256", "x-date"}
	sort.Strings(names)
	return names
}

func canonicalHeaders(req *http.Request, names []string) string {
	var builder strings.Builder
	for _, name := range names {
		value := ""
		if name == "host" {
			value = req.Host
		} else {
			value = req.Header.Get(name)
		}
		builder.WriteString(name)
		builder.WriteByte(':')
		builder.WriteString(strings.TrimSpace(value))
		builder.WriteByte('\n')
	}
	return builder.String()
}

func normalizeQuery(values url.Values) string {
	return strings.ReplaceAll(values.Encode(), "+", "%20")
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, content string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(content))
	return mac.Sum(nil)
}

var _ Adapter = (*VolcengineOCRAdapter)(nil)
