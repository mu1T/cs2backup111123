package steam

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

var (
	activeUserMu     sync.RWMutex
	activeUserReader = readActiveSteamUserOS
)

// SetActiveSteamUserReaderForTesting overrides the OS active-user registry reader for deterministic tests.
func SetActiveSteamUserReaderForTesting(fn func() (uint32, error)) func() {
	activeUserMu.Lock()
	prev := activeUserReader
	if fn == nil {
		activeUserReader = readActiveSteamUserOS
	} else {
		activeUserReader = fn
	}
	activeUserMu.Unlock()
	return func() {
		activeUserMu.Lock()
		activeUserReader = prev
		activeUserMu.Unlock()
	}
}

func readActiveSteamUser() (uint32, error) {
	activeUserMu.RLock()
	fn := activeUserReader
	activeUserMu.RUnlock()
	if fn == nil {
		return 0, nil
	}
	return fn()
}

// GetActiveAccountID returns the 32-bit AccountID of the Steam account currently logged in.
// Priority:
//  1. Windows Steam registry HKCU\Software\Valve\Steam\ActiveProcess\ActiveUser (real-time active session)
//  2. Fallback to config/loginusers.vdf MostRecent="1"
func (s *Service) GetActiveAccountID() string {
	steamPath := s.GetSteamPath()

	if activeUID, err := readActiveSteamUser(); err == nil && activeUID > 0 {
		aid := strconv.FormatUint(uint64(activeUID), 10)
		if steamPath == "" {
			return aid
		}
		if fi, statErr := os.Stat(filepath.Join(steamPath, "userdata", aid)); statErr == nil && fi.IsDir() {
			return aid
		}
	}

	if steamPath == "" {
		return ""
	}

	loginUsersPath := filepath.Join(steamPath, "config", "loginusers.vdf")
	users, err := ParseLoginUsersFile(loginUsersPath)
	if err != nil {
		return ""
	}
	for aid, info := range users {
		if info != nil && info.MostRecent && aid > 0 {
			aidStr := strconv.FormatUint(uint64(aid), 10)
			if fi, statErr := os.Stat(filepath.Join(steamPath, "userdata", aidStr)); statErr == nil && fi.IsDir() {
				return aidStr
			}
		}
	}
	return ""
}
