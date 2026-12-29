package clipboard

// Manager reads and writes plain Unicode text on the OS clipboard.
type Manager interface {
	GetText() (string, error)
	SetText(text string) error
}
