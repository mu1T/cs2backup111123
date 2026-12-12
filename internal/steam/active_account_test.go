package steam

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestService_GetActiveAccountID(t *testing.T) {
	tempDir := testutil.TempDir(t)
	steamDir := filepath.Join(tempDir, "steam")
	configDir := filepath.Join(tempDir, "config")

	if err := os.MkdirAll(filepath.Join(steamDir, "userdata", "111111"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(steamDir, "userdata", "222222"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(steamDir, "config"), 0755); err != nil {
		t.Fatal(err)
	}

	// loginusers.vdf marks 222222 as MostRecent (SteamID64 = 76561197960265728 + 222222 = 76561197960487950)
	vdf := `"users"
{
	"76561197960487950"
	{
		"AccountName"		"recent_user"
		"PersonaName"		"RecentPlayer"
		"MostRecent"		"1"
	}
}
`
	if err := os.WriteFile(filepath.Join(steamDir, "config", "loginusers.vdf"), []byte(vdf), 0644); err != nil {
		t.Fatal(err)
	}

	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatal(err)
	}

	// 1. Registry ActiveUser takes precedence over loginusers.vdf MostRecent.
	restore := SetActiveSteamUserReaderForTesting(func() (uint32, error) {
		return 111111, nil
	})
	defer restore()

	if got := svc.GetActiveAccountID(); got != "111111" {
		t.Errorf("with active registry user: got %q, want %q", got, "111111")
	}

	// 2. When ActiveUser is 0 (Steam closed / signed out), fall back to loginusers.vdf MostRecent.
	SetActiveSteamUserReaderForTesting(func() (uint32, error) {
		return 0, nil
	})
	if got := svc.GetActiveAccountID(); got != "222222" {
		t.Errorf("with fallback MostRecent: got %q, want %q", got, "222222")
	}
}
