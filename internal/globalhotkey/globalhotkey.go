package globalhotkey

type Registrar interface {
	Register(accelerator string, action func()) error
	Unregister(accelerator string) error
}
