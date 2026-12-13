package macos

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSpeechPlaybackWaitsForDelegateStart(t *testing.T) {
	state := newSpeechPlaybackState()
	playback, _ := state.begin(41)

	select {
	case event := <-playback.events:
		t.Fatalf("event before start: %+v", event)
	default:
	}

	if current := state.started(41); current != playback {
		t.Fatal("start did not select the playback")
	}
	event := <-playback.events
	if !event.started || event.err != nil || event.done {
		t.Fatalf("start event = %+v", event)
	}
	if current := state.started(41); current != nil {
		t.Fatal("duplicate start was reported")
	}

	state.finished(41, nil)
	event = <-playback.events
	if !event.done || event.err != nil {
		t.Fatalf("finish event = %+v", event)
	}
}

func TestSpeechPlaybackReportsStartupFailure(t *testing.T) {
	state := newSpeechPlaybackState()
	playback, _ := state.begin(41)
	want := errors.New("playback failed")

	state.fail(playback, want)
	event := <-playback.events
	if !event.done || !errors.Is(event.err, want) {
		t.Fatalf("failure event = %+v", event)
	}
}

func TestSpeechPlaybackIgnoresStaleCompletion(t *testing.T) {
	state := newSpeechPlaybackState()
	previous, _ := state.begin(41)
	state.started(41)
	assertSpeechEvent(t, <-previous.events, true, false, nil)

	current, _ := state.begin(42)
	state.started(42)
	assertSpeechEvent(t, <-current.events, true, false, nil)
	state.finished(41, nil)

	select {
	case event := <-current.events:
		t.Fatalf("stale finish changed current playback: %+v", event)
	case <-time.After(20 * time.Millisecond):
	}

	state.finished(42, nil)
	event := <-current.events
	if !event.done || event.err != nil {
		t.Fatalf("current finish event = %+v", event)
	}

	select {
	case event := <-previous.events:
		if event.done && errors.Is(event.err, context.Canceled) {
			return
		}
		t.Fatalf("replaced playback event = %+v", event)
	default:
		t.Fatal("replaced playback was not canceled")
	}
}

func assertSpeechEvent(t *testing.T, event speechEvent, started, done bool, err error) {
	t.Helper()
	if event.started != started || event.done != done || !errors.Is(event.err, err) {
		t.Fatalf("event = %+v, want started=%v done=%v err=%v", event, started, done, err)
	}
}
