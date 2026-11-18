package workflow

import (
	"context"
	"sync"
	"testing"
	"time"

	"glint/internal/domain"
	"glint/internal/providers"
)

func TestInputTranslationAggregatesResults(t *testing.T) {
	done := make(chan domain.Event, 1)
	translator := &fakeTranslator{
		results: map[string]result{
			"one": {translation: domain.Translation{Text: "你好", Target: "zh-Hans", Format: "plain"}},
			"two": {err: providers.NewError("auth_failed", "鉴权失败", false)},
		},
	}
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				Services: []domain.ServiceInstance{
					{ID: "one", ProviderID: "fake", Name: "One", Enabled: true},
					{ID: "two", ProviderID: "fake", Name: "Two", Enabled: true},
				},
				DefaultTarget: "zh-Hans",
			}
		},
		Detector: fakeDetector{language: "en"},
		Translators: func(domain.ServiceInstance) (Translator, error) {
			return translator, nil
		},
		Emit: func(event domain.Event) {
			if event.Kind == "task_done" {
				done <- event
			}
		},
	})

	coordinator.Begin(BeginCommand{Intent: domain.Intent{
		Action: domain.InputTranslate,
		Text:   "Hello",
	}})

	event := waitTask(t, done)
	task := event.Task
	if task == nil || task.State != "partial" || task.Target != "zh-Hans" {
		t.Fatalf("task = %+v", task)
	}
	if len(task.Results) != 2 || task.Results[0].State != "succeeded" ||
		task.Results[1].State != "failed" {
		t.Fatalf("results = %+v", task.Results)
	}
}

func TestScreenshotOCRWritesClipboardOnceWithoutTranslating(t *testing.T) {
	done := make(chan domain.Event, 1)
	output := &fakeOutput{}
	capture := &fakeCapture{text: "第一行\r\n\r\n第二行"}
	translatorCalls := 0
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				OCRService:        &domain.ServiceInstance{ID: "vision", ProviderID: "vision", Enabled: true},
				OCRLanguage:       "auto",
				OCRAutoCopy:       true,
				KeepOCRParagraphs: false,
			}
		},
		Capture: capture,
		Output:  output,
		Translators: func(domain.ServiceInstance) (Translator, error) {
			translatorCalls++
			return &fakeTranslator{}, nil
		},
		Emit: func(event domain.Event) {
			if event.Kind == "task_done" {
				done <- event
			}
		},
	})

	coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: domain.ScreenshotOCR}})

	event := waitTask(t, done)
	if event.Task == nil || event.Task.State != "succeeded" || event.Task.SourceText != "第一行\n第二行" {
		t.Fatalf("task = %+v", event.Task)
	}
	if translatorCalls != 0 || output.clipboardCalls != 1 || output.clipboardText != "第一行\n第二行" {
		t.Fatalf("translator=%d output=%+v", translatorCalls, output)
	}
}

func TestScreenshotTranslateStopsWhenTranslationIsUnavailable(t *testing.T) {
	done := make(chan domain.Event, 1)
	capture := &fakeCapture{text: "text"}
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				OCRService: &domain.ServiceInstance{ID: "vision", ProviderID: "vision", Enabled: true},
			}
		},
		Capture: capture,
		Emit: func(event domain.Event) {
			if event.Kind == "task_done" {
				done <- event
			}
		},
	})

	coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: domain.ScreenshotTranslate}})

	event := waitTask(t, done)
	if event.Task == nil || event.Task.State != "failed" ||
		event.Task.Error == nil || event.Task.Error.Code != "no_translation_service" {
		t.Fatalf("task = %+v", event.Task)
	}
	if capture.calls != 0 {
		t.Fatalf("capture calls = %d", capture.calls)
	}
}

func TestSupersededTaskCannotUpdateCurrentTask(t *testing.T) {
	captureStarted := make(chan struct{})
	releaseCapture := make(chan struct{})
	done := make(chan domain.Event, 1)
	var mu sync.Mutex
	var doneCount int
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				Services: []domain.ServiceInstance{
					{ID: "one", ProviderID: "fake", Name: "One", Enabled: true},
				},
				OCRService:    &domain.ServiceInstance{ID: "vision", ProviderID: "vision", Enabled: true},
				DefaultTarget: "zh-Hans",
			}
		},
		Detector: fakeDetector{language: "en"},
		Capture: &blockingCapture{
			started: captureStarted,
			release: releaseCapture,
		},
		Translators: func(domain.ServiceInstance) (Translator, error) {
			return &fakeTranslator{results: map[string]result{
				"one": {translation: domain.Translation{Text: "新结果", Target: "zh-Hans", Format: "plain"}},
			}}, nil
		},
		Emit: func(event domain.Event) {
			if event.Kind != "task_done" {
				return
			}
			mu.Lock()
			doneCount++
			count := doneCount
			mu.Unlock()
			if count == 1 {
				done <- event
			}
		},
	})

	coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: domain.ScreenshotTranslate}})
	<-captureStarted
	coordinator.Begin(BeginCommand{Intent: domain.Intent{
		Action: domain.InputTranslate,
		Text:   "new",
	}})
	waitTask(t, done)
	close(releaseCapture)

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		snapshot := coordinator.Snapshot()
		if snapshot == nil || snapshot.SourceText != "new" {
			t.Fatalf("snapshot changed by stale task: %+v", snapshot)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitTask(t *testing.T, events <-chan domain.Event) domain.Event {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for task_done")
		return domain.Event{}
	}
}

type result struct {
	translation domain.Translation
	err         error
}

type fakeTranslator struct {
	results map[string]result
}

func (f *fakeTranslator) Translate(
	_ context.Context,
	req domain.TranslateRequest,
	service domain.ServiceInstance,
	emit func(string),
) (domain.Translation, error) {
	if emit != nil {
		emit(req.Text)
	}
	out := f.results[service.ID]
	return out.translation, out.err
}

type fakeDetector struct {
	language string
	err      error
}

func (f fakeDetector) DetectLanguage(context.Context, string) (string, error) {
	return f.language, f.err
}

type fakeCapture struct {
	text  string
	err   error
	calls int
}

func (f *fakeCapture) Run(
	context.Context,
	domain.ServiceInstance,
	string,
	func(),
) (domain.OCRResult, error) {
	f.calls++
	return domain.OCRResult{Text: f.text}, f.err
}

type blockingCapture struct {
	started chan struct{}
	release chan struct{}
}

func (f *blockingCapture) Run(
	ctx context.Context,
	_ domain.ServiceInstance,
	_ string,
	_ func(),
) (domain.OCRResult, error) {
	close(f.started)
	select {
	case <-f.release:
		return domain.OCRResult{Text: "stale"}, nil
	case <-ctx.Done():
		return domain.OCRResult{}, ctx.Err()
	}
}

type fakeOutput struct {
	clipboardCalls int
	clipboardText  string
	notifyCalls    int
}

func (f *fakeOutput) WriteClipboard(text string) error {
	f.clipboardCalls++
	f.clipboardText = text
	return nil
}

func (f *fakeOutput) NotifyResult(context.Context, string, string) error {
	f.notifyCalls++
	return nil
}

func (f *fakeOutput) RemoveNotification(string) {}
