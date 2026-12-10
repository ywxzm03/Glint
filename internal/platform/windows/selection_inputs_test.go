package windows

import "testing"

type decodedKeyInput struct {
	key   uint16
	flags uint32
}

func decodeInputs(inputs []selectionInput) []decodedKeyInput {
	out := make([]decodedKeyInput, len(inputs))
	for i, in := range inputs {
		out[i] = decodedKeyInput{
			key:   uint16(in.Union[0]) | uint16(in.Union[1])<<8,
			flags: uint32(in.Union[4]) | uint32(in.Union[5])<<8 | uint32(in.Union[6])<<16 | uint32(in.Union[7])<<24,
		}
	}
	return out
}

func TestBuildCopyInputsReleasesHotkeyModifiersAfterCtrlDown(t *testing.T) {
	got := decodeInputs(buildCopyInputs(modifierState{lAlt: true, lShift: true, lWin: true}))
	want := []decodedKeyInput{
		{key: vkControl, flags: 0},
		{key: vkLMenu, flags: keyEventUp},
		{key: vkLShift, flags: keyEventUp},
		{key: vkLWin, flags: keyEventExtendedKey | keyEventUp},
		{key: 'C', flags: 0},
		{key: 'C', flags: keyEventUp},
		{key: vkControl, flags: keyEventUp},
	}
	if len(got) != len(want) {
		t.Fatalf("inputs = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("input[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestBuildCopyInputsPreservesAlreadyHeldCtrl(t *testing.T) {
	got := decodeInputs(buildCopyInputs(modifierState{ctrl: true, rAlt: true}))
	want := []decodedKeyInput{
		{key: vkRMenu, flags: keyEventExtendedKey | keyEventUp},
		{key: 'C', flags: 0},
		{key: 'C', flags: keyEventUp},
	}
	if len(got) != len(want) {
		t.Fatalf("inputs = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("input[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}
