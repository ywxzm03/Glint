//go:build darwin

package globalhotkey

import (
	"testing"

	"github.com/go-macos/hotkey"
)

func TestParseAccelerator(t *testing.T) {
	tests := []struct {
		name    string
		chord   string
		want    hotkey.Combo
		wantErr bool
	}{
		{
			name:  "option letter",
			chord: "Alt+A",
			want:  hotkey.Combo{Key: hotkey.KeyA, Mods: hotkey.Option},
		},
		{
			name:  "command shift letter",
			chord: "CmdOrCtrl+Shift+F",
			want:  hotkey.Combo{Key: hotkey.KeyF, Mods: hotkey.Command | hotkey.Shift},
		},
		{
			name:  "control option shifted page down",
			chord: "Ctrl+Alt+Shift+PageDown",
			want: hotkey.Combo{
				Key:  0x79,
				Mods: hotkey.Control | hotkey.Option | hotkey.Shift,
			},
		},
		{
			name:  "plus means shifted equal",
			chord: "CmdOrCtrl++",
			want:  hotkey.Combo{Key: hotkey.KeyEqual, Mods: hotkey.Command | hotkey.Shift},
		},
		{
			name:    "missing modifier",
			chord:   "F8",
			wantErr: true,
		},
		{
			name:    "missing key",
			chord:   "CmdOrCtrl+Shift",
			wantErr: true,
		},
		{
			name:    "unknown key",
			chord:   "CmdOrCtrl+Banana",
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseAccelerator(test.chord)
			if (err != nil) != test.wantErr {
				t.Fatalf("parseAccelerator(%q) error = %v, wantErr %t", test.chord, err, test.wantErr)
			}
			if got != test.want {
				t.Fatalf("parseAccelerator(%q) = %+v, want %+v", test.chord, got, test.want)
			}
		})
	}
}
