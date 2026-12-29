package tray

import "context"

// Callbacks wires system tray actions to the desktop application.
type Callbacks struct {
	Tooltip       string
	OnOpen        func()
	OnRefreshTemp func()
	OnQuit        func()
}

// Run starts the OS system tray loop and blocks until ctx is canceled or Quit is selected.
func Run(ctx context.Context, cb Callbacks) {
	runPlatform(ctx, cb)
}
