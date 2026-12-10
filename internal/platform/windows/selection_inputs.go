package windows

const (
	inputKeyboard       = 1
	keyEventExtendedKey = 0x0001
	keyEventUp          = 0x0002

	vkControl  = 0x11
	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLControl = 0xA2
	vkRControl = 0xA3
	vkLMenu    = 0xA4
	vkRMenu    = 0xA5
	vkLWin     = 0x5B
	vkRWin     = 0x5C
)

type modifierState struct {
	ctrl   bool
	lAlt   bool
	rAlt   bool
	lShift bool
	rShift bool
	lWin   bool
	rWin   bool
}

type selectionInput struct {
	Kind  uint32
	_     uint32
	Union [32]byte
}

// buildCopyInputs constructs a SendInput batch for Ctrl+C while releasing any
// conflicting modifiers still held from a global hotkey (e.g. Alt+D).
// Pressing Ctrl before releasing Alt/Win prevents the target app or shell from
// interpreting the release as a standalone Alt menu activation or Start press.
func buildCopyInputs(pressed modifierState) []selectionInput {
	inputs := make([]selectionInput, 0, 10)
	if !pressed.ctrl {
		inputs = append(inputs, keyboardInput(vkControl, 0))
	}
	if pressed.lAlt {
		inputs = append(inputs, keyboardInput(vkLMenu, keyEventUp))
	}
	if pressed.rAlt {
		inputs = append(inputs, keyboardInput(vkRMenu, keyEventExtendedKey|keyEventUp))
	}
	if pressed.lShift {
		inputs = append(inputs, keyboardInput(vkLShift, keyEventUp))
	}
	if pressed.rShift {
		inputs = append(inputs, keyboardInput(vkRShift, keyEventUp))
	}
	if pressed.lWin {
		inputs = append(inputs, keyboardInput(vkLWin, keyEventExtendedKey|keyEventUp))
	}
	if pressed.rWin {
		inputs = append(inputs, keyboardInput(vkRWin, keyEventExtendedKey|keyEventUp))
	}
	inputs = append(inputs,
		keyboardInput('C', 0),
		keyboardInput('C', keyEventUp),
	)
	if !pressed.ctrl {
		inputs = append(inputs, keyboardInput(vkControl, keyEventUp))
	}
	return inputs
}

func keyboardInput(key uint16, flags uint32) selectionInput {
	var input selectionInput
	input.Kind = inputKeyboard
	input.Union[0] = byte(key)
	input.Union[1] = byte(key >> 8)
	input.Union[4] = byte(flags)
	input.Union[5] = byte(flags >> 8)
	input.Union[6] = byte(flags >> 16)
	input.Union[7] = byte(flags >> 24)
	return input
}
