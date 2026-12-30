package main

import (
	"strings"
	"sync"
	"time"

	"glint/internal/domain"
	"glint/internal/preview"
	"glint/internal/workflow"

	"github.com/egoist/mygo/ui"
)

type translationUI interface {
	updateTranslation(func())
	hideSettings()
	hideTranslation()
	hideOCRResult()
	ocrWindowFocused() bool
	pinOCRResult()
	retainOCRForTranslation()
	showTranslation()
	showOCRPending(domain.Image, *ui.Bitmap)
	showOCRResult(domain.OCRPreview, *ui.Bitmap)
	showOCRFailure(domain.Failure)
	resetTranslationSize()
	startTranslationResizeAnimation()
}

type ocrBitmapPredecode struct {
	ref    domain.TaskRef
	done   chan struct{}
	bitmap *ui.Bitmap
}

type translationController struct {
	model            *preview.Model
	ui               translationUI
	selectionTarget  func() string
	workflow         *workflow.Coordinator
	selectionFromOCR bool

	ocrDecodeMu sync.Mutex
	ocrDecode   *ocrBitmapPredecode
}

var _ translationActions = (*translationController)(nil)

func newTranslationController(
	model *preview.Model,
	ui translationUI,
	selectionTarget func() string,
	ports workflow.Ports,
) *translationController {
	controller := &translationController{
		model:           model,
		ui:              ui,
		selectionTarget: selectionTarget,
	}
	controller.workflow = workflow.New(workflow.Config{
		Ports: ports,
		Emit:  controller.handleEvent,
	})
	model.OnSubmit = controller.SubmitInput
	model.OnLookupWord = controller.LookupWord
	model.OnOCRRetry = controller.OpenScreenshotOCR
	return controller
}

func (c *translationController) Close() {
	c.clearOCRBitmapDecode()
	c.workflow.Close()
}

func (c *translationController) OpenInput() {
	c.selectionFromOCR = false
	c.model.PrepareInputTranslation()
	c.ui.resetTranslationSize()
	c.ui.showTranslation()
	c.begin(workflow.BeginCommand{Intent: domain.Intent{Action: domain.InputTranslate}})
	c.ui.startTranslationResizeAnimation()
}

func (c *translationController) OpenSelection() {
	target := c.selectionTarget()
	fromOCR := c.ui.ocrWindowFocused()
	c.ui.hideSettings()
	c.ui.hideTranslation()
	c.model.PrepareExternalTranslation()
	c.ui.resetTranslationSize()
	c.selectionFromOCR = fromOCR
	c.begin(workflow.BeginCommand{
		Intent:          domain.Intent{Action: domain.SelectionTranslate},
		SelectionTarget: target,
	})
}

func (c *translationController) OpenScreenshotTranslation() {
	c.startScreenshot(domain.ScreenshotTranslate)
}

func (c *translationController) OpenScreenshotOCR() {
	c.startScreenshot(domain.ScreenshotOCR)
}

func (c *translationController) startScreenshot(action domain.Action) {
	c.selectionFromOCR = false
	c.clearOCRBitmapDecode()
	c.ui.hideSettings()
	c.ui.hideTranslation()
	if action == domain.ScreenshotOCR {
		c.model.ClearOCRResult()
		c.ui.hideOCRResult()
	} else {
		c.model.PrepareExternalTranslation()
	}
	c.begin(workflow.BeginCommand{Intent: domain.Intent{Action: action}})
}

func (c *translationController) begin(command workflow.BeginCommand) {
	if command.Intent.Action != domain.ScreenshotOCR {
		command.Intent.Languages = c.model.TranslationLanguages()
	}
	c.workflow.Begin(command)
}

func (c *translationController) SubmitInput(text string) {
	c.selectionFromOCR = false
	c.model.ShowDemo = false
	c.model.ResetTask()
	c.ui.resetTranslationSize()
	c.begin(workflow.BeginCommand{
		Intent: domain.Intent{Action: domain.InputTranslate, Text: text},
	})
}

func (c *translationController) LookupWord(text string) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return
	}
	c.selectionFromOCR = false
	c.model.PrepareLookup(trimmed)
	c.ui.resetTranslationSize()
	c.ui.showTranslation()
	c.begin(workflow.BeginCommand{
		Intent: domain.Intent{Action: domain.InputTranslate, Text: trimmed},
	})
	c.ui.startTranslationResizeAnimation()
}

func (c *translationController) Cancel() {
	c.clearOCRBitmapDecode()
	c.workflow.Cancel()
}

func (c *translationController) startOCRBitmapDecode(ref domain.TaskRef, image domain.Image) {
	job := &ocrBitmapPredecode{
		ref:  ref,
		done: make(chan struct{}),
	}
	c.ocrDecodeMu.Lock()
	c.ocrDecode = job
	c.ocrDecodeMu.Unlock()
	go func() {
		bitmap, err := preview.DecodeOCRPreviewBitmap(image.PNG)
		if err == nil {
			job.bitmap = bitmap
		}
		close(job.done)
		if err != nil || bitmap == nil {
			return
		}
		c.ui.updateTranslation(func() {
			task := c.workflow.Snapshot()
			if task == nil || task.Ref != ref ||
				task.Action != domain.ScreenshotOCR ||
				task.State != "running" || task.Phase != "ocr" {
				return
			}
			c.ui.showOCRPending(image, bitmap)
		})
	}()
}

func (c *translationController) takeOCRBitmap(ref domain.TaskRef) *ui.Bitmap {
	c.ocrDecodeMu.Lock()
	job := c.ocrDecode
	if job != nil && job.ref == ref {
		c.ocrDecode = nil
	} else {
		job = nil
	}
	c.ocrDecodeMu.Unlock()
	if job == nil {
		return nil
	}
	<-job.done
	return job.bitmap
}

func (c *translationController) clearOCRBitmapDecode() {
	c.ocrDecodeMu.Lock()
	c.ocrDecode = nil
	c.ocrDecodeMu.Unlock()
}

func (c *translationController) handleEvent(event domain.Event) {
	switch event.Kind {
	case "phase":
		if event.Phase == "selection" {
			return
		}
		if event.Phase == "ocr" && event.OCRPreview != nil && len(event.OCRPreview.Image.PNG) > 0 {
			c.startOCRBitmapDecode(event.Ref, event.OCRPreview.Image)
			return
		}
	case "delta", "service_done", "task_done":
	default:
		return
	}

	var predecoded *ui.Bitmap
	if event.Kind == "task_done" {
		if event.OCRPreview != nil && len(event.OCRPreview.Image.PNG) > 0 {
			predecoded = c.takeOCRBitmap(event.Ref)
		} else {
			c.clearOCRBitmapDecode()
		}
	}

	c.ui.updateTranslation(func() {
		now := time.Now()
		if c.model.Task != nil && c.model.Task.Ref == event.Ref {
			switch event.Kind {
			case "delta":
				if c.model.ApplyDelta(event.ServiceID, event.Delta, now) {
					c.ui.startTranslationResizeAnimation()
					return
				}
			case "service_done":
				if event.Result != nil && c.model.ApplyServiceResult(*event.Result, now) {
					c.ui.startTranslationResizeAnimation()
					return
				}
			}
		}

		task := event.Task
		if task == nil {
			task = c.workflow.Snapshot()
		}
		if task == nil || task.Ref != event.Ref {
			return
		}
		c.model.SetTask(task, now)
		if task.Action != domain.InputTranslate && task.SourceText != "" &&
			(event.Phase == "translate" || event.Kind == "task_done") {
			c.model.SetDraft(task.SourceText)
		}
		if shouldPresentOCRResult(event, task) {
			c.ui.showOCRResult(*event.OCRPreview, predecoded)
		} else if event.Kind == "task_done" && task.Action == domain.ScreenshotOCR {
			if task.State == "failed" && task.Error != nil && c.model.HasOCRResult() {
				c.ui.showOCRFailure(*task.Error)
			} else if task.State == "canceled" && c.model.IsOCRRecognizing() {
				c.ui.hideOCRResult()
			}
		}
		c.ui.startTranslationResizeAnimation()
		if task.Action == domain.SelectionTranslate || task.Action == domain.ScreenshotTranslate {
			if event.Phase == "translate" ||
				(task.Action == domain.SelectionTranslate && event.Phase == "draft") ||
				(task.Action == domain.ScreenshotTranslate && event.Phase == "ocr" && task.State == "running") ||
				event.Kind == "task_done" && len(task.Results) == 0 && task.Error != nil {
				if task.Action == domain.SelectionTranslate && c.selectionFromOCR {
					if event.Phase != "draft" {
						if event.Phase == "translate" && c.model.Config.OCRPinOnSelectionTranslate {
							c.ui.pinOCRResult()
						} else {
							c.ui.retainOCRForTranslation()
						}
					}
					c.selectionFromOCR = false
				}
				c.ui.showTranslation()
			}
		}
	})
}

func shouldPresentOCRResult(event domain.Event, task *domain.TaskSnapshot) bool {
	return event.Kind == "task_done" &&
		task.Action == domain.ScreenshotOCR &&
		task.State == "succeeded" &&
		event.OCRPreview != nil &&
		len(event.OCRPreview.Image.PNG) > 0
}
