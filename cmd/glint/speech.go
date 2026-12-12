package main

import (
	"context"
	"errors"
	"log"
)

func (a *appWindow) startSpeech(text, language string, started func(), finished func(error)) {
	if a.speechCancel != nil {
		a.speechCancel()
	}
	parent, release, ok := a.beginOperation(0)
	if !ok {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	a.speechCancel = cancel

	speaker := a.runtime.Speech
	detector := a.runtime.Ports.Detector
	go func() {
		defer release()
		if language == "auto" && detector != nil {
			if detected, err := detector.DetectLanguage(ctx, text); err == nil {
				language = detected
			}
		}
		err := speaker.Speak(ctx, text, language, started)
		if errors.Is(err, context.Canceled) {
			return
		}
		if err != nil {
			log.Printf("speak translation: %v", err)
		}
		finished(err)
	}()
}
