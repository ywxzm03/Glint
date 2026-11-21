//go:build darwin && integration

package globalhotkey

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestMain(m *testing.M) {
	if os.Getenv("GLINT_TEST_GLOBAL_HOTKEY") == "" {
		os.Exit(m.Run())
	}

	mygo.App.SetName("Glint Global Hotkey Test")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		registrar := New()
		const accelerator = "Alt+Shift+F12"
		if err := registrar.Register(accelerator, func() {}); err != nil {
			fmt.Fprintf(os.Stderr, "register shortcut: %v\n", err)
			os.Exit(1)
		}
		if !mygo.GlobalShortcut.IsRegistered(accelerator) {
			fmt.Fprintln(os.Stderr, "shortcut was not registered with MyGo")
			os.Exit(1)
		}
		if err := registrar.Unregister(accelerator); err != nil {
			fmt.Fprintf(os.Stderr, "unregister shortcut: %v\n", err)
			os.Exit(1)
		}
		if mygo.GlobalShortcut.IsRegistered(accelerator) {
			fmt.Fprintln(os.Stderr, "shortcut remained registered after unregister")
			os.Exit(1)
		}
		mygo.App.Quit()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestRegistrarUsesApplicationShortcutRegistry(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "GLINT_TEST_GLOBAL_HOTKEY=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("application shortcut registry: %v\n%s", err, output)
	}
}
