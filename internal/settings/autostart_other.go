//go:build !windows

package settings

func readAutoStartOS() (bool, error) {
	return false, nil
}

func applyAutoStartOS(_ bool) error {
	return nil
}
