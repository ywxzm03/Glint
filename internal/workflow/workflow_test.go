package workflow

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"glint/internal/domain"
)

func TestInputTranslationAggregatesResults(t *testing.T) {
	done := make(chan domain.Event, 1)
	translator := &fakeTranslator{
		results: map[string]result{
			"one": {translation: domain.Translation{Text: "你好", Target: "zh-Hans", Format: "plain"}},
			"two": {err: domain.NewFailureError("auth_failed", "鉴权失败", false)},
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

func TestTranslationResolvesAutomaticLanguagesAndHonorsAnExplicitTarget(t *testing.T) {
	for _, test := range []struct {
		name, source, target, wantSource, wantTarget string
	}{
		{"automatic source", "auto", "ja", "zh-Hans", "ja"},
		{"automatic target for Chinese", "zh-Hant", "auto", "zh-Hant", "en"},
		{"automatic target for Japanese", "ja", "auto", "ja", "zh-Hans"},
		{"explicit Chinese target", "zh-Hans", "zh-Hans", "zh-Hans", "zh-Hans"},
	} {
		t.Run(test.name, func(t *testing.T) {
			done := make(chan domain.Event, 1)
			coordinator := New(Config{
				Options: func() QueryOptions {
					return QueryOptions{DefaultTarget: "zh-Hans", Services: []domain.ServiceInstance{{ID: "one", Enabled: true}}}
				},
				Detector: fakeDetector{language: "zh-CN"},
				Translators: func(domain.ServiceInstance) (Translator, error) {
					return &fakeTranslator{results: map[string]result{"one": {translation: domain.Translation{Text: "Result"}}}}, nil
				},
				Emit: func(event domain.Event) {
					if event.Kind == "task_done" {
						done <- event
					}
				},
			})
			t.Cleanup(coordinator.Close)
			coordinator.Begin(BeginCommand{Intent: domain.Intent{
				Action: domain.InputTranslate, Text: "一段文本",
				Languages: domain.LanguageChoice{Source: test.source, Target: test.target},
			}})
			task := waitTask(t, done).Task
			if task.State != "succeeded" || task.Source != test.wantSource || task.Target != test.wantTarget {
				t.Fatalf("task = %+v, want %s to %s", task, test.wantSource, test.wantTarget)
			}
		})
	}
}

func TestTranslationLeavesAutomaticSourceForProviderWithoutDetector(t *testing.T) {
	done := make(chan domain.Event, 1)
	requests := make(chan domain.TranslateRequest, 1)
	translator := &fakeTranslator{
		requests: requests,
		results: map[string]result{
			"one": {translation: domain.Translation{Text: "Result", Target: "zh-Hans"}},
		},
	}
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				DefaultTarget: "zh-Hans",
				Services:      []domain.ServiceInstance{{ID: "one", Enabled: true}},
			}
		},
		Translators: func(domain.ServiceInstance) (Translator, error) {
			return translator, nil
		},
		Emit: func(event domain.Event) {
			if event.Kind == "task_done" {
				done <- event
			}
		},
	})
	t.Cleanup(coordinator.Close)
	coordinator.Begin(BeginCommand{Intent: domain.Intent{
		Action: domain.InputTranslate,
		Text:   "Hello",
		Languages: domain.LanguageChoice{
			Source: "auto",
			Target: "zh-Hans",
		},
	}})

	task := waitTask(t, done).Task
	if task == nil || task.State != "succeeded" || task.Source != "auto" {
		t.Fatalf("task = %+v", task)
	}
	request := <-requests
	if request.Source != "auto" || request.Target != "zh-Hans" {
		t.Fatalf("provider request = %+v", request)
	}
}

func TestEmptyInputTranslationStaysDraft(t *testing.T) {
	events := make(chan domain.Event, 1)
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				Services: []domain.ServiceInstance{
					{ID: "one", ProviderID: "fake", Name: "One", Enabled: true},
				},
				DefaultTarget: "zh-Hans",
			}
		},
		Emit: func(event domain.Event) {
			if event.Kind == "task_done" {
				events <- event
			}
		},
	})

	coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: domain.InputTranslate}})

	select {
	case event := <-events:
		t.Fatalf("empty draft completed unexpectedly: %+v", event)
	default:
	}
	snapshot := coordinator.Snapshot()
	if snapshot == nil || snapshot.State != "running" || snapshot.Phase != "draft" {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if len(snapshot.Results) != 0 {
		t.Fatalf("empty draft results = %+v", snapshot.Results)
	}
}

func TestScreenshotOCRWritesClipboardOnceWithoutTranslating(t *testing.T) {
	done := make(chan domain.Event, 1)
	output := &fakeOutput{}
	capture := &fakeCapture{
		text:       "第一行\r\n\r\n第二行",
		image:      domain.Image{PNG: []byte("png-bytes"), Width: 640, Height: 480},
		downscaled: true,
	}
	translatorCalls := 0
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				OCRService: &domain.ServiceInstance{
					ID: "volcengine-ocr", ProviderID: "volcengine-ocr", Enabled: true,
				},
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
	if event.OCRPreview == nil || string(event.OCRPreview.Image.PNG) != "png-bytes" ||
		event.OCRPreview.Text != "第一行\n第二行" || !event.OCRPreview.Downscaled {
		t.Fatalf("ocr preview = %+v", event.OCRPreview)
	}
	if event.Task.OCR == nil || event.Task.OCR.ImageWidth != 640 || !event.Task.OCR.Downscaled {
		t.Fatalf("ocr summary = %+v", event.Task.OCR)
	}
}

func TestScreenshotOCRShowsResultBeforeNotificationIsAuthorized(t *testing.T) {
	done := make(chan domain.Event, 1)
	notifying := make(chan struct{})
	authorization := make(chan struct{})
	output := &fakeOutput{notify: func() error {
		close(notifying)
		<-authorization
		return errors.New("notifications unavailable")
	}}
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{OCRService: &domain.ServiceInstance{ID: "ocr", Enabled: true}}
		},
		Capture: &fakeCapture{text: "recognized", image: domain.Image{PNG: []byte("png")}},
		Output:  output,
		Emit: func(event domain.Event) {
			if event.Kind == "task_done" {
				done <- event
			}
		},
	})
	defer coordinator.Close()
	defer close(authorization)
	coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: domain.ScreenshotOCR}})
	event := waitTask(t, done)
	if event.Task.State != "succeeded" || event.OCRPreview == nil || event.OCRPreview.Text != "recognized" {
		t.Fatalf("OCR result = %+v", event)
	}
	select {
	case <-notifying:
	case <-time.After(time.Second):
		t.Fatal("OCR notification was not requested")
	}
	if output.clipboardCalls != 0 || output.notifyCalls != 1 {
		t.Fatalf("OCR output = %+v", output)
	}
}

func TestScreenshotTranslateStopsWhenTranslationIsUnavailable(t *testing.T) {
	done := make(chan domain.Event, 1)
	capture := &fakeCapture{text: "text"}
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				OCRService: &domain.ServiceInstance{
					ID: "volcengine-ocr", ProviderID: "volcengine-ocr", Enabled: true,
				},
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

func TestCaptureFailurePreservesDeclaredRetryability(t *testing.T) {
	tests := []struct {
		name    string
		failure domain.Failure
	}{
		{
			name: "invalid selection",
			failure: domain.Failure{
				Code: "invalid_region", Message: "没有选中有效区域", Retryable: false,
			},
		},
		{
			name: "capture interrupted",
			failure: domain.Failure{
				Code: "capture_failed", Message: "没有取得完整截图", Retryable: true,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			done := make(chan domain.Event, 1)
			coordinator := New(Config{
				Options: func() QueryOptions {
					return QueryOptions{
						OCRService: &domain.ServiceInstance{
							ID: "ocr", ProviderID: domain.ProviderVolcengineOCR, Enabled: true,
						},
					}
				},
				Capture: &fakeCapture{
					err: domain.NewFailureError(
						test.failure.Code,
						test.failure.Message,
						test.failure.Retryable,
					),
				},
				Emit: func(event domain.Event) {
					if event.Kind == "task_done" {
						done <- event
					}
				},
			})
			t.Cleanup(coordinator.Close)

			coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: domain.ScreenshotOCR}})

			task := waitTask(t, done).Task
			if task == nil || task.Error == nil || *task.Error != test.failure {
				t.Fatalf("failure = %+v, want %+v", task, test.failure)
			}
		})
	}
}

func TestFailureFromErrorMapsCaptureSentinels(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want domain.Failure
	}{
		{
			name: "capture failed",
			err:  domain.ErrCaptureFailed,
			want: domain.Failure{
				Code: "capture_failed", Message: "没有取得完整截图", Retryable: true,
			},
		},
		{
			name: "ocr no text",
			err:  domain.ErrOCRNoText,
			want: domain.Failure{
				Code: "ocr_no_text", Message: "截图中没有识别到文字", Retryable: false,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := failureFromError(test.err); got != test.want {
				t.Fatalf("failure = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestInputTranslationStopsWhenNoServiceIsConfigured(t *testing.T) {
	done := make(chan domain.Event, 1)
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{DefaultTarget: "zh-Hans"}
		},
		Detector: fakeDetector{language: "en"},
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
	if event.Task == nil || event.Task.State != "failed" ||
		event.Task.Error == nil || event.Task.Error.Code != "no_translation_service" {
		t.Fatalf("task = %+v", event.Task)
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
				OCRService: &domain.ServiceInstance{
					ID: "volcengine-ocr", ProviderID: "volcengine-ocr", Enabled: true,
				},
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

func TestTranslationTimeoutIsRetryableFailure(t *testing.T) {
	done := make(chan domain.Event, 1)
	coordinator := New(Config{
		Timeout: 10 * time.Millisecond,
		Options: func() QueryOptions {
			return QueryOptions{
				Services: []domain.ServiceInstance{
					{ID: "slow", ProviderID: "fake", Name: "Slow", Enabled: true},
				},
				DefaultTarget: "zh-Hans",
			}
		},
		Detector: fakeDetector{language: "en"},
		Translators: func(domain.ServiceInstance) (Translator, error) {
			return deadlineTranslator{}, nil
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
	if event.Task == nil || len(event.Task.Results) != 1 {
		t.Fatalf("task = %+v", event.Task)
	}
	result := event.Task.Results[0]
	if result.State != "failed" || result.Error == nil ||
		result.Error.Code != "timeout" || !result.Error.Retryable {
		t.Fatalf("result = %+v", result)
	}
}

func TestStreamingSnapshotTracksPartialText(t *testing.T) {
	deltaSeen := make(chan struct{})
	releaseTranslator := make(chan struct{})
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				Services:      []domain.ServiceInstance{{ID: "stream", Name: "Stream", Enabled: true}},
				DefaultTarget: "zh-Hans",
			}
		},
		Detector: fakeDetector{language: "en"},
		Translators: func(domain.ServiceInstance) (Translator, error) {
			return streamingTranslator{release: releaseTranslator}, nil
		},
		Emit: func(event domain.Event) {
			if event.Kind == "delta" {
				close(deltaSeen)
			}
		},
	})
	t.Cleanup(coordinator.Close)
	defer close(releaseTranslator)

	coordinator.Begin(BeginCommand{Intent: domain.Intent{
		Action: domain.InputTranslate,
		Text:   "hello",
	}})
	<-deltaSeen

	snapshot := coordinator.Snapshot()
	if snapshot == nil || len(snapshot.Results) != 1 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	result := snapshot.Results[0]
	if result.State != "streaming" || result.PartialText != "part" {
		t.Fatalf("result = %+v", result)
	}
}

func TestTaskDoneIsEmittedAfterAllServiceDoneEvents(t *testing.T) {
	firstDone := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondReady := make(chan struct{})
	secondRelease := make(chan struct{})
	events := make(chan domain.Event, 8)
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				Services: []domain.ServiceInstance{
					{ID: "first", Name: "First", Enabled: true},
					{ID: "second", Name: "Second", Enabled: true},
				},
				DefaultTarget: "zh-Hans",
			}
		},
		Detector: fakeDetector{language: "en"},
		Translators: func(service domain.ServiceInstance) (Translator, error) {
			switch service.ID {
			case "first":
				return controlledTranslator{result: "one"}, nil
			case "second":
				close(secondReady)
				return controlledTranslator{result: "two", release: secondRelease}, nil
			default:
				return nil, nil
			}
		},
		Emit: func(event domain.Event) {
			events <- event
			if event.Kind == "service_done" && event.ServiceID == "first" {
				close(firstDone)
				<-releaseFirst
			}
		},
	})
	t.Cleanup(coordinator.Close)

	coordinator.Begin(BeginCommand{Intent: domain.Intent{
		Action: domain.InputTranslate,
		Text:   "hello",
	}})
	<-secondReady
	<-firstDone
	close(secondRelease)

	wait := time.NewTimer(30 * time.Millisecond)
waitForTaskDone:
	for {
		select {
		case event := <-events:
			if event.Kind == "task_done" {
				t.Fatal("task_done was emitted before the blocked service_done event finished")
			}
		case <-wait.C:
			break waitForTaskDone
		}
	}
	close(releaseFirst)

	order := make([]string, 0, 2)
	deadline := time.After(time.Second)
	for len(order) < 2 {
		select {
		case event := <-events:
			switch event.Kind {
			case "service_done":
				order = append(order, event.ServiceID)
			case "task_done":
				order = append(order, event.Kind)
			}
		case <-deadline:
			t.Fatalf("event order = %v", order)
		}
	}
	if order[len(order)-1] != "task_done" {
		t.Fatalf("event order = %v", order)
	}
	if order[0] != "second" {
		t.Fatalf("event order = %v", order)
	}
}

func TestCancelDuringSelectionEmitsCanceledOnce(t *testing.T) {
	started := make(chan struct{})
	done := make(chan domain.Event, 2)
	coordinator := New(Config{
		Selection: &blockingSelection{started: started},
		Emit: func(event domain.Event) {
			if event.Kind == "task_done" {
				done <- event
			}
		},
	})

	coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: domain.SelectionTranslate}})
	<-started
	coordinator.Cancel()

	event := waitTask(t, done)
	if event.Task == nil || event.Task.State != "canceled" {
		t.Fatalf("task = %+v", event.Task)
	}
	select {
	case extra := <-done:
		t.Fatalf("unexpected second terminal event: %+v", extra)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestCloseWaitsForActiveTranslationWorker(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	closed := make(chan struct{})
	coordinator := New(Config{
		Options: func() QueryOptions {
			return QueryOptions{
				Services:      []domain.ServiceInstance{{ID: "slow", Enabled: true}},
				DefaultTarget: "zh-Hans",
			}
		},
		Detector: fakeDetector{language: "en"},
		Translators: func(domain.ServiceInstance) (Translator, error) {
			return blockingTranslator{started: started, release: release}, nil
		},
	})

	coordinator.Begin(BeginCommand{Intent: domain.Intent{
		Action: domain.InputTranslate,
		Text:   "hello",
	}})
	<-started

	go func() {
		coordinator.Close()
		close(closed)
	}()

	select {
	case <-closed:
		t.Fatal("Close returned before the active worker exited")
	case <-time.After(30 * time.Millisecond):
	}

	close(release)
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close did not return after the worker exited")
	}
}

func TestCloseWaitsForOptionsAndReleasesAcquiredCredential(t *testing.T) {
	optionsStarted := make(chan struct{})
	releaseOptions := make(chan struct{})
	closed := make(chan struct{})
	released := make(chan struct{})
	coordinator := New(Config{
		Options: func() QueryOptions {
			close(optionsStarted)
			<-releaseOptions
			return QueryOptions{
				Services: []domain.ServiceInstance{{ID: "one", Enabled: true}},
				ReleaseCredentials: func() {
					close(released)
				},
			}
		},
	})

	go coordinator.Begin(BeginCommand{Intent: domain.Intent{
		Action: domain.InputTranslate,
		Text:   "hello",
	}})
	<-optionsStarted
	go func() {
		coordinator.Close()
		close(closed)
	}()

	select {
	case <-closed:
		t.Fatal("Close returned while options were still being acquired")
	case <-time.After(30 * time.Millisecond):
	}

	close(releaseOptions)
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("credential acquired by a closing task was not released")
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close did not return after options acquisition ended")
	}
}

func TestBeginAfterCloseDoesNotAcquireOptions(t *testing.T) {
	optionsCalls := 0
	coordinator := New(Config{
		Options: func() QueryOptions {
			optionsCalls++
			return QueryOptions{}
		},
	})
	coordinator.Close()

	coordinator.Begin(BeginCommand{Intent: domain.Intent{
		Action: domain.InputTranslate,
		Text:   "hello",
	}})

	if optionsCalls != 0 {
		t.Fatalf("options acquired after close: %d", optionsCalls)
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
	results  map[string]result
	requests chan<- domain.TranslateRequest
}

func (f *fakeTranslator) Translate(
	_ context.Context,
	req domain.TranslateRequest,
	service domain.ServiceInstance,
	emit func(string),
) (domain.Translation, error) {
	if f.requests != nil {
		f.requests <- req
	}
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

type deadlineTranslator struct{}

type streamingTranslator struct {
	release <-chan struct{}
}

func (t streamingTranslator) Translate(
	_ context.Context,
	_ domain.TranslateRequest,
	_ domain.ServiceInstance,
	emit func(string),
) (domain.Translation, error) {
	emit("part")
	<-t.release
	return domain.Translation{Text: "part"}, nil
}

type controlledTranslator struct {
	result  string
	release <-chan struct{}
}

func (t controlledTranslator) Translate(
	context.Context,
	domain.TranslateRequest,
	domain.ServiceInstance,
	func(string),
) (domain.Translation, error) {
	if t.release != nil {
		<-t.release
	}
	return domain.Translation{Text: t.result}, nil
}

type blockingTranslator struct {
	started chan struct{}
	release chan struct{}
}

func (t blockingTranslator) Translate(
	context.Context,
	domain.TranslateRequest,
	domain.ServiceInstance,
	func(string),
) (domain.Translation, error) {
	close(t.started)
	<-t.release
	return domain.Translation{Text: "done"}, nil
}

func (deadlineTranslator) Translate(
	ctx context.Context,
	_ domain.TranslateRequest,
	_ domain.ServiceInstance,
	_ func(string),
) (domain.Translation, error) {
	<-ctx.Done()
	return domain.Translation{}, context.DeadlineExceeded
}

type blockingSelection struct {
	started chan struct{}
}

func (s *blockingSelection) ReadSelection(
	ctx context.Context,
	_ string,
) (string, error) {
	close(s.started)
	<-ctx.Done()
	return "", ErrSelectionCanceled
}

func (f fakeDetector) DetectLanguage(context.Context, string) (string, error) {
	return f.language, f.err
}

type fakeCapture struct {
	text       string
	image      domain.Image
	downscaled bool
	err        error
	calls      int
}

func (f *fakeCapture) Run(
	_ context.Context,
	_ domain.ServiceInstance,
	onRecognize func(domain.Image),
) (domain.OCRResult, error) {
	f.calls++
	if onRecognize != nil && f.err == nil {
		onRecognize(f.image)
	}
	return domain.OCRResult{
		Image:      f.image,
		Text:       f.text,
		Downscaled: f.downscaled,
	}, f.err
}

type blockingCapture struct {
	started chan struct{}
	release chan struct{}
}

func (f *blockingCapture) Run(
	ctx context.Context,
	_ domain.ServiceInstance,
	_ func(domain.Image),
) (domain.OCRResult, error) {
	close(f.started)
	select {
	case <-f.release:
		return domain.OCRResult{Text: "stale"}, nil
	case <-ctx.Done():
		return domain.OCRResult{}, ctx.Err()
	}
}

func TestScreenshotWarmupRunsBeforeCaptureAndAttachesOCRImageOnlyForOCR(t *testing.T) {
	for _, tc := range []struct {
		name           string
		action         domain.Action
		wantPhaseImage bool
	}{
		{name: "screenshot OCR", action: domain.ScreenshotOCR, wantPhaseImage: true},
		{name: "screenshot translate", action: domain.ScreenshotTranslate, wantPhaseImage: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			warmed := make(chan domain.Action, 1)
			ocrPhase := make(chan domain.Event, 1)
			done := make(chan domain.Event, 1)
			capture := &fakeCapture{
				text:  "Recognized",
				image: domain.Image{PNG: []byte("png"), Width: 320, Height: 240},
			}
			ocrService := domain.ServiceInstance{ID: "ocr", ProviderID: domain.ProviderVolcengineOCR, Enabled: true}
			coordinator := New(Config{
				Ports: Ports{
					Options: func() QueryOptions {
						return QueryOptions{
							DefaultTarget: "zh-Hans",
							OCRService:    &ocrService,
							Services:      []domain.ServiceInstance{{ID: "deepl", ProviderID: domain.ProviderDeepL, Enabled: true}},
						}
					},
					Capture: capture,
					Translators: func(domain.ServiceInstance) (Translator, error) {
						return &fakeTranslator{results: map[string]result{"deepl": {translation: domain.Translation{Text: "已识别", Target: "zh-Hans"}}}}, nil
					},
					Warmup: func(_ context.Context, _ QueryOptions, action domain.Action) {
						if capture.calls != 0 {
							t.Errorf("Warmup called after Capture.Run started")
						}
						warmed <- action
					},
				},
				Emit: func(event domain.Event) {
					if event.Kind == "phase" && event.Phase == "ocr" {
						ocrPhase <- event
					}
					if event.Kind == "task_done" {
						done <- event
					}
				},
			})
			t.Cleanup(coordinator.Close)

			coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: tc.action}})
			if got := <-warmed; got != tc.action {
				t.Fatalf("warmed action = %v, want %v", got, tc.action)
			}
			phaseEvent := <-ocrPhase
			hasPhaseImage := phaseEvent.OCRPreview != nil && len(phaseEvent.OCRPreview.Image.PNG) > 0
			if hasPhaseImage != tc.wantPhaseImage {
				t.Fatalf("ocr phase image present = %v, want %v", hasPhaseImage, tc.wantPhaseImage)
			}
			waitTask(t, done)
		})
	}
}

type fakeSelectionReader struct {
	text string
	err  error
}

func (r fakeSelectionReader) ReadSelection(context.Context, string) (string, error) {
	return r.text, r.err
}

func TestSelectionWithoutReadableTextEntersDraftPhase(t *testing.T) {
	cases := []struct {
		name   string
		reader fakeSelectionReader
	}{
		{name: "no selection error", reader: fakeSelectionReader{err: domain.ErrNoSelection}},
		{name: "whitespace only selection", reader: fakeSelectionReader{text: "  \n\t  "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			draftPhase := make(chan domain.Event, 1)
			done := make(chan domain.Event, 1)
			coordinator := New(Config{
				Ports: Ports{
					Selection: tc.reader,
				},
				Emit: func(event domain.Event) {
					if event.Kind == "phase" && event.Phase == "draft" {
						draftPhase <- event
					}
					if event.Kind == "task_done" {
						done <- event
					}
				},
			})
			t.Cleanup(coordinator.Close)

			coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: domain.SelectionTranslate}})
			select {
			case <-draftPhase:
			case <-time.After(time.Second):
				t.Fatal("selection without readable text did not enter draft phase")
			}
			select {
			case event := <-done:
				t.Fatalf("selection draft fallback completed unexpectedly: %+v", event)
			case <-time.After(40 * time.Millisecond):
			}
			snapshot := coordinator.Snapshot()
			if snapshot == nil || snapshot.State != "running" || snapshot.Phase != "draft" ||
				snapshot.Error != nil || len(snapshot.Results) != 0 || snapshot.SourceText != "" {
				t.Fatalf("snapshot = %+v, want clean draft task", snapshot)
			}
		})
	}
}

func TestSelectionPermissionErrorStillFailsTask(t *testing.T) {
	done := make(chan domain.Event, 1)
	coordinator := New(Config{
		Ports: Ports{
			Selection: fakeSelectionReader{err: domain.ErrPermissionDenied},
		},
		Emit: func(event domain.Event) {
			if event.Kind == "task_done" {
				done <- event
			}
		},
	})
	t.Cleanup(coordinator.Close)

	coordinator.Begin(BeginCommand{Intent: domain.Intent{Action: domain.SelectionTranslate}})
	event := waitTask(t, done)
	if event.Task == nil || event.Task.State != "failed" ||
		event.Task.Error == nil || event.Task.Error.Code != "permission_denied" {
		t.Fatalf("task = %+v, want permission_denied failure", event.Task)
	}
}

type fakeOutput struct {
	clipboardCalls int
	clipboardText  string
	notifyCalls    int
	notify         func() error
}

func (f *fakeOutput) WriteClipboard(text string) error {
	f.clipboardCalls++
	f.clipboardText = text
	return nil
}

func (f *fakeOutput) NotifyResult(context.Context, string, string) error {
	f.notifyCalls++
	if f.notify != nil {
		return f.notify()
	}
	return nil
}

func (f *fakeOutput) RemoveNotification(string) {}
