//go:build !windows

package app

// readMouseSettingsOS reports unsupported on non-Windows platforms.
func readMouseSettingsOS() (*MouseSettings, error) {
	return &MouseSettings{Supported: false}, nil
}
