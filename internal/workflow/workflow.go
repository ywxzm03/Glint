// Package workflow coordinates input, selection, capture, OCR and translation.
package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"glint/internal/domain"
	"glint/internal/textutil"
)

const translationConcurrency = 4

type QueryOptions struct {
	Services                  []domain.ServiceInstance
	PreferredServiceID        string
	DefaultTarget             string
	KeepTranslationParagraphs bool
	OCRService                *domain.ServiceInstance
	OCRTranslationService     *domain.ServiceInstance
	KeepOCRParagraphs         bool
	OCRAutoCopy               bool
	ReleaseCredentials        func()
}

type BeginCommand struct {
	Intent          domain.Intent
	SelectionTarget string
}

type SelectionReader interface {
	ReadSelection(ctx context.Context, target string) (string, error)
}

type CapturePipeline interface {
	Run(
		ctx context.Context,
		service domain.ServiceInstance,
		onRecognize func(domain.Image),
	) (domain.OCRResult, error)
}

type Translator interface {
	Translate(
		ctx context.Context,
		req domain.TranslateRequest,
		service domain.ServiceInstance,
		emit func(string),
	) (domain.Translation, error)
}

type TranslatorFactory func(service domain.ServiceInstance) (Translator, error)

type LanguageDetector interface {
	DetectLanguage(ctx context.Context, text string) (string, error)
}

type OCROutput interface {
	WriteClipboard(text string) error
	NotifyResult(ctx context.Context, id string, text string) error
	RemoveNotification(id string)
}

type Ports struct {
	Options     func() QueryOptions
	Selection   SelectionReader
	Capture     CapturePipeline
	Translators TranslatorFactory
	Detector    LanguageDetector
	Output      OCROutput
	Warmup      func(ctx context.Context, options QueryOptions, action domain.Action)
}

type Config struct {
	Ports
	Emit    func(domain.Event)
	Timeout time.Duration
}

type Coordinator struct {
	config  Config
	slots   chan struct{}
	workers sync.WaitGroup

	mu       sync.Mutex
	eventsMu sync.Mutex
	current  *task
	seq      atomic.Uint64
	closed   bool
}

type task struct {
	ref      domain.TaskRef
	snapshot domain.TaskSnapshot
	options  QueryOptions
	ctx      context.Context
	cancel   context.CancelFunc

	workers       int
	released      bool
	pendingEvents int
	partials      map[string]*strings.Builder
}

func New(config Config) *Coordinator {
	if config.Timeout <= 0 {
		config.Timeout = 60 * time.Second
	}
	return &Coordinator{
		config: config,
		slots:  make(chan struct{}, translationConcurrency),
	}
}

// Begin accepts a new action and cancels the previous current query.
func (c *Coordinator) Begin(command BeginCommand) domain.TaskRef {
	queryID := fmt.Sprintf("%d-%d", time.Now().UnixNano(), c.seq.Add(1))
	ref := domain.NewTaskRef(queryID)

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ref
	}
	c.workers.Add(1)
	c.mu.Unlock()

	options := QueryOptions{DefaultTarget: "zh-Hans", KeepTranslationParagraphs: true}
	if c.config.Options != nil {
		options = c.config.Options()
	}

	ctx, cancel := context.WithCancel(context.Background())
	snapshot := domain.TaskSnapshot{
		Ref:    ref,
		Action: command.Intent.Action,
		State:  "running",
		Phase:  initialPhase(command.Intent.Action),
		Source: command.Intent.Languages.Source,
		Target: command.Intent.Languages.Target,
	}
	if command.Intent.Action == domain.InputTranslate {
		snapshot.SourceText = strings.TrimSpace(command.Intent.Text)
	}
	next := &task{
		ref:      ref,
		snapshot: snapshot,
		options:  options,
		ctx:      ctx,
		cancel:   cancel,
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		cancel()
		if options.ReleaseCredentials != nil {
			options.ReleaseCredentials()
		}
		c.workers.Done()
		return ref
	}
	previous := c.current
	if previous != nil {
		previous.cancel()
	}
	c.current = next
	next.workers = 1
	c.mu.Unlock()

	if previous != nil {
		c.releaseIfDone(previous)
		if c.config.Output != nil {
			c.config.Output.RemoveNotification(previous.ref.QueryID)
		}
	}
	c.emit(domain.Event{Ref: ref, Kind: "phase", Phase: snapshot.Phase})
	if command.Intent.Action == domain.InputTranslate &&
		strings.TrimSpace(command.Intent.Text) == "" {
		c.workerDone(next)
		return ref
	}
	go c.prepare(next, command)
	return ref
}

func (c *Coordinator) prepare(t *task, command BeginCommand) {
	defer c.workerDone(t)
	switch command.Intent.Action {
	case domain.InputTranslate:
		c.prepareText(t, command.Intent.Text)
	case domain.SelectionTranslate:
		if c.config.Selection == nil {
			c.failTask(t, "selection_unavailable", "无法读取当前选区", false)
			return
		}
		text, err := c.config.Selection.ReadSelection(t.ctx, command.SelectionTarget)
		if err != nil {
			if errors.Is(err, domain.ErrNoSelection) {
				c.enterDraftPhase(t)
				return
			}
			c.failTaskFromError(t, err)
			return
		}
		text = textutil.FormatText(text, t.options.KeepTranslationParagraphs)
		if text == "" {
			c.enterDraftPhase(t)
			return
		}
		c.prepareFormattedText(t, text)
	case domain.ScreenshotTranslate:
		if !hasTranslations(t.options.Services) {
			c.failTask(t, "no_translation_service", "请先启用一个翻译服务", false)
			return
		}
		c.prepareScreenshot(t, false)
	case domain.ScreenshotOCR:
		c.prepareScreenshot(t, true)
	default:
		c.failTask(t, "invalid_action", "不支持的任务", false)
	}
}

func (c *Coordinator) prepareText(t *task, text string) {
	text = textutil.FormatText(text, t.options.KeepTranslationParagraphs)
	if text == "" {
		c.failTask(t, "empty_input", "请输入需要翻译的文字", false)
		return
	}
	c.prepareFormattedText(t, text)
}

func (c *Coordinator) prepareFormattedText(t *task, text string) {
	if !hasTranslations(t.options.Services) {
		c.failTask(t, "no_translation_service", "请先启用一个翻译服务", false)
		return
	}
	c.translate(t, text)
}

// enterDraftPhase switches a selection task with no readable text into the input draft state.
func (c *Coordinator) enterDraftPhase(t *task) {
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		snapshot.Phase = "draft"
		snapshot.SourceText = ""
	}) {
		return
	}
	c.emitPhase(t, "draft")
}

func (c *Coordinator) prepareScreenshot(t *task, ocrOnly bool) {
	if c.config.Capture == nil || t.options.OCRService == nil || !t.options.OCRService.Enabled {
		c.failTask(t, "ocr_unavailable", "请先选择一个可用的 OCR 服务", false)
		return
	}
	if c.config.Warmup != nil {
		c.config.Warmup(t.ctx, t.options, t.snapshot.Action)
	}
	result, err := c.config.Capture.Run(
		t.ctx,
		*t.options.OCRService,
		func(img domain.Image) { c.setOCRPhase(t, ocrOnly, img) },
	)
	if err != nil {
		c.failTaskFromError(t, err)
		return
	}
	text := textutil.FormatText(result.Text, t.options.KeepOCRParagraphs)
	if text == "" {
		c.failTask(t, "ocr_no_text", "截图中没有识别到文字", false)
		return
	}
	if ocrOnly {
		c.finishOCR(t, result, text)
		return
	}
	text = textutil.FormatText(text, t.options.KeepTranslationParagraphs)
	c.translate(t, text)
}

func (c *Coordinator) finishOCR(t *task, result domain.OCRResult, text string) {
	summary := &domain.OCRSummary{
		Text:        text,
		Blocks:      cloneOCRBlocks(result.Blocks),
		ImageWidth:  result.Image.Width,
		ImageHeight: result.Image.Height,
		Downscaled:  result.Downscaled,
	}
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		snapshot.SourceText = text
		snapshot.OCR = summary
		snapshot.Phase = "ocr"
	}) {
		return
	}
	preview := &domain.OCRPreview{
		Image:      result.Image,
		Text:       text,
		Blocks:     cloneOCRBlocks(result.Blocks),
		Downscaled: result.Downscaled,
	}
	copied := t.options.OCRAutoCopy && c.config.Output != nil && c.config.Output.WriteClipboard(text) == nil
	if c.finishOCRTask(t, preview) && !copied && c.config.Output != nil {
		_ = c.config.Output.NotifyResult(t.ctx, t.ref.QueryID, text)
	}
}

func (c *Coordinator) translate(t *task, text string) {
	source, target, err := c.chooseLanguages(t, text)
	if err != nil {
		c.failTaskFromError(t, err)
		return
	}
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		snapshot.SourceText = text
		snapshot.Source = source
		snapshot.Target = target
		snapshot.Phase = "translate"
		snapshot.Results = queuedResults(t.options.Services, t.options.PreferredServiceID)
	}) {
		return
	}
	c.emitPhase(t, "translate")

	for _, service := range t.options.Services {
		if !service.Enabled {
			continue
		}
		c.spawn(t, func() {
			c.runTranslation(t, service, domain.TranslateRequest{
				Text: text, Source: source, Target: target,
			})
		})
	}
}

func (c *Coordinator) chooseLanguages(t *task, text string) (string, string, error) {
	c.mu.Lock()
	source := normalizeLanguage(t.snapshot.Source)
	target := normalizeLanguage(t.snapshot.Target)
	c.mu.Unlock()
	if source == "" {
		source = "auto"
	}
	if source == "auto" {
		if c.config.Detector != nil {
			detected, err := c.config.Detector.DetectLanguage(t.ctx, text)
			if err != nil {
				return "", "", err
			}
			if detected = normalizeLanguage(detected); detected != "" && detected != "auto" && detected != "und" {
				source = detected
			}
		}
	}
	if source == "und" {
		return "", "", domain.NewFailureError(
			"language_unknown",
			"无法确定原文语言，请手动选择",
			false,
		)
	}
	if target == "" {
		target = normalizeLanguage(t.options.DefaultTarget)
		if target == "" || target == "zh-Hans" && strings.HasPrefix(source, "zh-") {
			target = "auto"
		}
	}
	if target == "auto" {
		target = "zh-Hans"
		if strings.HasPrefix(source, "zh-") {
			target = "en"
		}
	}
	return source, target, nil
}

func (c *Coordinator) runTranslation(
	t *task,
	service domain.ServiceInstance,
	req domain.TranslateRequest,
) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-t.ctx.Done():
		c.serviceDone(t, service, domain.ServiceResult{
			ServiceID: service.ID, ServiceName: service.Name, State: "canceled",
		})
		return
	}
	if c.config.Translators == nil {
		c.serviceFailed(t, service, "translator_unavailable", "翻译服务不可用")
		return
	}
	translator, err := c.config.Translators(service)
	if err != nil {
		c.serviceFailed(t, service, "provider_unavailable", "翻译服务配置不完整")
		return
	}
	requestCtx, cancel := context.WithTimeout(t.ctx, c.config.Timeout)
	defer cancel()
	result, err := translator.Translate(requestCtx, req, service, func(delta string) {
		c.onDelta(t, service.ID, delta)
	})
	if err != nil {
		if t.ctx.Err() != nil {
			c.serviceDone(t, service, domain.ServiceResult{
				ServiceID: service.ID, ServiceName: service.Name, State: "canceled",
			})
			return
		}
		failure := failureFromError(err)
		c.serviceDone(t, service, domain.ServiceResult{
			ServiceID:   service.ID,
			ServiceName: service.Name,
			State:       "failed",
			Error:       &failure,
		})
		return
	}
	if strings.TrimSpace(result.Text) == "" {
		c.serviceFailed(t, service, "empty_response", "翻译服务没有返回译文")
		return
	}
	c.serviceDone(t, service, domain.ServiceResult{
		ServiceID: service.ID, ServiceName: service.Name, State: "succeeded", Output: &result,
	})
}

func (c *Coordinator) serviceFailed(
	t *task,
	service domain.ServiceInstance,
	code string,
	message string,
) {
	failure := domain.Failure{Code: code, Message: message}
	c.serviceDone(t, service, domain.ServiceResult{
		ServiceID: service.ID, ServiceName: service.Name, State: "failed", Error: &failure,
	})
}

func (c *Coordinator) serviceDone(
	t *task,
	service domain.ServiceInstance,
	result domain.ServiceResult,
) {
	queue := domain.Event{}
	updated := false
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		for i := range snapshot.Results {
			if snapshot.Results[i].ServiceID != service.ID {
				continue
			}
			if partial := t.partials[service.ID]; partial != nil {
				result.PartialText = partial.String()
				delete(t.partials, service.ID)
			}
			snapshot.Results[i] = result
			t.pendingEvents++
			updated = true
			queue = domain.Event{
				Ref:       t.ref,
				Kind:      "service_done",
				ServiceID: service.ID,
				Result:    cloneResult(&snapshot.Results[i]),
			}
			break
		}
	}) {
		return
	}
	if !updated {
		return
	}
	c.eventsMu.Lock()
	c.emit(queue)
	c.eventsMu.Unlock()
	c.mu.Lock()
	t.pendingEvents--
	readyToFinish := t.pendingEvents == 0
	c.mu.Unlock()
	if readyToFinish {
		c.maybeFinishTranslation(t)
	}
}

func (c *Coordinator) onDelta(t *task, serviceID, delta string) {
	if delta == "" {
		return
	}
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		for i := range snapshot.Results {
			if snapshot.Results[i].ServiceID == serviceID {
				if snapshot.Results[i].State == "queued" {
					snapshot.Results[i].State = "streaming"
				}
				if t.partials == nil {
					t.partials = make(map[string]*strings.Builder)
				}
				partial := t.partials[serviceID]
				if partial == nil {
					partial = &strings.Builder{}
					t.partials[serviceID] = partial
				}
				partial.WriteString(delta)
			}
		}
	}) {
		return
	}
	c.emit(domain.Event{
		Ref: t.ref, Kind: "delta", ServiceID: serviceID, Delta: delta,
	})
}

func (c *Coordinator) maybeFinishTranslation(t *task) {
	c.mu.Lock()
	if c.current != t || isTerminal(t.snapshot.State) {
		c.mu.Unlock()
		return
	}
	succeeded := 0
	failed := 0
	for _, result := range t.snapshot.Results {
		switch result.State {
		case "succeeded":
			succeeded++
		case "failed", "canceled":
			failed++
		default:
			c.mu.Unlock()
			return
		}
	}
	state := "succeeded"
	if succeeded == 0 {
		state = "failed"
	} else if failed > 0 {
		state = "partial"
	}
	t.snapshot.State = state
	t.snapshot.Phase = "done"
	t.partials = nil
	snapshot := cloneTaskSnapshot(t)
	c.mu.Unlock()
	c.emit(domain.Event{Ref: t.ref, Kind: "task_done", Task: &snapshot})
}

func (c *Coordinator) setOCRPhase(t *task, ocrOnly bool, image domain.Image) {
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		snapshot.Phase = "ocr"
	}) {
		return
	}
	event := domain.Event{Ref: t.ref, Kind: "phase", Phase: "ocr"}
	if ocrOnly && len(image.PNG) > 0 {
		event.OCRPreview = &domain.OCRPreview{Image: image}
	}
	c.emit(event)
}

func (c *Coordinator) emitPhase(t *task, phase string) {
	c.emit(domain.Event{Ref: t.ref, Kind: "phase", Phase: phase})
}

func (c *Coordinator) failTask(t *task, code, message string, retryable bool) {
	failure := domain.Failure{Code: code, Message: message, Retryable: retryable}
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		snapshot.State = "failed"
		snapshot.Phase = "done"
		snapshot.Error = &failure
	}) {
		return
	}
	snapshot := c.snapshot(t)
	c.emit(domain.Event{Ref: t.ref, Kind: "task_done", Task: snapshot})
}

func (c *Coordinator) failTaskFromError(t *task, err error) {
	if errors.Is(err, ErrSelectionCanceled) || errors.Is(err, context.Canceled) {
		c.cancelTask(t)
		return
	}
	failure := failureFromError(err)
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		snapshot.State = "failed"
		snapshot.Phase = "done"
		snapshot.Error = &failure
	}) {
		return
	}
	snapshot := c.snapshot(t)
	c.emit(domain.Event{Ref: t.ref, Kind: "task_done", Task: snapshot})
}

func (c *Coordinator) cancelTask(t *task) {
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		snapshot.State = "canceled"
		snapshot.Phase = "done"
	}) {
		return
	}
	snapshot := c.snapshot(t)
	c.emit(domain.Event{Ref: t.ref, Kind: "task_done", Task: snapshot})
}

func (c *Coordinator) finishOCRTask(t *task, preview *domain.OCRPreview) bool {
	if !c.mutate(t, func(snapshot *domain.TaskSnapshot) {
		snapshot.State = "succeeded"
		snapshot.Phase = "done"
	}) {
		return false
	}
	snapshot := c.snapshot(t)
	c.emit(domain.Event{Ref: t.ref, Kind: "task_done", Task: snapshot, OCRPreview: preview})
	return true
}

// Cancel cancels the current task and marks it canceled once.
func (c *Coordinator) Cancel() {
	c.mu.Lock()
	t := c.current
	if t == nil {
		c.mu.Unlock()
		return
	}
	t.cancel()
	if isTerminal(t.snapshot.State) {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	c.cancelTask(t)
}

func (c *Coordinator) Snapshot() *domain.TaskSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current == nil {
		return nil
	}
	snapshot := cloneTaskSnapshot(c.current)
	return &snapshot
}

func (c *Coordinator) Close() {
	c.mu.Lock()
	c.closed = true
	t := c.current
	c.current = nil
	c.mu.Unlock()
	if t != nil {
		t.cancel()
		if c.config.Output != nil {
			c.config.Output.RemoveNotification(t.ref.QueryID)
		}
		c.releaseIfDone(t)
	}
	c.workers.Wait()
}

func (c *Coordinator) spawn(t *task, fn func()) {
	c.mu.Lock()
	if c.current != t || isTerminal(t.snapshot.State) {
		c.mu.Unlock()
		return
	}
	t.workers++
	c.workers.Add(1)
	c.mu.Unlock()
	go func() {
		defer c.workerDone(t)
		fn()
	}()
}

func (c *Coordinator) workerDone(t *task) {
	c.mu.Lock()
	t.workers--
	c.mu.Unlock()
	c.workers.Done()
	c.releaseIfDone(t)
}

func (c *Coordinator) releaseIfDone(t *task) {
	c.mu.Lock()
	if t.released || t.workers > 0 {
		c.mu.Unlock()
		return
	}
	t.released = true
	c.mu.Unlock()
	if t.options.ReleaseCredentials != nil {
		t.options.ReleaseCredentials()
	}
}

func (c *Coordinator) mutate(
	t *task,
	fn func(snapshot *domain.TaskSnapshot),
) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current != t || isTerminal(t.snapshot.State) {
		return false
	}
	fn(&t.snapshot)
	return true
}

func (c *Coordinator) snapshot(t *task) *domain.TaskSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	snapshot := cloneSnapshot(&t.snapshot)
	return &snapshot
}

func (c *Coordinator) emit(event domain.Event) {
	if c.config.Emit != nil {
		c.config.Emit(event)
	}
}

func failureFromError(err error) domain.Failure {
	var failureErr *domain.FailureError
	if errors.As(err, &failureErr) {
		return failureErr.Failure
	}
	switch {
	case errors.Is(err, domain.ErrPermissionDenied):
		return domain.Failure{Code: "permission_denied", Message: "请在系统设置中授予权限", Retryable: false}
	case errors.Is(err, ErrSelectionCanceled):
		return domain.Failure{Code: "selection_cancelled", Message: "已取消取词"}
	case errors.Is(err, domain.ErrCaptureFailed):
		return domain.Failure{Code: "capture_failed", Message: "没有取得完整截图", Retryable: true}
	case errors.Is(err, domain.ErrOCRNoText):
		return domain.Failure{Code: "ocr_no_text", Message: "截图中没有识别到文字", Retryable: false}
	case errors.Is(err, context.DeadlineExceeded):
		return domain.Failure{Code: "timeout", Message: "操作超时", Retryable: true}
	case errors.Is(err, context.Canceled):
		return domain.Failure{Code: "canceled", Message: "操作已取消"}
	default:
		return domain.Failure{Code: "operation_failed", Message: "操作失败", Retryable: true}
	}
}

var ErrSelectionCanceled = errors.New("selection canceled")

func initialPhase(action domain.Action) string {
	switch action {
	case domain.SelectionTranslate:
		return "selection"
	case domain.ScreenshotTranslate, domain.ScreenshotOCR:
		return "selection"
	default:
		return "draft"
	}
}

func hasTranslations(services []domain.ServiceInstance) bool {
	for _, service := range services {
		if service.Enabled {
			return true
		}
	}
	return false
}

func queuedResults(
	services []domain.ServiceInstance,
	preferredID string,
) []domain.ServiceResult {
	results := make([]domain.ServiceResult, 0, len(services))
	for _, service := range services {
		if !service.Enabled {
			continue
		}
		results = append(results, domain.ServiceResult{
			ServiceID:   service.ID,
			ServiceName: service.Name,
			Preferred:   service.ID == preferredID,
			State:       "queued",
		})
	}
	return results
}

func normalizeLanguage(language string) string {
	language = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(language), "_", "-"))
	switch language {
	case "zh", "zh-hans", "zh-cn", "zh-sg":
		return "zh-Hans"
	case "zh-hant", "zh-tw", "zh-hk", "zh-mo":
		return "zh-Hant"
	default:
		return language
	}
}

func isTerminal(state string) bool {
	switch state {
	case "succeeded", "partial", "failed", "canceled":
		return true
	default:
		return false
	}
}

func cloneSnapshot(source *domain.TaskSnapshot) domain.TaskSnapshot {
	clone := *source
	clone.Results = make([]domain.ServiceResult, len(source.Results))
	for i := range source.Results {
		clone.Results[i] = source.Results[i]
		clone.Results[i].PartialText = strings.Clone(source.Results[i].PartialText)
		if source.Results[i].Output != nil {
			output := *source.Results[i].Output
			clone.Results[i].Output = &output
		}
		if source.Results[i].Error != nil {
			failure := *source.Results[i].Error
			clone.Results[i].Error = &failure
		}
	}
	if source.OCR != nil {
		ocr := *source.OCR
		ocr.Blocks = cloneOCRBlocks(source.OCR.Blocks)
		clone.OCR = &ocr
	}
	if source.Error != nil {
		failure := *source.Error
		clone.Error = &failure
	}
	return clone
}

func cloneOCRBlocks(source []domain.OCRBlock) []domain.OCRBlock {
	if len(source) == 0 {
		return nil
	}
	blocks := make([]domain.OCRBlock, len(source))
	for i, block := range source {
		blocks[i] = block
		if block.Bounds != nil {
			bounds := *block.Bounds
			blocks[i].Bounds = &bounds
		}
		if block.Confidence != nil {
			confidence := *block.Confidence
			blocks[i].Confidence = &confidence
		}
	}
	return blocks
}

func cloneTaskSnapshot(task *task) domain.TaskSnapshot {
	snapshot := cloneSnapshot(&task.snapshot)
	for index := range snapshot.Results {
		partial := task.partials[snapshot.Results[index].ServiceID]
		if partial != nil {
			snapshot.Results[index].PartialText = strings.Clone(partial.String())
		}
	}
	return snapshot
}

func cloneResult(source *domain.ServiceResult) *domain.ServiceResult {
	clone := *source
	clone.PartialText = strings.Clone(source.PartialText)
	if source.Output != nil {
		output := *source.Output
		clone.Output = &output
	}
	if source.Error != nil {
		failure := *source.Error
		clone.Error = &failure
	}
	return &clone
}
