package macos

import (
	"context"
	"sync"
)

type speechEvent struct {
	started bool
	done    bool
	err     error
}

type speechPlayback struct {
	utterance uintptr
	events    chan speechEvent
	started   bool
}

type speechPlaybackState struct {
	mu      sync.Mutex
	current *speechPlayback
}

func newSpeechPlaybackState() *speechPlaybackState {
	return &speechPlaybackState{}
}

func (s *speechPlaybackState) begin(utterance uintptr) (*speechPlayback, *speechPlayback) {
	s.mu.Lock()
	defer s.mu.Unlock()

	previous := s.current
	if previous != nil {
		previous.events <- speechEvent{done: true, err: context.Canceled}
	}
	current := &speechPlayback{
		utterance: utterance,
		events:    make(chan speechEvent, 4),
	}
	s.current = current
	return current, previous
}

func (s *speechPlaybackState) started(utterance uintptr) *speechPlayback {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.current.utterance != utterance || s.current.started {
		return nil
	}
	s.current.started = true
	s.current.events <- speechEvent{started: true}
	return s.current
}

func (s *speechPlaybackState) finished(utterance uintptr, err error) *speechPlayback {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finishLocked(utterance, err)
}

func (s *speechPlaybackState) fail(playback *speechPlayback, err error) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if playback == nil || s.current != playback {
		return false
	}
	s.finishLocked(playback.utterance, err)
	return true
}

func (s *speechPlaybackState) cancelCurrent(err error) *speechPlayback {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return nil
	}
	playback := s.current
	s.current = nil
	playback.events <- speechEvent{done: true, err: err}
	return playback
}

func (s *speechPlaybackState) finishLocked(utterance uintptr, err error) *speechPlayback {
	if s.current == nil || s.current.utterance != utterance {
		return nil
	}
	playback := s.current
	s.current = nil
	playback.events <- speechEvent{done: true, err: err}
	return playback
}
