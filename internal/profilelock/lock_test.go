package profilelock

import (
	"path/filepath"
	"testing"
)

func TestProfileLockRejectsSecondOwnerAndReleases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.lock")

	first, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if first == nil {
		t.Fatal("first profile lock was not acquired")
	}
	second, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if second != nil {
		second.Close()
		t.Fatal("second profile lock should be rejected")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	third, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if third == nil {
		t.Fatal("profile lock should be available after release")
	}
	if err := third.Close(); err != nil {
		t.Fatal(err)
	}
}
