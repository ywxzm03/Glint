//go:build linux

package linux

import (
	"fmt"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

func openLibrary(names ...string) (uintptr, error) {
	var failures []string
	for _, name := range names {
		handle, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err == nil {
			return handle, nil
		}
		failures = append(failures, err.Error())
	}
	return 0, fmt.Errorf("cannot load %s: %s", names[0], strings.Join(failures, "; "))
}

func bindSymbol(lib uintptr, fn any, name string) error {
	symbol, err := purego.Dlsym(lib, name)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", name, err)
	}
	purego.RegisterFunc(fn, symbol)
	return nil
}

func pointerFromUintptr(pointer uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&pointer))
}
