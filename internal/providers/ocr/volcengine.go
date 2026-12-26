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
	"io"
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
	volcengineEndpoint     = "https://visual.volcengineapi.com"
	volcengineMinImageEdge = 256
	volcengineMaxImageEdge = 2048
	volcengineMaxFormBytes = 8 * 1024 * 1024
	volcengineWarnScale    = 0.5
	volcengineMaxRespBytes = 4 * 1024 * 1024
)

// EndpointURL returns the base API URL for an OCR service instance.
func EndpointURL(service domain.ServiceInstance) string {
	if service.ProviderID == domain.ProviderVolcengineOCR {
		return volcengineEndpoint
	}
	return ""
}

type Adapter interface {
	CaptureBudget() domain.CaptureBudget
	Recognize(
		ctx context.Context,
		req domain.OCRRequest,
		service domain.ServiceInstance,
		credentials domain.CredentialValues,
	) (domain.OCRResult, error)
}

type preparedVolcengineImage struct {
	image         domain.Image
	contentX      int
	contentY      int
	contentWidth  int
	contentHeight int
}

type VolcengineOCRAdapter struct {
	client   *http.Client
	endpoint string
	now      func() time.Time
}

func NewVolcengineOCRAdapter(client *http.Client) *VolcengineOCRAdapter {
	return &VolcengineOCRAdapter{
		client:   httpclient.NoRedirect(client),
		endpoint: volcengineEndpoint,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

func (a *VolcengineOCRAdapter) CaptureBudget() domain.CaptureBudget {
	return domain.CaptureBudget{
		MaxEdge:        volcengineMaxImageEdge,
		WarnScaleBelow: volcengineWarnScale,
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
	prepared, err := prepareVolcengineImage(req.Image)
	if err != nil {
		return domain.OCRResult{}, err
	}

	mode := service.Options[domain.FieldMode]
	if mode == "" {
		mode = "text_block"
	}
	body, err := encodeVolcengineForm(prepared.image.PNG, mode)
	if err != nil {
		return domain.OCRResult{}, err
	}

	apiURL, err := url.Parse(a.endpoint)
	if err != nil {
		return domain.OCRResult{}, fmt.Errorf("parse Volcengine endpoint: %w", err)
	}
	query := apiURL.Query()
	query.Set("Action", "MultiLanguageOCR")
	query.Set("Version", "2022-08-31")
	apiURL.RawQuery = query.Encode()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL.String(), bytes.NewReader(body))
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

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, volcengineMaxRespBytes+1))
	if err != nil || len(rawResp) > volcengineMaxRespBytes {
		return domain.OCRResult{}, domain.NewFailureError("invalid_response", "火山 OCR 返回了无法解析的结果", true)
	}
	var decoded volcengineResponse
	if err := json.Unmarshal(rawResp, &decoded); err != nil {
		return domain.OCRResult{}, domain.NewFailureError("invalid_response", "火山 OCR 返回了无法解析的结果", true)
	}
	if decoded.Code != 10000 || decoded.Status != 10000 {
		code := "provider_error"
		if decoded.Code == 50205 {
			code = "image_too_large"
		}
		return domain.OCRResult{}, domain.NewFailureError(code, "火山 OCR 识别失败", false)
	}
	return decoded.Data.result(prepared), nil
}

func encodeVolcengineForm(pngBytes []byte, mode string) ([]byte, error) {
	const prefix = "approximate_pixel=0&filter_thresh=20&image_base64="
	escapedMode := url.QueryEscape(mode)
	const modePrefix = "&mode="
	encodedLen := base64.StdEncoding.EncodedLen(len(pngBytes))
	minLen := len(prefix) + encodedLen + len(modePrefix) + len(escapedMode)
	if minLen > volcengineMaxFormBytes {
		return nil, domain.NewFailureError("image_too_large", "截图编码后超过火山 OCR 的 8 MB 限制", false)
	}

	var buf bytes.Buffer
	buf.Grow(minLen + encodedLen/16)
	buf.WriteString(prefix)
	encoder := base64.NewEncoder(base64.StdEncoding, &urlBase64Escaper{buf: &buf})
	_, _ = encoder.Write(pngBytes)
	_ = encoder.Close()
	buf.WriteString(modePrefix)
	buf.WriteString(escapedMode)
	if buf.Len() > volcengineMaxFormBytes {
		return nil, domain.NewFailureError("image_too_large", "截图编码后超过火山 OCR 的 8 MB 限制", false)
	}
	return buf.Bytes(), nil
}

type urlBase64Escaper struct {
	buf *bytes.Buffer
}

func (w *urlBase64Escaper) Write(p []byte) (int, error) {
	start := 0
	for i, b := range p {
		var esc string
		switch b {
		case '+':
			esc = "%2B"
		case '/':
			esc = "%2F"
		case '=':
			esc = "%3D"
		default:
			continue
		}
		if i > start {
			w.buf.Write(p[start:i])
		}
		w.buf.WriteString(esc)
		start = i + 1
	}
	if start < len(p) {
		w.buf.Write(p[start:])
	}
	return len(p), nil
}

func prepareVolcengineImage(source domain.Image) (preparedVolcengineImage, error) {
	if source.Width <= 0 || source.Height <= 0 {
		return preparedVolcengineImage{}, domain.NewFailureError("invalid_image", "截图尺寸无效", false)
	}
	if source.Width > volcengineMaxImageEdge || source.Height > volcengineMaxImageEdge {
		return preparedVolcengineImage{}, domain.NewFailureError("image_too_large", "火山 OCR 要求图片边长不超过 2048 像素", false)
	}
	config, err := png.DecodeConfig(bytes.NewReader(source.PNG))
	if err != nil {
		return preparedVolcengineImage{}, domain.NewFailureError("invalid_image", "截图数据损坏", false)
	}
	if config.Width != source.Width || config.Height != source.Height {
		return preparedVolcengineImage{}, domain.NewFailureError("invalid_image", "截图尺寸与实际像素不一致", false)
	}
	if source.Width >= volcengineMinImageEdge && source.Height >= volcengineMinImageEdge {
		return preparedVolcengineImage{
			image:         source,
			contentWidth:  source.Width,
			contentHeight: source.Height,
		}, nil
	}

	decoded, err := png.Decode(bytes.NewReader(source.PNG))
	if err != nil {
		return preparedVolcengineImage{}, domain.NewFailureError("invalid_image", "截图数据损坏", false)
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
	offsetX := (canvasWidth - targetWidth) / 2
	offsetY := (canvasHeight - targetHeight) / 2
	targetRect := image.Rect(offsetX, offsetY, offsetX+targetWidth, offsetY+targetHeight)
	if offsetX > 0 || offsetY > 0 || targetWidth < canvasWidth || targetHeight < canvasHeight {
		fillWhitePadding(canvas, targetRect)
	}
	xdraw.BiLinear.Scale(canvas, targetRect, decoded, decoded.Bounds(), draw.Src, nil)

	var encoded bytes.Buffer
	fastEncoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := fastEncoder.Encode(&encoded, canvas); err != nil {
		return preparedVolcengineImage{}, fmt.Errorf("encode normalized Volcengine image: %w", err)
	}
	return preparedVolcengineImage{
		image: domain.Image{
			PNG:    encoded.Bytes(),
			Width:  canvasWidth,
			Height: canvasHeight,
		},
		contentX:      offsetX,
		contentY:      offsetY,
		contentWidth:  targetWidth,
		contentHeight: targetHeight,
	}, nil
}

func fillWhitePadding(canvas *image.NRGBA, content image.Rectangle) {
	white := &image.Uniform{C: color.White}
	bounds := canvas.Bounds()
	if content.Min.Y > bounds.Min.Y {
		draw.Draw(canvas, image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Max.X, content.Min.Y), white, image.Point{}, draw.Src)
	}
	if content.Max.Y < bounds.Max.Y {
		draw.Draw(canvas, image.Rect(bounds.Min.X, content.Max.Y, bounds.Max.X, bounds.Max.Y), white, image.Point{}, draw.Src)
	}
	if content.Min.X > bounds.Min.X {
		draw.Draw(canvas, image.Rect(bounds.Min.X, content.Min.Y, content.Min.X, content.Max.Y), white, image.Point{}, draw.Src)
	}
	if content.Max.X < bounds.Max.X {
		draw.Draw(canvas, image.Rect(content.Max.X, content.Min.Y, bounds.Max.X, content.Max.Y), white, image.Point{}, draw.Src)
	}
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

func (data volcengineData) result(prepared preparedVolcengineImage) domain.OCRResult {
	result := domain.OCRResult{Blocks: make([]domain.OCRBlock, 0, len(data.OCRInfos))}
	lines := make([]string, 0, len(data.OCRInfos))
	for _, line := range data.OCRInfos {
		if line.Text == "" {
			continue
		}
		lines = append(lines, line.Text)
		block := domain.OCRBlock{Text: line.Text, Bounds: normalizeContentRect(line.Rect, prepared)}
		if confidence, ok := parseConfidence(line.Prob); ok {
			block.Confidence = &confidence
		}
		result.Blocks = append(result.Blocks, block)
	}
	result.Text = strings.Join(lines, "\n")
	return result
}

func normalizeContentRect(points [][2]float64, prepared preparedVolcengineImage) *domain.UnitRect {
	canvasW, canvasH := prepared.image.Width, prepared.image.Height
	if len(points) < 4 || canvasW <= 0 || canvasH <= 0 || prepared.contentWidth <= 0 || prepared.contentHeight <= 0 {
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
	if minX < 0 || minY < 0 || maxX > float64(canvasW) || maxY > float64(canvasH) {
		return nil
	}
	left := max(0.0, min(1.0, (minX-float64(prepared.contentX))/float64(prepared.contentWidth)))
	top := max(0.0, min(1.0, (minY-float64(prepared.contentY))/float64(prepared.contentHeight)))
	right := max(left, min(1.0, (maxX-float64(prepared.contentX))/float64(prepared.contentWidth)))
	bottom := max(top, min(1.0, (maxY-float64(prepared.contentY))/float64(prepared.contentHeight)))
	if right <= left || bottom <= top {
		return nil
	}
	return &domain.UnitRect{
		X:      left,
		Y:      top,
		Width:  right - left,
		Height: bottom - top,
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
