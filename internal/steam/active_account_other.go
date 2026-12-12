//go:build !windows

package steam

func readActiveSteamUserOS() (uint32, error) {
	return 0, nil
}
