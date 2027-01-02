//go:build windows

package app

import (
	"golang.org/x/sys/windows/registry"
)

const mouseRegistryKey = `Control Panel\Mouse`

// readMouseSettingsOS reads Windows mouse acceleration and pointer sensitivity
// from HKCU\Control Panel\Mouse (strictly read-only).
func readMouseSettingsOS() (*MouseSettings, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, mouseRegistryKey, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()

	speed, _, _ := k.GetStringValue("MouseSpeed")
	t1, _, _ := k.GetStringValue("MouseThreshold1")
	t2, _, _ := k.GetStringValue("MouseThreshold2")
	sens, _, _ := k.GetStringValue("MouseSensitivity")

	return evaluateMouseSettings(speed, t1, t2, sens), nil
}
