//go:build windows

package steam

import (
	"golang.org/x/sys/windows/registry"
)

const steamActiveProcessKey = `Software\Valve\Steam\ActiveProcess`

// readActiveSteamUserOS reads Steam's currently logged-in 32-bit AccountID from
// HKCU\Software\Valve\Steam\ActiveProcess\ActiveUser.
// Returns 0 when Steam is not running or no user is currently signed in.
func readActiveSteamUserOS() (uint32, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, steamActiveProcessKey, registry.QUERY_VALUE)
	if err != nil {
		return 0, err
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue("ActiveUser")
	if err != nil {
		return 0, err
	}
	if val == 0 {
		return 0, nil
	}
	return uint32(val), nil
}
