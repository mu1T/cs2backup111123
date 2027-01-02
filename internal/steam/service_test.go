package steam

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestService_EndToEnd(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")

	// Setup fake Steam directory structure
	userdataDir := filepath.Join(steamDir, "userdata")
	_ = os.MkdirAll(filepath.Join(userdataDir, "123456789"), 0755)
	_ = os.MkdirAll(filepath.Join(userdataDir, "666000333"), 0755)
	_ = os.MkdirAll(filepath.Join(userdataDir, "123"), 0755)
	_ = os.MkdirAll(filepath.Join(steamDir, "config"), 0755)

	// Write loginusers.vdf with 123456789 as active (MostRecent = 1)
	vdfContent := `"users"
{
	"76561198083722517"
	{
		"AccountName"	"test_account_one"
		"PersonaName"	"TestPersonaOne"
		"RememberPassword"	"1"
		"MostRecent"	"1"
		"timestamp"		"1793753897"
	}
	"76561198626266061"
	{
		"AccountName"	"second"
		"PersonaName"	"donk"
		"RememberPassword"	"1"
		"MostRecent"	"0"
		"timestamp"		"1793448793"
	}
}
`
	_ = os.WriteFile(filepath.Join(steamDir, "config", "loginusers.vdf"), []byte(vdfContent), 0644)

	// Add an avatar file in steam avatar cache for 123456789
	steamAvatarDir := filepath.Join(steamDir, "config", "avatarcache")
	_ = os.MkdirAll(steamAvatarDir, 0755)
	_ = os.WriteFile(filepath.Join(steamAvatarDir, "76561198083722517.png"), []byte("avatar-bytes"), 0644)

	// Init service with mock client to keep test hermetic and offline-safe
	svc, err := NewService(configDir, &mockErrorClient{})
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	// GetUsers 会派发异步头像抓取，失败时写 config/.avatar_failed_cache。
	// 不等它结束，t.TempDir 清理会和写入撞车（Windows 上表现为「目录非空」）。
	defer svc.WaitBackground()

	// Set Steam path
	err = svc.SetSteamPath(steamDir)
	if err != nil {
		t.Fatalf("SetSteamPath failed: %v", err)
	}

	if p := svc.GetSteamPath(); p != steamDir {
		t.Errorf("GetSteamPath = %q, want %q", p, steamDir)
	}

	// Save user note
	err = svc.SaveUserNote("123456789", "Main Account Note")
	if err != nil {
		t.Fatalf("SaveUserNote failed: %v", err)
	}

	// Get users
	users, err := svc.GetUsers()
	if err != nil {
		t.Fatalf("GetUsers failed: %v", err)
	}

	if len(users) != 3 {
		t.Fatalf("expected 3 users, got %d", len(users))
	}

	// Active user (123456789) MUST be first at index 0
	if users[0].AccountID != "123456789" {
		t.Errorf("expected first user to be active account 123456789, got %s", users[0].AccountID)
	}
	if !users[0].RememberPassword {
		t.Errorf("expected active account to have RememberPassword = true")
	}
	if !users[0].IsRecent {
		t.Errorf("expected active account to have IsRecent = true")
	}
	if users[0].Username != "TestPersonaOne" {
		t.Errorf("expected username 'TestPersonaOne', got %q", users[0].Username)
	}
	if users[0].Notes != "Main Account Note" {
		t.Errorf("expected note 'Main Account Note', got %q", users[0].Notes)
	}
	if users[0].AvatarURL == "" {
		t.Errorf("expected non-empty avatar URL/DataURI for 123456789")
	}

	// Other accounts must be sorted numerically (123 then 666000333)
	if users[1].AccountID != "123" {
		t.Errorf("expected users[1] to be 123, got %s", users[1].AccountID)
	}
	if !users[2].RememberPassword {
		t.Errorf("expected users[2] to have RememberPassword = true")
	}
	if users[2].AccountID != "666000333" {
		t.Errorf("expected users[2] to be 666000333, got %s", users[2].AccountID)
	}

	// Test ResolveUserName
	name, err := svc.ResolveUserName("123456789")
	if err != nil || name != "TestPersonaOne" {
		t.Errorf("ResolveUserName(123456789) = %q, err=%v", name, err)
	}

	// Uncached unknown user falls back to account ID
	name, _ = svc.ResolveUserName("123")
	if name != "123" {
		t.Errorf("expected fallback '123', got %q", name)
	}

	// Verify Tags are always initialized non-nil and persisted via SaveUserTags
	if users[0].Tags == nil || len(users[0].Tags) != 0 {
		t.Errorf("expected non-nil empty Tags initially, got %#v", users[0].Tags)
	}
	savedTags, err := svc.SaveUserTags("123456789", []string{"大号", "5E", "大号"})
	if err != nil {
		t.Fatalf("SaveUserTags failed: %v", err)
	}
	if len(savedTags) != 2 || savedTags[0] != "大号" || savedTags[1] != "5E" {
		t.Errorf("unexpected savedTags: %#v", savedTags)
	}
	usersWithTags, err := svc.GetUsers()
	if err != nil {
		t.Fatalf("GetUsers after SaveUserTags failed: %v", err)
	}
	if len(usersWithTags[0].Tags) != 2 || usersWithTags[0].Tags[0] != "大号" {
		t.Errorf("expected persisted tags on UserCardInfo, got %#v", usersWithTags[0].Tags)
	}
}

func TestService_GetQuickSwitchCandidates_SortingAndCap(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")

	for _, id := range []string{"101", "102", "103", "104", "105"} {
		_ = os.MkdirAll(filepath.Join(steamDir, "userdata", id), 0o755)
	}
	_ = os.MkdirAll(filepath.Join(steamDir, "config"), 0o755)

	// 5 accounts: 4 have RememberPassword=1, 1 has RememberPassword=0.
	// Active account via registry is 102 (even though 104 has newer timestamp).
	vdf := `"users"
{
	"76561197960265829"
	{
		"AccountName"		"acc101"
		"PersonaName"		"OldestRemembered"
		"RememberPassword"	"1"
		"MostRecent"		"0"
		"Timestamp"			"1700000100"
	}
	"76561197960265830"
	{
		"AccountName"		"acc102"
		"PersonaName"		"ActiveUser"
		"RememberPassword"	"1"
		"MostRecent"		"0"
		"Timestamp"			"1700000200"
	}
	"76561197960265831"
	{
		"AccountName"		"acc103"
		"PersonaName"		"NoRemember"
		"RememberPassword"	"0"
		"MostRecent"		"0"
		"Timestamp"			"1700000999"
	}
	"76561197960265832"
	{
		"AccountName"		"acc104"
		"PersonaName"		"NewestOther"
		"RememberPassword"	"1"
		"MostRecent"		"0"
		"Timestamp"			"1700000500"
	}
	"76561197960265833"
	{
		"AccountName"		"acc105"
		"PersonaName"		"SecondNewestOther"
		"RememberPassword"	"1"
		"MostRecent"		"0"
		"Timestamp"			"1700000400"
	}
}
`
	if err := os.WriteFile(filepath.Join(steamDir, "config", "loginusers.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatalf("write vdf: %v", err)
	}

	restoreActive := SetActiveSteamUserReaderForTesting(func() (uint32, error) {
		return 102, nil
	})
	defer restoreActive()

	svc, err := NewService(configDir, &mockErrorClient{})
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.WaitBackground()

	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath failed: %v", err)
	}

	got := svc.GetQuickSwitchCandidates(3)
	if len(got) != 3 {
		t.Fatalf("expected 3 capped candidates, got %d (%+v)", len(got), got)
	}
	// Expected order: 102 (active), 104 (ts 500), 105 (ts 400). 103 excluded (no remember), 101 dropped by cap.
	if got[0].AccountID != "102" || !got[0].IsActive {
		t.Errorf("got[0] = %+v, want active 102", got[0])
	}
	if got[1].AccountID != "104" || got[1].IsActive {
		t.Errorf("got[1] = %+v, want 104", got[1])
	}
	if got[2].AccountID != "105" || got[2].IsActive {
		t.Errorf("got[2] = %+v, want 105", got[2])
	}
}
