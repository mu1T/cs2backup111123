package steam

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestSyncLaunchOptions_MultiAccountAndPartialFailure(t *testing.T) {
	tmp := testutil.TempDir(t)
	mgr := NewLaunchOptionsManager(tmp)

	// Account 1001: has different launch options
	if err := os.MkdirAll(filepath.Join(tmp, "userdata", "1001", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	vdf1001 := `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"Apps"
				{
					"730"
					{
						"LaunchOptions"		"-novid -freq 144"
					}
				}
			}
		}
	}
}
`
	if err := os.WriteFile(mgr.GetLocalConfigPath("1001"), []byte(vdf1001), 0o644); err != nil {
		t.Fatal(err)
	}

	// Account 1002: already matches target
	if err := os.MkdirAll(filepath.Join(tmp, "userdata", "1002", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	vdf1002 := `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"Apps"
				{
					"730"
					{
						"LaunchOptions"		"-freq 240 +exec autoexec.cfg"
					}
				}
			}
		}
	}
}
`
	if err := os.WriteFile(mgr.GetLocalConfigPath("1002"), []byte(vdf1002), 0o644); err != nil {
		t.Fatal(err)
	}

	// Account 1003: unrecognized VDF -> must fail cleanly without corrupting file
	if err := os.MkdirAll(filepath.Join(tmp, "userdata", "1003", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	badVDF := []byte("\"UserLocalConfigStore\"\n{\n\t\"Friends\"\n\t{\n\t\t\"PersonaName\"\t\t\"Keep\"\n\t}\n}\n")
	if err := os.WriteFile(mgr.GetLocalConfigPath("1003"), badVDF, 0o644); err != nil {
		t.Fatal(err)
	}

	// Account 1004: no localconfig.vdf yet -> skeleton created

	res, err := mgr.SyncLaunchOptions([]string{"1001", "1002", "1003", "1004", "1001", ""}, "  -freq 240\r\n+exec autoexec.cfg  ")
	if err != nil {
		t.Fatalf("SyncLaunchOptions returned unexpected error: %v", err)
	}
	if res.Options != "-freq 240 +exec autoexec.cfg" {
		t.Errorf("res.Options = %q", res.Options)
	}
	if res.TotalCount != 4 || res.SuccessCount != 2 || res.SkippedCount != 1 || res.FailedCount != 1 {
		t.Fatalf("unexpected counts: total=%d success=%d skipped=%d failed=%d results=%+v",
			res.TotalCount, res.SuccessCount, res.SkippedCount, res.FailedCount, res.Results)
	}

	// Verify 1001 updated
	if got, _ := mgr.GetLaunchOptions("1001"); got != "-freq 240 +exec autoexec.cfg" {
		t.Errorf("1001 launch options = %q", got)
	}
	// Verify 1002 unchanged
	if got, _ := mgr.GetLaunchOptions("1002"); got != "-freq 240 +exec autoexec.cfg" {
		t.Errorf("1002 launch options = %q", got)
	}
	// Verify 1003 untouched
	afterBad, err := os.ReadFile(mgr.GetLocalConfigPath("1003"))
	if err != nil || !bytes.Equal(afterBad, badVDF) {
		t.Errorf("1003 VDF should remain untouched after failed write")
	}
	// Verify 1004 created
	if got, _ := mgr.GetLaunchOptions("1004"); got != "-freq 240 +exec autoexec.cfg" {
		t.Errorf("1004 launch options = %q", got)
	}

	// Empty account list returns error
	if _, err := mgr.SyncLaunchOptions([]string{"", "game_cfg"}, "-novid"); err == nil {
		t.Fatalf("expected error for empty valid target list")
	}
}

func TestLaunchOptionsManager_RejectsPathTraversalAccountID(t *testing.T) {
	tmp := testutil.TempDir(t)
	mgr := NewLaunchOptionsManager(tmp)

	// Seed valid account 1001 to verify SyncLaunchOptions fails closed before mutating any account.
	if err := os.MkdirAll(filepath.Join(tmp, "userdata", "1001", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	origVDF := `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"Apps"
				{
					"730"
					{
						"LaunchOptions"		"-keep-me"
					}
				}
			}
		}
	}
}
`
	if err := os.WriteFile(mgr.GetLocalConfigPath("1001"), []byte(origVDF), 0o644); err != nil {
		t.Fatal(err)
	}

	badIDs := []string{
		"",
		"..",
		"../evil",
		`..\evil`,
		"1001/../../evil",
		`1001\..\..\evil`,
		filepath.Join(tmp, "userdata", "1001"),
	}
	for _, bad := range badIDs {
		if _, err := mgr.GetLaunchOptions(bad); err == nil {
			t.Errorf("GetLaunchOptions(%q) should have failed", bad)
		}
		if err := mgr.SetLaunchOptions(bad, "-novid"); err == nil {
			t.Errorf("SetLaunchOptions(%q) should have failed", bad)
		}
		if bad != "" {
			if _, err := mgr.SyncLaunchOptions([]string{"1001", bad}, "-changed"); err == nil {
				t.Errorf("SyncLaunchOptions([1001, %q]) should have failed", bad)
			}
		}
	}

	// Verify 1001 was NOT mutated and no escaped file was created.
	if got, err := mgr.GetLaunchOptions("1001"); err != nil || got != "-keep-me" {
		t.Fatalf("expected 1001 untouched (-keep-me), got (%q, %v)", got, err)
	}
	if _, statErr := os.Stat(filepath.Join(tmp, "evil", "config", "localconfig.vdf")); !os.IsNotExist(statErr) {
		t.Fatalf("traversal created localconfig.vdf outside userdata/")
	}
}
