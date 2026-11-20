//go:build darwin

package globalhotkey

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo"
	"github.com/go-macos/hotkey"
)

type darwinRegistrar struct {
	mu      sync.Mutex
	hotkeys map[string]*hotkey.Hotkey
}

func New() Registrar {
	return &darwinRegistrar{
		hotkeys: make(map[string]*hotkey.Hotkey),
	}
}

func (r *darwinRegistrar) Register(accelerator string, action func()) error {
	combo, err := parseAccelerator(accelerator)
	if err != nil {
		return err
	}

	r.mu.Lock()
	if _, exists := r.hotkeys[accelerator]; exists {
		r.mu.Unlock()
		return fmt.Errorf("global shortcut %q is already registered", accelerator)
	}
	registered, err := hotkey.Register(combo, &hotkey.Options{Ladder: []hotkey.Modifier{}})
	if err != nil {
		r.mu.Unlock()
		return fmt.Errorf("register global shortcut %q: %w", accelerator, err)
	}
	r.hotkeys[accelerator] = registered
	r.mu.Unlock()

	go r.dispatch(registered, action)
	return nil
}

func (r *darwinRegistrar) Unregister(accelerator string) error {
	r.mu.Lock()
	registered := r.hotkeys[accelerator]
	delete(r.hotkeys, accelerator)
	r.mu.Unlock()
	if registered == nil {
		return nil
	}
	if err := registered.Close(); err != nil {
		return fmt.Errorf("unregister global shortcut %q: %w", accelerator, err)
	}
	return nil
}

func (r *darwinRegistrar) dispatch(registered *hotkey.Hotkey, action func()) {
	for range registered.C() {
		mygo.RunOnMain(action)
	}
}
