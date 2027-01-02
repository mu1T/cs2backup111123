package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/backup"
	"cs2backup/internal/lan"
	"cs2backup/internal/profiles"
	"cs2backup/internal/testutil"
)

func setupProfilesAppEnv(t *testing.T) (*AppService, string, string, string, string) {
	t.Helper()
	tmp := testutil.TempDir(t)
	configDir := filepath.Join(tmp, "config")
	steamDir := filepath.Join(tmp, "steam")
	backupDir := filepath.Join(tmp, "backup")
	cfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")

	for _, dir := range []string{
		configDir,
		filepath.Join(steamDir, "config"),
		backupDir,
		cfgDir,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0o644); err != nil {
		t.Fatalf("write steam.exe: %v", err)
	}

	svc := NewAppServiceWithConfigDir(configDir)
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath: %v", err)
	}
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}
	if err := svc.SetCS2Path(cfgDir); err != nil {
		t.Fatalf("SetCS2Path: %v", err)
	}
	return svc, tmp, steamDir, backupDir, cfgDir
}

func TestAppService_SceneProfiles_EndToEnd(t *testing.T) {
	origChecker := profilesSteamRunningChecker
	defer func() { profilesSteamRunningChecker = origChecker }()
	profilesSteamRunningChecker = func() (bool, error) { return false, nil }

	svc, _, steamDir, _, cfgDir := setupProfilesAppEnv(t)

	var events []string
	svc.SetEventEmitter(func(_ context.Context, name string, _ ...interface{}) {
		events = append(events, name)
	})

	presets := svc.GetScenePresetSuggestions()
	if len(presets) < 3 {
		t.Fatalf("expected default scene presets, got %d", len(presets))
	}

	setupSteamAccountWithLaunchOptions(t, steamDir, "1001", "VID_COMP", "-freq 240")
	autoexecPath := filepath.Join(cfgDir, "autoexec.cfg")
	if err := os.WriteFile(autoexecPath, []byte("cl_crosshaircolor 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(steamDir, "userdata", "1001", "730", "local", "cfg", "cs2_video.txt")
	if err := atomicfile.SetReadOnly(videoPath, true); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = atomicfile.SetReadOnly(videoPath, false) }()

	saved, err := svc.SaveSceneProfile(profiles.SaveSceneRequest{
		Name:                 "天梯实战",
		Icon:                 "trophy",
		AccountID:            "1001",
		IncludeAutoexec:      true,
		IncludeVideo:         true,
		IncludeLaunchOptions: true,
	})
	if err != nil {
		t.Fatalf("SaveSceneProfile: %v", err)
	}

	// Mutate live files
	if err := os.WriteFile(autoexecPath, []byte("cl_crosshaircolor 5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = atomicfile.SetReadOnly(videoPath, false)
	if err := os.WriteFile(videoPath, []byte("VID_OTHER"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = atomicfile.SetReadOnly(videoPath, true)

	list, err := svc.ListSceneProfiles()
	if err != nil || len(list) != 1 || list[0].ID != saved.ID {
		t.Fatalf("ListSceneProfiles = (%+v, %v)", list, err)
	}

	applied, err := svc.ApplySceneProfile(profiles.ApplySceneRequest{
		ProfileID:          saved.ID,
		AccountID:          "1001",
		ApplyAutoexec:      true,
		ApplyVideo:         true,
		ApplyLaunchOptions: true,
	})
	if err != nil {
		t.Fatalf("ApplySceneProfile: %v", err)
	}
	if !applied.AutoexecApplied || !applied.VideoApplied || !applied.VideoReadOnlyKept || !applied.LaunchOptionsApplied || applied.RollbackSnapshotID == "" {
		t.Fatalf("unexpected ApplySceneResult: %+v", applied)
	}

	data, _ := os.ReadFile(videoPath)
	if string(data) != "VID_COMP" {
		t.Errorf("video content = %q, want VID_COMP", string(data))
	}
	if ro, _ := atomicfile.IsReadOnly(videoPath); !ro {
		t.Errorf("expected read-only attribute preserved")
	}

	if err := svc.DeleteSceneProfile(saved.ID); err != nil {
		t.Fatalf("DeleteSceneProfile: %v", err)
	}
	listAfter, _ := svc.ListSceneProfiles()
	if len(listAfter) != 0 {
		t.Fatalf("expected 0 profiles after delete, got %d", len(listAfter))
	}

	if _, ok := latestLogByCategory(svc.GetLogs(), "profiles"); !ok {
		t.Errorf("expected structured profiles log entry")
	}
	if len(events) == 0 {
		t.Errorf("expected profiles:updated events emitted")
	}
}

func TestAppService_CloneAccountConfig_EndToEnd(t *testing.T) {
	origChecker := profilesSteamRunningChecker
	defer func() { profilesSteamRunningChecker = origChecker }()

	svc, _, steamDir, _, _ := setupProfilesAppEnv(t)

	setupSteamAccountWithLaunchOptions(t, steamDir, "1001", "MAIN_VID", "-freq 240")
	setupSteamAccountWithLaunchOptions(t, steamDir, "2002", "ALT_VID", "-alt-lo")
	if err := os.WriteFile(filepath.Join(steamDir, "userdata", "1001", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg"), []byte("MAIN_KEYS"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(steamDir, "userdata", "2002", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg"), []byte("ALT_KEYS"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Steam running must block launch_options clone
	profilesSteamRunningChecker = func() (bool, error) { return true, nil }
	if _, err := svc.CloneAccountConfig(profiles.SmurfCloneRequest{
		SourceAccountID:  "1001",
		TargetAccountIDs: []string{"2002"},
		Categories:       []string{backup.RestoreCategoryKeys, backup.RestoreCategoryLaunchOptions},
	}); !errors.Is(err, profiles.ErrSteamRunning) {
		t.Fatalf("expected ErrSteamRunning, got %v", err)
	}

	// Steam closed succeeds with PreserveTargetVideo=true
	profilesSteamRunningChecker = func() (bool, error) { return false, nil }
	res, err := svc.CloneAccountConfig(profiles.SmurfCloneRequest{
		SourceAccountID:     "1001",
		TargetAccountIDs:    []string{"2002"},
		Categories:          []string{backup.RestoreCategoryKeys, backup.RestoreCategoryVideo, backup.RestoreCategoryLaunchOptions},
		PreserveTargetVideo: true,
	})
	if err != nil {
		t.Fatalf("CloneAccountConfig: %v", err)
	}
	if res.SuccessCount != 1 || res.Results[0].RollbackSnapshotID == "" || !res.Results[0].LaunchOptionsRestored {
		t.Fatalf("unexpected clone result: %+v", res)
	}

	gotKeys, _ := os.ReadFile(filepath.Join(steamDir, "userdata", "2002", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg"))
	if string(gotKeys) != "MAIN_KEYS" {
		t.Errorf("2002 keys = %q, want MAIN_KEYS", string(gotKeys))
	}
	gotVid, _ := os.ReadFile(filepath.Join(steamDir, "userdata", "2002", "730", "local", "cfg", "cs2_video.txt"))
	if string(gotVid) != "ALT_VID" {
		t.Errorf("2002 video should be preserved as ALT_VID, got %q", string(gotVid))
	}
	if lo, _ := svc.GetLaunchOptions("2002"); lo != "-freq 240" {
		t.Errorf("2002 launch options = %q, want -freq 240", lo)
	}
	if _, ok := latestLogByCategory(svc.GetLogs(), "smurf_clone"); !ok {
		t.Errorf("expected structured smurf_clone log entry")
	}
}

func TestAppService_NetcafeSession_EndToEnd_RestartSurvival(t *testing.T) {
	origChecker := profilesSteamRunningChecker
	defer func() { profilesSteamRunningChecker = origChecker }()
	profilesSteamRunningChecker = func() (bool, error) { return false, nil }

	svc, tmp, steamDir, _, cfgDir := setupProfilesAppEnv(t)

	setupSteamAccountWithLaunchOptions(t, steamDir, "9001", "HOST_VID", "-host-lo")
	if err := os.WriteFile(filepath.Join(steamDir, "userdata", "9001", "730", "remotecache.vdf"), []byte("CLOUD_KEEP"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "host_keep.cfg"), []byte("host_cfg\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Build portable ZIP for netcafe entry
	stage730 := filepath.Join(tmp, "stage", "730", "local", "cfg")
	stageCFG := filepath.Join(tmp, "stage", "cfg")
	_ = os.MkdirAll(stage730, 0o755)
	_ = os.MkdirAll(stageCFG, 0o755)
	_ = os.WriteFile(filepath.Join(stage730, "cs2_video.txt"), []byte("GUEST_VID"), 0o644)
	_ = os.WriteFile(filepath.Join(stageCFG, "guest_temp.cfg"), []byte("guest_cfg\n"), 0o644)

	zipOut := filepath.Join(tmp, "guest_pack.zip")
	createdZip, err := lan.CreateLANPackage(lan.PackageOptions{
		AccountID:             "7777",
		Name:                  "GuestNetcafe",
		IncludeUserdata:       true,
		UserdataDir:           filepath.Join(tmp, "stage", "730"),
		IncludeCfg:            true,
		CfgDir:                stageCFG,
		LaunchOptions:         "-guest-lo",
		LaunchOptionsCaptured: true,
		OutputPath:            zipOut,
	})
	if err != nil {
		t.Fatalf("CreateLANPackage: %v", err)
	}

	// Test PickNetcafePortablePackage helper
	svc.SetSingleFilePicker(func(title, filterDisplay, filterPattern string) (string, error) {
		return createdZip, nil
	})
	picked, err := svc.PickNetcafePortablePackage()
	if err != nil || picked != createdZip {
		t.Fatalf("PickNetcafePortablePackage = (%q, %v)", picked, err)
	}

	// Enter netcafe session
	st, err := svc.EnterNetcafeSession(profiles.EnterNetcafeRequest{
		TargetAccountID:    "9001",
		ZipPath:            picked,
		ApplyUserdata730:   true,
		ApplyGameCFG:       true,
		ApplyLaunchOptions: true,
	})
	if err != nil || !st.Active {
		t.Fatalf("EnterNetcafeSession = (%+v, %v)", st, err)
	}

	// Simulate full app restart with new AppService pointing at same configDir
	restartedSvc := NewAppServiceWithConfigDir(filepath.Join(tmp, "config"))
	statusAfterRestart, err := restartedSvc.GetNetcafeSessionStatus()
	if err != nil || !statusAfterRestart.Active || statusAfterRestart.SessionID != st.SessionID {
		t.Fatalf("expected active session after restart, got (%+v, %v)", statusAfterRestart, err)
	}

	// Exit netcafe session cleanly
	exitRes, err := restartedSvc.ExitNetcafeSession(profiles.ExitNetcafeRequest{DeleteTempImport: true})
	if err != nil {
		t.Fatalf("ExitNetcafeSession: %v", err)
	}
	if !exitRes.RestoredUserdata730 || !exitRes.RestoredLaunchOptions || !strings.HasPrefix(exitRes.DeletedTempImportID, "remote_") {
		t.Fatalf("unexpected ExitNetcafeResult: %+v", exitRes)
	}

	if got, _ := os.ReadFile(filepath.Join(steamDir, "userdata", "9001", "730", "local", "cfg", "cs2_video.txt")); string(got) != "HOST_VID" {
		t.Errorf("video not restored: %q", string(got))
	}
	if got, _ := os.ReadFile(filepath.Join(steamDir, "userdata", "9001", "730", "remotecache.vdf")); string(got) != "CLOUD_KEEP" {
		t.Errorf("remotecache.vdf not preserved: %q", string(got))
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "guest_temp.cfg")); !os.IsNotExist(err) {
		t.Errorf("guest_temp.cfg should have been deleted")
	}
	if got, _ := os.ReadFile(filepath.Join(cfgDir, "host_keep.cfg")); string(got) != "host_cfg\n" {
		t.Errorf("host_keep.cfg was damaged: %q", string(got))
	}
	if lo, _ := restartedSvc.GetLaunchOptions("9001"); lo != "-host-lo" {
		t.Errorf("launch options = %q, want -host-lo", lo)
	}
	if _, ok := latestLogByCategory(restartedSvc.GetLogs(), "netcafe"); !ok {
		t.Errorf("expected structured netcafe log entry")
	}
}
