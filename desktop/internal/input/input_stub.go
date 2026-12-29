//go:build !windows

package input

type noopController struct{}

func New() Controller {
	return &noopController{}
}

func (c *noopController) MoveMouse(normX, normY float64) error                        { return nil }
func (c *noopController) MouseButton(button string, down bool, x, y float64) error    { return nil }
func (c *noopController) MouseWheel(dx, dy int) error                                 { return nil }
func (c *noopController) KeyEvent(key, code string, down bool) error                  { return nil }
func (c *noopController) TypeText(text string) error                                  { return nil }
func (c *noopController) Shortcut(keys []string) error                                { return nil }
