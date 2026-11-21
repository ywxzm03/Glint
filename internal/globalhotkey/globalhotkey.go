package globalhotkey

import "github.com/egoist/mygo"

type Registrar interface {
	Register(accelerator string, action func()) error
	Unregister(accelerator string) error
}

type platformRegistrar struct{}

func New() Registrar {
	return platformRegistrar{}
}

func (platformRegistrar) Register(accelerator string, action func()) error {
	return mygo.GlobalShortcut.Register(accelerator, action)
}

func (platformRegistrar) Unregister(accelerator string) error {
	mygo.GlobalShortcut.Unregister(accelerator)
	return nil
}
