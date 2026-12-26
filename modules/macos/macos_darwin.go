//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

type nativeMacOS struct {
	speech       speechPlayer
	captureCache shareableContentPrefetch
}

func NewMacOS() (MacOS, error) {
	if err := loadDarwin(); err != nil {
		return nil, err
	}
	return &nativeMacOS{}, nil
}

func (m *nativeMacOS) Permissions() Permissions {
	return Permissions{
		Accessibility: darwinAPI.axTrusted(),
		ScreenCapture: darwinAPI.cgPreflightScreen(),
	}
}

func (*nativeMacOS) RequestAccessibility() bool {
	var trusted bool
	withPool(func() {
		prompt := send(class("NSNumber"), "numberWithBool:", true)
		options := send(
			class("NSDictionary"),
			"dictionaryWithObject:forKey:",
			prompt,
			darwinAPI.axPromptKey,
		)
		trusted = darwinAPI.axTrustedPrompt(options)
	})
	return trusted
}

func (*nativeMacOS) RequestScreenCapture() bool {
	return darwinAPI.cgRequestScreen()
}

func (*nativeMacOS) FrontmostPID() int32 {
	var pid int32
	withPool(func() {
		workspace := send(class("NSWorkspace"), "sharedWorkspace")
		application := send(workspace, "frontmostApplication")
		if application != 0 {
			pid = int32(objc.Send[int](application, sel("processIdentifier")))
		}
	})
	return pid
}

func (m *nativeMacOS) Close() error {
	m.captureCache.close()
	m.speech.stop()
	return nil
}
