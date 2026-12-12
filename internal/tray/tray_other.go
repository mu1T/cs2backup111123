//go:build !windows

package tray

type noopTray struct{}

func (noopTray) Stop() {}

// Start is a no-op stub on non-Windows platforms.
func Start(_ Options) (Controller, error) {
	return noopTray{}, nil
}
