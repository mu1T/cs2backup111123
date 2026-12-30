package steam

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cs2backup/internal/testutil"
)

func writeSteamCloudFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestDetectSteamCloudStatus_ActiveTrackedVCFGsAndReadOnlyInvariance(t *testing.T) {
	steamDir := testutil.TempDir(t)
	const accountID = "123456789"

	remoteCachePath := filepath.Join(steamDir, "userdata", accountID, "730", "remotecache.vdf")
	localConfigPath := filepath.Join(steamDir, "userdata", accountID, "config", "localconfig.vdf")

	remoteCacheContent := `"730"
{
	"ChangeNumber"		"42"
	"OSType"		"20"
	"cfg/cs2_user_convars_0_slot0.vcfg"
	{
		"root"		"12"
		"size"		"1024"
		"localtime"		"1735000000"
		"time"		"1735000000"
		"remotetime"		"1735000000"
		"syncstate"		"1"
		"persiststate"		"0"
	}
	"cfg\\cs2_user_keys_0_slot0.vcfg"
	{
		"root"		"12"
		"size"		"512"
		"localtime"		"1735000001"
		"time"		"1735000001"
		"remotetime"		"1735000001"
		"syncstate"		"1"
		"persiststate"		"0"
	}
	"cfg/cs2_video.txt"
	{
		"root"		"12"
		"size"		"256"
		"persiststate"		"0"
	}
}
`
	localConfigContent := `"UserLocalConfigStore"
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
	writeSteamCloudFixture(t, remoteCachePath, remoteCacheContent)
	writeSteamCloudFixture(t, localConfigPath, localConfigContent)

	// Stamp deterministic historical mtime to verify strict read-only invariance.
	pastTime := time.Date(2025, 6, 15, 10, 30, 0, 0, time.UTC)
	if err := os.Chtimes(remoteCachePath, pastTime, pastTime); err != nil {
		t.Fatalf("chtimes remotecache: %v", err)
	}
	if err := os.Chtimes(localConfigPath, pastTime, pastTime); err != nil {
		t.Fatalf("chtimes localconfig: %v", err)
	}
	beforeRemoteInfo, err := os.Stat(remoteCachePath)
	if err != nil {
		t.Fatalf("stat remotecache before: %v", err)
	}
	beforeLocalInfo, err := os.Stat(localConfigPath)
	if err != nil {
		t.Fatalf("stat localconfig before: %v", err)
	}

	status := DetectSteamCloudStatus(steamDir, accountID)
	if status == nil {
		t.Fatalf("expected non-nil SteamCloudStatus")
	}
	if status.State != SteamCloudStateActive {
		t.Fatalf("State = %q, want %q", status.State, SteamCloudStateActive)
	}
	if !status.CloudTracked || !status.CloudEnabled {
		t.Fatalf("expected CloudTracked=true and CloudEnabled=true, got %+v", status)
	}
	if status.CloudFlagPresent {
		t.Fatalf("expected CloudFlagPresent=false when localconfig omits cloud toggle, got true")
	}
	if !status.RemoteCacheExists || !status.HasSyncRecord {
		t.Fatalf("expected RemoteCacheExists=true and HasSyncRecord=true, got %+v", status)
	}
	if status.TrackedFileCount != 2 {
		t.Fatalf("TrackedFileCount = %d, want 2 (only .vcfg entries), got files=%v", status.TrackedFileCount, status.TrackedFiles)
	}
	wantFiles := []string{"cfg/cs2_user_convars_0_slot0.vcfg", "cfg/cs2_user_keys_0_slot0.vcfg"}
	for i, want := range wantFiles {
		if status.TrackedFiles[i] != want {
			t.Fatalf("TrackedFiles[%d] = %q, want %q (all=%v)", i, status.TrackedFiles[i], want, status.TrackedFiles)
		}
	}
	if !strings.Contains(status.Guidance, "上传本地文件") {
		t.Fatalf("expected Guidance to advise '上传本地文件', got %q", status.Guidance)
	}
	if status.Summary == "" {
		t.Fatalf("expected non-empty Chinese Summary")
	}

	// Strictly read-only invariance: neither content nor ModTime may change.
	afterRemoteInfo, err := os.Stat(remoteCachePath)
	if err != nil {
		t.Fatalf("stat remotecache after: %v", err)
	}
	afterLocalInfo, err := os.Stat(localConfigPath)
	if err != nil {
		t.Fatalf("stat localconfig after: %v", err)
	}
	if !afterRemoteInfo.ModTime().Equal(beforeRemoteInfo.ModTime()) {
		t.Fatalf("remotecache.vdf mtime changed: before=%v after=%v", beforeRemoteInfo.ModTime(), afterRemoteInfo.ModTime())
	}
	if !afterLocalInfo.ModTime().Equal(beforeLocalInfo.ModTime()) {
		t.Fatalf("localconfig.vdf mtime changed: before=%v after=%v", beforeLocalInfo.ModTime(), afterLocalInfo.ModTime())
	}
	gotRemoteBytes, _ := os.ReadFile(remoteCachePath)
	if !bytes.Equal(gotRemoteBytes, []byte(remoteCacheContent)) {
		t.Fatalf("remotecache.vdf content mutated")
	}
	gotLocalBytes, _ := os.ReadFile(localConfigPath)
	if !bytes.Equal(gotLocalBytes, []byte(localConfigContent)) {
		t.Fatalf("localconfig.vdf content mutated")
	}
}

func TestDetectSteamCloudStatus_DisabledInLocalConfigOverridesStaleRemoteCache(t *testing.T) {
	cases := []struct {
		name        string
		localConfig string
	}{
		{
			name: "direct CloudEnabled 0 under AppID 730",
			localConfig: `"UserLocalConfigStore"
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
						"LaunchOptions"		"-freq 240"
						"CloudEnabled"		"0"
					}
				}
			}
		}
	}
}`,
		},
		{
			name: "nested cloud.enabled 0 under AppID 730",
			localConfig: `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"Apps"
				{
					"570"
					{
						"CloudEnabled"		"1"
					}
					"730"
					{
						"cloud"
						{
							"enabled"		"0"
						}
					}
				}
			}
		}
	}
}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			steamDir := testutil.TempDir(t)
			const accountID = "222333444"

			remoteCachePath := filepath.Join(steamDir, "userdata", accountID, "730", "remotecache.vdf")
			localConfigPath := filepath.Join(steamDir, "userdata", accountID, "config", "localconfig.vdf")
			writeSteamCloudFixture(t, remoteCachePath, `"730"
{
	"ChangeNumber"		"7"
	"cfg/cs2_user_convars_0_slot0.vcfg"
	{
		"root"		"12"
		"persiststate"		"0"
	}
}`)
			writeSteamCloudFixture(t, localConfigPath, tc.localConfig)

			status := DetectSteamCloudStatus(steamDir, accountID)
			if status.State != SteamCloudStateDisabled {
				t.Fatalf("State = %q, want %q", status.State, SteamCloudStateDisabled)
			}
			if status.CloudTracked || status.CloudEnabled {
				t.Fatalf("expected CloudTracked=false and CloudEnabled=false when disabled, got %+v", status)
			}
			if !status.CloudFlagPresent {
				t.Fatalf("expected CloudFlagPresent=true")
			}
			if !status.RemoteCacheExists || status.TrackedFileCount != 1 {
				t.Fatalf("expected stale remotecache metadata preserved (exists=true, count=1), got %+v", status)
			}
		})
	}
}

func TestDetectSteamCloudStatus_IgnoresOtherAppIDCloudFlags(t *testing.T) {
	steamDir := testutil.TempDir(t)
	const accountID = "555666777"

	writeSteamCloudFixture(t, filepath.Join(steamDir, "userdata", accountID, "730", "remotecache.vdf"), `"730"
{
	"cfg/cs2_user_keys_0_slot0.vcfg"
	{
		"persiststate"		"0"
	}
}`)
	writeSteamCloudFixture(t, filepath.Join(steamDir, "userdata", accountID, "config", "localconfig.vdf"), `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"Apps"
				{
					"570"
					{
						"CloudEnabled"		"0"
						"cloud"
						{
							"enabled"		"0"
						}
					}
					"730"
					{
						"LaunchOptions"		"-freq 240"
					}
				}
			}
		}
	}
}`)

	status := DetectSteamCloudStatus(steamDir, accountID)
	if status.State != SteamCloudStateActive || !status.CloudTracked || status.CloudFlagPresent {
		t.Fatalf("AppID 570 cloud flag must not disable AppID 730, got %+v", status)
	}
}

func TestDetectSteamCloudStatus_AbsentFilesNeverCreatedAndForgottenIgnored(t *testing.T) {
	t.Run("absent remotecache and localconfig", func(t *testing.T) {
		steamDir := testutil.TempDir(t)
		const accountID = "999888777"

		status := DetectSteamCloudStatus(steamDir, accountID)
		if status.State != SteamCloudStateNotTracked {
			t.Fatalf("State = %q, want %q", status.State, SteamCloudStateNotTracked)
		}
		if status.CloudTracked || status.CloudEnabled || status.RemoteCacheExists || status.TrackedFileCount != 0 {
			t.Fatalf("unexpected status for absent files: %+v", status)
		}
		if status.TrackedFiles == nil || len(status.TrackedFiles) != 0 {
			t.Fatalf("expected non-nil empty TrackedFiles slice, got %#v", status.TrackedFiles)
		}

		// Verify read-only detector never created userdata dirs or VDF files.
		if _, err := os.Stat(filepath.Join(steamDir, "userdata", accountID)); !os.IsNotExist(err) {
			t.Fatalf("detector must not create absent account directory, stat err=%v", err)
		}
	})

	t.Run("explicitly enabled in localconfig with absent remotecache", func(t *testing.T) {
		steamDir := testutil.TempDir(t)
		const accountID = "888777666"
		writeSteamCloudFixture(t, filepath.Join(steamDir, "userdata", accountID, "config", "localconfig.vdf"), `"UserLocalConfigStore"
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
						"cloud"
						{
							"enabled"		"1"
						}
					}
				}
			}
		}
	}
}`)

		status := DetectSteamCloudStatus(steamDir, accountID)
		if status.State != SteamCloudStateNotTracked || status.CloudTracked || !status.CloudEnabled || !status.CloudFlagPresent || status.RemoteCacheExists {
			t.Fatalf("unexpected status when enabled but remotecache absent: %+v", status)
		}
		if _, err := os.Stat(filepath.Join(steamDir, "userdata", accountID, "730", "remotecache.vdf")); !os.IsNotExist(err) {
			t.Fatalf("detector must not create remotecache.vdf")
		}
	})

	t.Run("forgotten and deleted persiststate entries are ignored", func(t *testing.T) {
		steamDir := testutil.TempDir(t)
		const accountID = "777666555"
		bom := "\xEF\xBB\xBF"
		writeSteamCloudFixture(t, filepath.Join(steamDir, "userdata", accountID, "730", "remotecache.vdf"), bom+`"730"
{
	"cfg/cs2_user_convars_0_slot0.vcfg"
	{
		"persiststate"		"1"
	}
	"cfg/cs2_user_keys_0_slot0.vcfg"
	{
		"persiststate"		"2"
	}
}`)

		status := DetectSteamCloudStatus(steamDir, accountID)
		if status.State != SteamCloudStateNotTracked || status.CloudTracked || !status.RemoteCacheExists || status.TrackedFileCount != 0 {
			t.Fatalf("expected forgotten/deleted entries to be ignored, got %+v", status)
		}
	})

	t.Run("traversal and empty accountID rejected safely", func(t *testing.T) {
		steamDir := testutil.TempDir(t)
		for _, bad := range []string{"", "   ", "game_cfg", "../evil", `..\evil`, "123/456"} {
			status := DetectSteamCloudStatus(steamDir, bad)
			if status == nil || status.State != SteamCloudStateNotTracked || status.CloudTracked {
				t.Fatalf("expected safe not_tracked for bad accountID %q, got %+v", bad, status)
			}
		}
	})
}
