//go:build darwin

package macos

import (
	"context"
	"iter"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

var (
	speechClassOnce sync.Once
	speechClassErr  error
	speechRegistry  = struct {
		sync.Mutex
		players map[objc.ID]*speechPlayer
	}{players: map[objc.ID]*speechPlayer{}}
)

type speechPlayer struct {
	mu          sync.Mutex
	state       *speechPlaybackState
	synthesizer objc.ID
	delegate    objc.ID
}

func (m *nativeMacOS) Speak(
	ctx context.Context,
	text string,
	language string,
) iter.Seq2[bool, error] {
	return func(yield func(bool, error) bool) {
		if strings.TrimSpace(text) == "" {
			yield(false, ErrSpeechPlayback)
			return
		}

		playback, err := m.speech.play(text, language)
		if err != nil {
			yield(false, err)
			return
		}

		timeout := time.AfterFunc(8*time.Second, func() {
			if m.speech.fail(playback, ErrSpeechPlayback) {
				m.speech.stopSynthesizer()
			}
		})
		defer timeout.Stop()

		for {
			select {
			case <-ctx.Done():
				m.speech.cancel(playback, ctx.Err())
				yield(false, ctx.Err())
				return
			case event := <-playback.events:
				switch {
				case event.started:
					timeout.Stop()
					if !yield(true, nil) {
						m.speech.cancel(playback, context.Canceled)
						return
					}
				case event.done:
					yield(false, event.err)
					return
				}
			}
		}
	}
}

func (p *speechPlayer) play(text, language string) (*speechPlayback, error) {
	var (
		playback *speechPlayback
		previous *speechPlayback
		failure  error
	)
	runSpeechOnMain(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if failure = p.ensureLocked(); failure != nil {
			return
		}
		utterance := send(
			send(class("AVSpeechUtterance"), "alloc"),
			"initWithString:",
			nsString(text),
		)
		defer release(utterance)

		voice := send(
			class("AVSpeechSynthesisVoice"),
			"voiceWithLanguage:",
			nsString(language),
		)
		if voice == 0 {
			voice = send(class("AVSpeechSynthesisVoice"), "voiceWithLanguage:", objc.ID(0))
		}
		send(utterance, "setVoice:", voice)

		playback, previous = p.state.begin(uintptr(utterance))
		if previous != nil {
			send(p.synthesizer, "stopSpeakingAtBoundary:", int64(0))
		}
		send(p.synthesizer, "speakUtterance:", utterance)
	})
	return playback, failure
}

func (p *speechPlayer) ensureLocked() error {
	if p.synthesizer != 0 {
		return nil
	}
	speechClassOnce.Do(func() {
		protocols := []*objc.Protocol(nil)
		if protocol := objc.GetProtocol("AVSpeechSynthesizerDelegate"); protocol != nil {
			protocols = append(protocols, protocol)
		}
		speechClass, err := objc.RegisterClass(
			"GlintSpeechSynthesizerDelegate",
			objc.GetClass("NSObject"),
			protocols,
			nil,
			[]objc.MethodDef{
				{
					Cmd: sel("speechSynthesizer:didStartSpeechUtterance:"),
					Fn:  speechDidStart,
				},
				{
					Cmd: sel("speechSynthesizer:didFinishSpeechUtterance:"),
					Fn:  speechDidFinish,
				},
				{
					Cmd: sel("speechSynthesizer:didCancelSpeechUtterance:"),
					Fn:  speechDidCancel,
				},
			},
		)
		if err != nil {
			speechClassErr = err
			return
		}
		_ = speechClass
	})
	if speechClassErr != nil {
		return speechClassErr
	}

	p.state = newSpeechPlaybackState()
	p.synthesizer = send(
		send(class("AVSpeechSynthesizer"), "alloc"),
		"init",
	)
	p.delegate = send(
		send(class("GlintSpeechSynthesizerDelegate"), "alloc"),
		"init",
	)
	send(p.synthesizer, "setDelegate:", p.delegate)
	speechRegistry.Lock()
	speechRegistry.players[p.synthesizer] = p
	speechRegistry.Unlock()
	return nil
}

func (p *speechPlayer) fail(playback *speechPlayback, err error) bool {
	if p.state == nil {
		return false
	}
	return p.state.fail(playback, err)
}

func (p *speechPlayer) cancel(playback *speechPlayback, err error) {
	if p.state == nil || !p.state.fail(playback, err) {
		return
	}
	p.stopSynthesizer()
}

func (p *speechPlayer) stop() {
	runSpeechOnMain(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.state == nil {
			return
		}
		p.state.cancelCurrent(context.Canceled)
		send(p.synthesizer, "stopSpeakingAtBoundary:", int64(0))
	})
}

func (p *speechPlayer) stopSynthesizer() {
	runSpeechOnMain(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		send(p.synthesizer, "stopSpeakingAtBoundary:", int64(0))
	})
}

func speechPlayerFor(synthesizer objc.ID) *speechPlayer {
	speechRegistry.Lock()
	defer speechRegistry.Unlock()
	return speechRegistry.players[synthesizer]
}

func runSpeechOnMain(fn func()) {
	ran := false
	mygo.RunOnMain(func() {
		ran = true
		fn()
	})
	if !ran {
		withPool(fn)
	}
}

func speechDidStart(_ objc.ID, _ objc.SEL, synthesizer, utterance objc.ID) {
	if player := speechPlayerFor(synthesizer); player != nil {
		player.state.started(uintptr(utterance))
	}
}

func speechDidFinish(_ objc.ID, _ objc.SEL, synthesizer, utterance objc.ID) {
	if player := speechPlayerFor(synthesizer); player != nil {
		player.state.finished(uintptr(utterance), nil)
	}
}

func speechDidCancel(_ objc.ID, _ objc.SEL, synthesizer, utterance objc.ID) {
	if player := speechPlayerFor(synthesizer); player != nil {
		player.state.finished(uintptr(utterance), ErrSpeechPlayback)
	}
}
