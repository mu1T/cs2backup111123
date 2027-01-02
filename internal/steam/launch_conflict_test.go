package steam

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestCheckLaunchServerConflict(t *testing.T) {
	cases := []struct {
		name         string
		opts         string
		mode         string
		wantConflict bool
		wantExisting string
	}{
		{"pw vs existing worldwide", "-freq 240 -worldwide", "perfectworld", true, "-worldwide"},
		{"ww vs existing perfectworld", "-PERFECTWORLD +exec autoexec.cfg", "worldwide", true, "-perfectworld"},
		{"pw matches existing pw", "-perfectworld -novid", "perfectworld", false, "-perfectworld"},
		{"ww matches existing ww", "-worldwide", "worldwide", false, "-worldwide"},
		{"empty mode never conflicts", "-worldwide", "", false, "-worldwide"},
		{"quoted token ignored", "+echo \"-worldwide\"", "perfectworld", false, ""},
		{"both flags conflict with requested pw", "-perfectworld -worldwide", "perfectworld", true, "-worldwide"},
		{"both flags conflict with requested ww", "-perfectworld -worldwide", "worldwide", true, "-perfectworld"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckLaunchServerConflict("123456", tc.opts, tc.mode)
			if got.HasConflict != tc.wantConflict {
				t.Fatalf("HasConflict = %v, want %v (%+v)", got.HasConflict, tc.wantConflict, got)
			}
			if got.ExistingFlag != tc.wantExisting {
				t.Fatalf("ExistingFlag = %q, want %q", got.ExistingFlag, tc.wantExisting)
			}
			if tc.wantConflict && got.Message == "" {
				t.Fatalf("expected non-empty conflict message")
			}
		})
	}
}

func TestServiceCheckSwitchLaunchConflict_ReadOnly(t *testing.T) {
	root := testutil.TempDir(t)
	steamDir := filepath.Join(root, "steam")
	cfgDir := filepath.Join(root, "config")
	accountID := "12345678"
	localCfgDir := filepath.Join(steamDir, "userdata", accountID, "config")
	if err := os.MkdirAll(localCfgDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("stub"), 0o644); err != nil {
		t.Fatalf("write steam.exe: %v", err)
	}

	vdfContent := []byte(`"UserLocalConfigStore"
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
						"LaunchOptions"		"-freq 240 -worldwide"
					}
				}
			}
		}
	}
}
`)
	vdfPath := filepath.Join(localCfgDir, "localconfig.vdf")
	if err := os.WriteFile(vdfPath, vdfContent, 0o644); err != nil {
		t.Fatalf("write vdf: %v", err)
	}

	svc, err := NewService(cfgDir, nil)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath: %v", err)
	}

	conflict, err := svc.CheckSwitchLaunchConflict(accountID, "perfectworld")
	if err != nil {
		t.Fatalf("CheckSwitchLaunchConflict: %v", err)
	}
	if !conflict.HasConflict || conflict.ExistingFlag != "-worldwide" {
		t.Fatalf("expected conflict with -worldwide, got %+v", conflict)
	}

	// Verify strictly read-only
	after, err := os.ReadFile(vdfPath)
	if err != nil {
		t.Fatalf("read vdf after: %v", err)
	}
	if !bytes.Equal(vdfContent, after) {
		t.Fatalf("CheckSwitchLaunchConflict mutated localconfig.vdf")
	}
}
