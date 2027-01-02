package profiles

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/backup"
	"cs2backup/internal/lan"
	"cs2backup/internal/steam"
	"cs2backup/internal/store"
	"cs2backup/internal/testutil"
)

type testEnv struct {
	root        string
	configDir   string
	steamDir    string
	backupDir   string
	cfgDir      string
	backupSvc   *backup.Service
	steamSvc    *steam.Service
	steamActive bool
	steamErr    error
	now         time.Time
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	root := testutil.TempDir(t)
	configDir := filepath.Join(root, "config")
	steamDir := filepath.Join(root, "steam")
	backupDir := filepath.Join(root, "backup")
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

	cfgStore, err := store.NewConfigStore(configDir)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	steamSvc, err := steam.NewServiceWithStore(configDir, nil, cfgStore)
	if err != nil {
		t.Fatalf("steam.NewServiceWithStore: %v", err)
	}
	if err := steamSvc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath: %v", err)
	}
	backupSvc, err := backup.NewServiceWithStore(configDir, cfgStore)
	if err != nil {
		t.Fatalf("backup.NewServiceWithStore: %v", err)
	}
	backupSvc.SetSteamPath(steamDir)
	if err := backupSvc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}
	if err := backupSvc.SetCS2Path(cfgDir); err != nil {
		t.Fatalf("SetCS2Path: %v", err)
	}

	return &testEnv{
		root:      root,
		configDir: configDir,
		steamDir:  steamDir,
		backupDir: backupDir,
		cfgDir:    cfgDir,
		backupSvc: backupSvc,
		steamSvc:  steamSvc,
		now:       time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC),
	}
}

func (e *testEnv) service() *Service {
	return NewService(Options{
		BackupService: e.backupSvc,
		SteamService:  e.steamSvc,
		SteamRunningChecker: func() (bool, error) {
			return e.steamActive, e.steamErr
		},
		Now: func() time.Time {
			e.now = e.now.Add(2 * time.Second)
			return e.now
		},
	})
}

func writeTestAccount(t *testing.T, steamDir, accountID string, files map[string]string, launchOpts string) {
	t.Helper()
	dir730 := filepath.Join(steamDir, "userdata", accountID, "730")
	for rel, content := range files {
		full := filepath.Join(dir730, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	cfgDir := filepath.Join(steamDir, "userdata", accountID, "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", cfgDir, err)
	}
	vdf := `"UserLocalConfigStore"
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
						"LaunchOptions"		"` + launchOpts + `"
					}
				}
			}
		}
	}
}
`
	if err := os.WriteFile(filepath.Join(cfgDir, "localconfig.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatalf("write localconfig.vdf: %v", err)
	}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func createDirLinkOrJunction(t *testing.T, targetDir, linkPath string) {
	t.Helper()
	if err := os.Symlink(targetDir, linkPath); err != nil {
		if runtime.GOOS == "windows" {
			cmd := exec.Command("cmd", "/c", "mklink", "/J", linkPath, targetDir)
			if out, jErr := cmd.CombinedOutput(); jErr != nil {
				t.Skipf("symlink/junction unavailable: %v (%s)", jErr, string(out))
			}
		} else {
			t.Skipf("symlink unavailable: %v", err)
		}
	}
}

func TestDefaultScenePresets(t *testing.T) {
	presets := DefaultScenePresets()
	if len(presets) < 3 {
		t.Fatalf("expected at least 3 default scene presets, got %d", len(presets))
	}
	names := map[string]bool{}
	for _, p := range presets {
		if p.Key == "" || p.Name == "" || p.Icon == "" {
			t.Errorf("incomplete preset: %+v", p)
		}
		names[p.Name] = true
	}
	for _, want := range []string{"天梯实战", "练枪跑图", "录集锦"} {
		if !names[want] {
			t.Errorf("expected preset %q in DefaultScenePresets()", want)
		}
	}
}

func TestSceneProfiles_SaveListApplyDelete_FullLifecycle(t *testing.T) {
	env := newTestEnv(t)
	svc := env.service()

	autoexecPath := filepath.Join(env.cfgDir, "autoexec.cfg")
	if err := os.WriteFile(autoexecPath, []byte("cl_crosshairsize 2\n// scene1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	writeTestAccount(t, env.steamDir, "1001", map[string]string{
		"local/cfg/cs2_video.txt":                  "\"video.cfg\"\n{\n\t\"setting.defaultres\"\t\t\"1280\"\n}\n",
		"local/cfg/cs2_user_keys_0_slot0.vcfg":     "keys_scene1",
		"local/cfg/cs2_user_keys_0_slot0.vcfg_lastclouded": "cloud_stamp_keep",
		"remotecache.vdf":                          "cloud_meta_keep",
	}, "-freq 240 +exec autoexec.cfg")

	videoPath := filepath.Join(env.steamDir, "userdata", "1001", "730", "local", "cfg", "cs2_video.txt")
	if err := atomicfile.SetReadOnly(videoPath, true); err != nil {
		t.Fatalf("SetReadOnly(true): %v", err)
	}
	defer func() { _ = atomicfile.SetReadOnly(videoPath, false) }()

	// 1. Save Scene 1 ("天梯实战")
	scene1, err := svc.SaveSceneProfile(SaveSceneRequest{
		Name:                 "天梯实战",
		Description:          "低画质高帧率",
		Icon:                 "trophy",
		AccountID:            "1001",
		IncludeAutoexec:      true,
		IncludeVideo:         true,
		IncludeLaunchOptions: true,
		IncludeUserdata730:   true,
	})
	if err != nil {
		t.Fatalf("SaveSceneProfile(scene1): %v", err)
	}
	if !scene1.HasAutoexec || !scene1.HasVideo || !scene1.VideoReadOnly || !scene1.HasLaunchOptions || !scene1.HasUserdata730 {
		t.Fatalf("unexpected scene1 flags: %+v", scene1)
	}
	if scene1.LaunchOptions != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("unexpected captured launch options: %q", scene1.LaunchOptions)
	}
	// Verify cloud metadata was NOT copied into scene archive 730/
	scene1Dir := filepath.Join(env.backupDir, sceneProfilesDirName, scene1.ID)
	if _, err := os.Stat(filepath.Join(scene1Dir, "730", "remotecache.vdf")); !os.IsNotExist(err) {
		t.Errorf("remotecache.vdf must not be copied into scene_profiles/<id>/730/")
	}
	if _, err := os.Stat(filepath.Join(scene1Dir, "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg_lastclouded")); !os.IsNotExist(err) {
		t.Errorf("*_lastclouded must not be copied into scene_profiles/<id>/730/")
	}

	// 2. Mutate live configs (keeping cs2_video.txt read-only locked!) and save Scene 2
	if err := os.WriteFile(autoexecPath, []byte("sv_cheats 1 // practice\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.SetReadOnly(videoPath, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(videoPath, []byte("\"video.cfg\"\n{\n\t\"setting.defaultres\"\t\t\"1920\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.SetReadOnly(videoPath, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.steamDir, "userdata", "1001", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg"), []byte("keys_scene2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := env.steamSvc.SetLaunchOptions("1001", "-freq 60"); err != nil {
		t.Fatal(err)
	}

	scene2, err := svc.SaveSceneProfile(SaveSceneRequest{
		Name:            "练枪跑图",
		Icon:            "target",
		IncludeAutoexec: true,
	})
	if err != nil {
		t.Fatalf("SaveSceneProfile(scene2): %v", err)
	}

	// 3. ListSceneProfiles returns newest first
	listed, err := svc.ListSceneProfiles()
	if err != nil {
		t.Fatalf("ListSceneProfiles: %v", err)
	}
	if len(listed) != 2 || listed[0].ID != scene2.ID || listed[1].ID != scene1.ID {
		t.Fatalf("unexpected listed order: %+v", listed)
	}

	// 4. Applying scene1 with ApplyLaunchOptions=true while Steam is running MUST fail closed
	env.steamActive = true
	if _, err := svc.ApplySceneProfile(ApplySceneRequest{
		ProfileID:          scene1.ID,
		AccountID:          "1001",
		ApplyAutoexec:      true,
		ApplyVideo:         true,
		ApplyLaunchOptions: true,
		ApplyUserdata730:   true,
	}); !errors.Is(err, ErrSteamRunning) {
		t.Fatalf("expected ErrSteamRunning when applying launch options with Steam running, got %v", err)
	}
	// Verify nothing was mutated when Steam-running guard aborted
	if got := mustReadFile(t, autoexecPath); !strings.Contains(got, "practice") {
		t.Fatalf("autoexec.cfg should remain untouched after aborted apply, got %q", got)
	}

	// 5. Applying scene1 without launch options succeeds even while Steam is running,
	// creates pre-switch rollback snapshot, handles read-only cs2_video.txt & preserves lock + cloud files.
	applyRes, err := svc.ApplySceneProfile(ApplySceneRequest{
		ProfileID:          scene1.ID,
		AccountID:          "1001",
		ApplyAutoexec:      true,
		ApplyVideo:         true,
		ApplyLaunchOptions: false,
		ApplyUserdata730:   true,
	})
	if err != nil {
		t.Fatalf("ApplySceneProfile (no launch opts): %v", err)
	}
	if applyRes.RollbackSnapshotID == "" {
		t.Fatalf("expected pre-switch rollback snapshot ID, got empty")
	}
	if applyRes.AutoexecBackupPath == "" {
		t.Errorf("expected autoexec .bak path to be created")
	}
	if !applyRes.AutoexecApplied || !applyRes.VideoApplied || !applyRes.Userdata730Applied || applyRes.LaunchOptionsApplied {
		t.Fatalf("unexpected apply result flags: %+v", applyRes)
	}
	if !applyRes.VideoReadOnlyKept {
		t.Errorf("expected VideoReadOnlyKept=true for originally read-only cs2_video.txt")
	}

	if got := mustReadFile(t, autoexecPath); !strings.Contains(got, "scene1") {
		t.Errorf("expected scene1 autoexec applied, got %q", got)
	}
	if got := mustReadFile(t, videoPath); !strings.Contains(got, "1280") {
		t.Errorf("expected scene1 video applied, got %q", got)
	}
	if ro, err := atomicfile.IsReadOnly(videoPath); err != nil || !ro {
		t.Errorf("expected cs2_video.txt read-only attribute preserved, ro=%v err=%v", ro, err)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "1001", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "keys_scene1" {
		t.Errorf("expected keys_scene1 applied, got %q", got)
	}
	// Steam Cloud metadata MUST remain untouched
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "1001", "730", "remotecache.vdf")); got != "cloud_meta_keep" {
		t.Errorf("remotecache.vdf was mutated or lost: %q", got)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "1001", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg_lastclouded")); got != "cloud_stamp_keep" {
		t.Errorf("*_lastclouded was mutated or lost: %q", got)
	}
	// Launch options untouched because ApplyLaunchOptions was false
	if lo, _ := env.steamSvc.GetLaunchOptions("1001"); lo != "-freq 60" {
		t.Errorf("launch options should stay -freq 60, got %q", lo)
	}
	// Verify rollback snapshot actually captured pre-switch state (keys_scene2)
	rbKeys := filepath.Join(env.backupDir, "snapshots", "1001", applyRes.RollbackSnapshotID, "local", "cfg", "cs2_user_keys_0_slot0.vcfg")
	if got := mustReadFile(t, rbKeys); got != "keys_scene2" {
		t.Errorf("rollback snapshot should preserve pre-switch keys_scene2, got %q", got)
	}

	// 6. Apply Launch Options when Steam is closed
	env.steamActive = false
	loRes, err := svc.ApplySceneProfile(ApplySceneRequest{
		ProfileID:          scene1.ID,
		AccountID:          "1001",
		ApplyLaunchOptions: true,
	})
	if err != nil {
		t.Fatalf("ApplySceneProfile (launch options with Steam closed): %v", err)
	}
	if !loRes.LaunchOptionsApplied {
		t.Fatalf("expected LaunchOptionsApplied=true")
	}
	if lo, _ := env.steamSvc.GetLaunchOptions("1001"); lo != "-freq 240 +exec autoexec.cfg" {
		t.Errorf("expected restored launch options, got %q", lo)
	}

	// 7. DeleteSceneProfile
	if err := svc.DeleteSceneProfile(scene1.ID); err != nil {
		t.Fatalf("DeleteSceneProfile: %v", err)
	}
	if _, err := os.Stat(scene1Dir); !os.IsNotExist(err) {
		t.Errorf("expected scene1 dir deleted")
	}
	if err := svc.DeleteSceneProfile(scene1.ID); !errors.Is(err, ErrSceneProfileNotFound) {
		t.Errorf("expected ErrSceneProfileNotFound on second delete, got %v", err)
	}
}

func TestSceneProfiles_DeleteRejectsTraversalAndSymlink(t *testing.T) {
	env := newTestEnv(t)
	svc := env.service()

	// Reject traversal / invalid IDs
	for _, badID := range []string{"", ".", "..", "../escape", `a\b`, "a/b", "bad\x00id"} {
		if err := svc.DeleteSceneProfile(badID); !errors.Is(err, ErrInvalidProfileID) {
			t.Errorf("DeleteSceneProfile(%q): expected ErrInvalidProfileID, got %v", badID, err)
		}
	}

	// Reject symlink/junction inside scene_profiles/
	outsideDir := filepath.Join(env.root, "outside_secret")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(outsideDir, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("do_not_delete"), 0o644); err != nil {
		t.Fatal(err)
	}

	sceneRoot := filepath.Join(env.backupDir, sceneProfilesDirName)
	if err := os.MkdirAll(sceneRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(sceneRoot, "scene_evil_link")
	createDirLinkOrJunction(t, outsideDir, linkPath)

	if err := svc.DeleteSceneProfile("scene_evil_link"); err == nil {
		t.Fatalf("expected symlink deletion to be rejected")
	}
	if got := mustReadFile(t, sentinel); got != "do_not_delete" {
		t.Fatalf("symlink target sentinel was modified or deleted: %q", got)
	}
}

func TestSmurfClone_MultiTarget_PreserveVideo_Rollback_AndGuards(t *testing.T) {
	env := newTestEnv(t)
	svc := env.service()

	writeTestAccount(t, env.steamDir, "1001", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg":       "main_keys",
		"local/cfg/cs2_user_convars_0_slot0.vcfg":    "main_convars",
		"local/cfg/cs2_machine_convars.vcfg":         "main_machine",
		"local/cfg/cs2_video.txt":                    "main_video_1280",
	}, "-freq 240 -novid")

	writeTestAccount(t, env.steamDir, "2002", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg":             "smurf2_keys",
		"local/cfg/cs2_user_convars_0_slot0.vcfg":          "smurf2_convars",
		"local/cfg/cs2_video.txt":                          "smurf2_video_1920",
		"remotecache.vdf":                                  "smurf2_cloud",
		"local/cfg/cs2_user_keys_0_slot0.vcfg_lastclouded": "smurf2_lastclouded",
	}, "-smurf2-lo")

	writeTestAccount(t, env.steamDir, "3003", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg":    "smurf3_keys",
		"local/cfg/cs2_user_convars_0_slot0.vcfg": "smurf3_convars",
		"local/cfg/cs2_video.txt":                 "smurf3_video_2560",
		"remotecache.vdf":                         "smurf3_cloud",
	}, "-smurf3-lo")

	// 1. Self-clone rejection
	if _, err := svc.CloneAccountConfig(SmurfCloneRequest{
		SourceAccountID:  "1001",
		TargetAccountIDs: []string{"2002", "1001"},
		Categories:       []string{backup.RestoreCategoryKeys},
	}); !errors.Is(err, ErrSelfCloneNotAllowed) {
		t.Fatalf("expected ErrSelfCloneNotAllowed, got %v", err)
	}
	// Ensure 2002 was NOT modified when self-clone rejected
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "2002", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "smurf2_keys" {
		t.Fatalf("2002 should be untouched after rejected self-clone, got %q", got)
	}

	// 2. Steam-running guard when launch_options included (fail-closed on both running and error)
	env.steamActive = true
	if _, err := svc.CloneAccountConfig(SmurfCloneRequest{
		SourceAccountID:  "1001",
		TargetAccountIDs: []string{"2002"},
		Categories:       []string{backup.RestoreCategoryKeys, backup.RestoreCategoryLaunchOptions},
	}); !errors.Is(err, ErrSteamRunning) {
		t.Fatalf("expected ErrSteamRunning when launch_options selected and Steam running, got %v", err)
	}
	env.steamActive = false
	env.steamErr = errors.New("process query failed")
	if _, err := svc.CloneAccountConfig(SmurfCloneRequest{
		SourceAccountID:  "1001",
		TargetAccountIDs: []string{"2002"},
		Categories:       []string{backup.RestoreCategoryLaunchOptions},
	}); err == nil {
		t.Fatalf("expected fail-closed error when Steam status check errors")
	}
	env.steamErr = nil

	// 3. Multi-target clone with PreserveTargetVideo=true (works even while Steam running since no launch_options)
	env.steamActive = true
	res, err := svc.CloneAccountConfig(SmurfCloneRequest{
		SourceAccountID:     "1001",
		TargetAccountIDs:    []string{"2002", "3003"},
		Categories:          []string{backup.RestoreCategoryKeys, backup.RestoreCategoryConvars, backup.RestoreCategoryVideo, backup.RestoreCategoryMachine},
		PreserveTargetVideo: true,
	})
	if err != nil {
		t.Fatalf("CloneAccountConfig(preserve video): %v", err)
	}
	if res.SourceSnapshotID == "" {
		t.Errorf("expected fresh source snapshot ID")
	}
	if res.TotalTargets != 2 || res.SuccessCount != 2 || res.FailedCount != 0 {
		t.Fatalf("unexpected clone summary: %+v", res)
	}
	for _, cat := range res.Categories {
		if cat == backup.RestoreCategoryVideo {
			t.Errorf("video category must be stripped when PreserveTargetVideo=true")
		}
	}

	for _, item := range res.Results {
		if !item.Success || item.RollbackSnapshotID == "" || item.CopiedCount == 0 {
			t.Errorf("unexpected target clone result: %+v", item)
		}
	}

	// Verify 2002 & 3003 received main's keys/convars/machine, preserved their own video & cloud files
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "2002", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "main_keys" {
		t.Errorf("2002 keys = %q, want main_keys", got)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "2002", "730", "local", "cfg", "cs2_video.txt")); got != "smurf2_video_1920" {
		t.Errorf("2002 video should be preserved, got %q", got)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "2002", "730", "remotecache.vdf")); got != "smurf2_cloud" {
		t.Errorf("2002 remotecache.vdf should be preserved, got %q", got)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "2002", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg_lastclouded")); got != "smurf2_lastclouded" {
		t.Errorf("2002 *_lastclouded should be preserved, got %q", got)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "3003", "730", "local", "cfg", "cs2_video.txt")); got != "smurf3_video_2560" {
		t.Errorf("3003 video should be preserved, got %q", got)
	}
	// Verify target 2002 rollback snapshot contains original smurf2_keys
	rb2002 := filepath.Join(env.backupDir, "snapshots", "2002", res.Results[0].RollbackSnapshotID, "local", "cfg", "cs2_user_keys_0_slot0.vcfg")
	if got := mustReadFile(t, rb2002); got != "smurf2_keys" {
		t.Errorf("2002 rollback snapshot should contain smurf2_keys, got %q", got)
	}

	// 4. Clone launch_options with Steam closed
	env.steamActive = false
	loRes, err := svc.CloneAccountConfig(SmurfCloneRequest{
		SourceAccountID:  "1001",
		TargetAccountIDs: []string{"2002"},
		Categories:       []string{backup.RestoreCategoryLaunchOptions},
	})
	if err != nil {
		t.Fatalf("CloneAccountConfig(launch_options): %v", err)
	}
	if loRes.SuccessCount != 1 || !loRes.Results[0].LaunchOptionsRestored {
		t.Fatalf("expected launch_options restored, got %+v", loRes)
	}
	if got, _ := env.steamSvc.GetLaunchOptions("2002"); got != "-freq 240 -novid" {
		t.Errorf("2002 launch options = %q, want -freq 240 -novid", got)
	}
}

func createPortableTestZip(t *testing.T, workDir, outZip string, files730, filesCFG map[string]string, launchOpts string) string {
	t.Helper()
	src730 := filepath.Join(workDir, "pkg_730")
	srcCFG := filepath.Join(workDir, "pkg_cfg")
	for rel, content := range files730 {
		full := filepath.Join(src730, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for rel, content := range filesCFG {
		full := filepath.Join(srcCFG, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	created, err := lan.CreateLANPackage(lan.PackageOptions{
		AccountID:             "8888",
		Name:                  "PlayerPortablePack",
		IncludeUserdata:       len(files730) > 0,
		UserdataDir:           src730,
		IncludeCfg:            len(filesCFG) > 0,
		CfgDir:                srcCFG,
		LaunchOptions:         launchOpts,
		LaunchOptionsCaptured: launchOpts != "",
		OutputPath:            outZip,
	})
	if err != nil {
		t.Fatalf("CreateLANPackage: %v", err)
	}
	return created
}

func TestNetcafeSession_PortableZIP_FullLifecycle_AndRestartSurvival(t *testing.T) {
	env := newTestEnv(t)
	svc := env.service()

	// Setup host netcafe PC state
	writeTestAccount(t, env.steamDir, "9999", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg":             "host_keys",
		"local/cfg/cs2_video.txt":                          "host_video_readonly",
		"remotecache.vdf":                                  "host_cloud_meta",
		"local/cfg/cs2_user_keys_0_slot0.vcfg_lastclouded": "host_lastclouded",
	}, "-host-orig-flag")

	hostVideoPath := filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_video.txt")
	if err := atomicfile.SetReadOnly(hostVideoPath, true); err != nil {
		t.Fatalf("SetReadOnly: %v", err)
	}
	defer func() { _ = atomicfile.SetReadOnly(hostVideoPath, false) }()

	// Original host game/csgo/cfg/ files
	hostCFGs := map[string]string{
		"valve_default.cfg": "host_valve_default",
		"autoexec.cfg":      "host_original_autoexec",
		"sub/host_sub.cfg":  "host_sub_cfg",
	}
	for rel, content := range hostCFGs {
		full := filepath.Join(env.cfgDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Build validated portable ZIP with user's config
	zipPath := createPortableTestZip(
		t,
		filepath.Join(env.root, "zip_stage"),
		filepath.Join(env.root, "player.zip"),
		map[string]string{
			"local/cfg/cs2_user_keys_0_slot0.vcfg": "player_keys",
			"local/cfg/cs2_video.txt":              "player_video",
			"local/cfg/player_extra.vcfg":          "player_extra",
		},
		map[string]string{
			"autoexec.cfg":      "player_autoexec",
			"player_custom.cfg": "player_custom_binds",
			"prac/smoke.cfg":    "player_smoke_lineup",
		},
		"-freq 240 +exec autoexec.cfg",
	)

	// Initially inactive
	st, err := svc.GetNetcafeSessionStatus()
	if err != nil || st.Active {
		t.Fatalf("expected inactive initial session, st=%+v err=%v", st, err)
	}

	// Enter with ApplyLaunchOptions=true while Steam running MUST fail closed
	env.steamActive = true
	if _, err := svc.EnterNetcafeSession(EnterNetcafeRequest{
		TargetAccountID:    "9999",
		SourceType:         NetcafeSourceZip,
		ZipPath:            zipPath,
		ApplyUserdata730:   true,
		ApplyGameCFG:       true,
		ApplyLaunchOptions: true,
	}); !errors.Is(err, ErrSteamRunning) {
		t.Fatalf("expected ErrSteamRunning on netcafe enter, got %v", err)
	}

	// Enter with Steam closed
	env.steamActive = false
	entered, err := svc.EnterNetcafeSession(EnterNetcafeRequest{
		TargetAccountID:    "9999",
		SourceType:         NetcafeSourceZip,
		ZipPath:            zipPath,
		ApplyUserdata730:   true,
		ApplyGameCFG:       true,
		ApplyLaunchOptions: true,
	})
	if err != nil {
		t.Fatalf("EnterNetcafeSession: %v", err)
	}
	if !entered.Active || entered.TempImportedSourceID == "" || !entered.AppliedUserdata730 || entered.AppliedCFGCount != 3 || !entered.LaunchOptionsModified {
		t.Fatalf("unexpected entered session status: %+v", entered)
	}
	if !entered.BaselineVideoReadOnly {
		t.Errorf("expected BaselineVideoReadOnly=true")
	}

	// Verify user's config is live while host Steam Cloud files remain intact
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "player_keys" {
		t.Errorf("live keys = %q, want player_keys", got)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "remotecache.vdf")); got != "host_cloud_meta" {
		t.Errorf("remotecache.vdf lost on enter: %q", got)
	}
	if got := mustReadFile(t, filepath.Join(env.cfgDir, "autoexec.cfg")); got != "player_autoexec" {
		t.Errorf("live autoexec = %q, want player_autoexec", got)
	}
	if got := mustReadFile(t, filepath.Join(env.cfgDir, "player_custom.cfg")); got != "player_custom_binds" {
		t.Errorf("live player_custom.cfg = %q", got)
	}
	if got, _ := env.steamSvc.GetLaunchOptions("9999"); got != "-freq 240 +exec autoexec.cfg" {
		t.Errorf("live launch options = %q", got)
	}

	// Simulate app restart with a brand-new Service instance!
	svcAfterRestart := env.service()
	reloaded, err := svcAfterRestart.GetNetcafeSessionStatus()
	if err != nil {
		t.Fatalf("GetNetcafeSessionStatus after restart: %v", err)
	}
	if !reloaded.Active || reloaded.SessionID != entered.SessionID || reloaded.TempImportedSourceID != entered.TempImportedSourceID {
		t.Fatalf("session did not survive restart: %+v vs %+v", reloaded, entered)
	}

	// Entering a second session while active MUST be rejected
	if _, err := svcAfterRestart.EnterNetcafeSession(EnterNetcafeRequest{
		TargetAccountID: "9999",
		SourceType:      NetcafeSourceZip,
		ZipPath:         zipPath,
	}); !errors.Is(err, ErrNetcafeSessionActive) {
		t.Fatalf("expected ErrNetcafeSessionActive, got %v", err)
	}

	// Simulate player creating an extra temporary CFG during the netcafe session
	midSessionCFG := filepath.Join(env.cfgDir, "mid_session_trace.cfg")
	if err := os.WriteFile(midSessionCFG, []byte("say gg\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Exiting while Steam is running MUST fail closed because launch options were modified
	env.steamActive = true
	if _, err := svcAfterRestart.ExitNetcafeSession(ExitNetcafeRequest{DeleteTempImport: true}); !errors.Is(err, ErrSteamRunning) {
		t.Fatalf("expected ErrSteamRunning on netcafe exit, got %v", err)
	}

	// Exit cleanly with Steam stopped
	env.steamActive = false
	exitRes, err := svcAfterRestart.ExitNetcafeSession(ExitNetcafeRequest{DeleteTempImport: true})
	if err != nil {
		t.Fatalf("ExitNetcafeSession: %v", err)
	}
	if !exitRes.RestoredUserdata730 || !exitRes.RestoredLaunchOptions || exitRes.DeletedTempImportID != entered.TempImportedSourceID {
		t.Fatalf("unexpected exit result: %+v", exitRes)
	}

	// Verify exact host 730 baseline restored + read-only restored + player extra file removed + cloud files preserved
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "host_keys" {
		t.Errorf("restored keys = %q, want host_keys", got)
	}
	if got := mustReadFile(t, hostVideoPath); got != "host_video_readonly" {
		t.Errorf("restored video = %q, want host_video_readonly", got)
	}
	if ro, err := atomicfile.IsReadOnly(hostVideoPath); err != nil || !ro {
		t.Errorf("expected host cs2_video.txt read-only restored, ro=%v err=%v", ro, err)
	}
	if _, err := os.Stat(filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "player_extra.vcfg")); !os.IsNotExist(err) {
		t.Errorf("player_extra.vcfg should be removed on exit")
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "remotecache.vdf")); got != "host_cloud_meta" {
		t.Errorf("remotecache.vdf lost on exit: %q", got)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg_lastclouded")); got != "host_lastclouded" {
		t.Errorf("*_lastclouded lost on exit: %q", got)
	}

	// Verify original host CFGs restored byte-for-byte
	for rel, want := range hostCFGs {
		if got := mustReadFile(t, filepath.Join(env.cfgDir, filepath.FromSlash(rel))); got != want {
			t.Errorf("host cfg %s = %q, want %q", rel, got, want)
		}
	}
	// Verify ONLY newly introduced CFGs & created empty subdir deleted
	for _, deletedRel := range []string{"player_custom.cfg", "prac/smoke.cfg", "prac", "mid_session_trace.cfg"} {
		if _, err := os.Stat(filepath.Join(env.cfgDir, filepath.FromSlash(deletedRel))); !os.IsNotExist(err) {
			t.Errorf("expected %s to be deleted on netcafe exit", deletedRel)
		}
	}

	// Verify original launch options restored
	if got, _ := env.steamSvc.GetLaunchOptions("9999"); got != "-host-orig-flag" {
		t.Errorf("restored launch options = %q, want -host-orig-flag", got)
	}

	// Verify temporary imported remote_* directory deleted
	if _, err := os.Stat(filepath.Join(env.backupDir, "userdata_backup", entered.TempImportedSourceID)); !os.IsNotExist(err) {
		t.Errorf("expected temp remote import %s to be deleted", entered.TempImportedSourceID)
	}

	// Verify netcafe_session/ removed and status now inactive
	if _, err := os.Stat(filepath.Join(env.backupDir, netcafeSessionDirName)); !os.IsNotExist(err) {
		t.Errorf("expected netcafe_session directory to be deleted")
	}
	finalStatus, err := svcAfterRestart.GetNetcafeSessionStatus()
	if err != nil || finalStatus.Active {
		t.Fatalf("expected inactive status after exit, st=%+v err=%v", finalStatus, err)
	}
}

func TestNetcafeSession_FromExistingBackup_AndTamperedZipRejection(t *testing.T) {
	env := newTestEnv(t)
	svc := env.service()

	// Create existing local account 1001 backup + host account 9999
	writeTestAccount(t, env.steamDir, "1001", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "backup1001_keys",
	}, "-backup-lo")
	if err := env.backupSvc.BackupUser("1001"); err != nil {
		t.Fatalf("BackupUser(1001): %v", err)
	}
	writeTestAccount(t, env.steamDir, "9999", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "host_keys",
		"remotecache.vdf":                      "host_cloud",
	}, "-host-lo")

	// Tampered portable ZIP must be rejected BEFORE mutating host
	validZip := createPortableTestZip(
		t,
		filepath.Join(env.root, "tamper_stage"),
		filepath.Join(env.root, "good.zip"),
		map[string]string{"local/cfg/cs2_user_keys_0_slot0.vcfg": "good_keys"},
		nil,
		"",
	)
	tamperedZip := filepath.Join(env.root, "tampered.zip")
	zr, err := zip.OpenReader(validZip)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(filepath.ToSlash(f.Name), "cs2_user_keys_0_slot0.vcfg") {
			data = []byte("TAMPERED_PAYLOAD")
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	zr.Close()
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tamperedZip, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.EnterNetcafeSession(EnterNetcafeRequest{
		TargetAccountID: "9999",
		SourceType:      NetcafeSourceZip,
		ZipPath:         tamperedZip,
	}); err == nil {
		t.Fatalf("expected tampered ZIP to fail SHA-256 verification")
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "host_keys" {
		t.Fatalf("host keys should be untouched after tampered zip rejection, got %q", got)
	}

	// Enter from existing local backup "1001"
	entered, err := svc.EnterNetcafeSession(EnterNetcafeRequest{
		TargetAccountID: "9999",
		SourceType:      NetcafeSourceBackup,
		SourceBackupID:  "1001",
	})
	if err != nil {
		t.Fatalf("EnterNetcafeSession(backup): %v", err)
	}
	if entered.TempImportedSourceID != "" {
		t.Errorf("existing backup should not set TempImportedSourceID, got %q", entered.TempImportedSourceID)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "backup1001_keys" {
		t.Errorf("expected backup1001_keys applied, got %q", got)
	}

	// Exit with DeleteTempImport=true MUST NOT delete existing local backup "1001"
	exitRes, err := svc.ExitNetcafeSession(ExitNetcafeRequest{DeleteTempImport: true})
	if err != nil {
		t.Fatalf("ExitNetcafeSession(backup): %v", err)
	}
	if exitRes.DeletedTempImportID != "" {
		t.Errorf("should not delete existing backup, got DeletedTempImportID=%q", exitRes.DeletedTempImportID)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, "userdata_backup", "1001", "730")); err != nil {
		t.Errorf("existing backup 1001 should remain intact: %v", err)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "host_keys" {
		t.Errorf("host keys should be restored to host_keys, got %q", got)
	}
}

func TestSceneProfiles_UpdateAndDefaultApplyBehavior(t *testing.T) {
	env := newTestEnv(t)
	svc := env.service()

	autoexecPath := filepath.Join(env.cfgDir, "autoexec.cfg")
	if err := os.WriteFile(autoexecPath, []byte("fps_max 400\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestAccount(t, env.steamDir, "1001", map[string]string{
		"local/cfg/cs2_video.txt": "VID_V1",
	}, "-freq 240")

	saved, err := svc.SaveSceneProfile(SaveSceneRequest{
		Name:                 "录集锦",
		Icon:                 "video",
		AccountID:            "1001",
		IncludeAutoexec:      true,
		IncludeVideo:         true,
		IncludeLaunchOptions: true,
	})
	if err != nil {
		t.Fatalf("SaveSceneProfile: %v", err)
	}

	// Update existing scene by ID: drop video, keep autoexec + launch_options
	updated, err := svc.SaveSceneProfile(SaveSceneRequest{
		ID:                   saved.ID,
		Name:                 "录集锦 v2",
		Icon:                 "video",
		AccountID:            "1001",
		IncludeAutoexec:      true,
		IncludeVideo:         false,
		IncludeLaunchOptions: true,
	})
	if err != nil {
		t.Fatalf("SaveSceneProfile(update): %v", err)
	}
	if updated.ID != saved.ID || updated.CreatedAt != saved.CreatedAt || updated.UpdatedAt == saved.UpdatedAt {
		t.Fatalf("update metadata mismatch: old=%+v new=%+v", saved, updated)
	}
	if updated.HasVideo {
		t.Errorf("expected HasVideo=false after update")
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, sceneProfilesDirName, saved.ID, "cs2_video.txt")); !os.IsNotExist(err) {
		t.Errorf("expected stale cs2_video.txt pruned on update")
	}

	// Mutate autoexec and launch options, then apply with all Apply* booleans false (default)
	// while Steam is running: autoexec applies, launch_options stays opt-in (not mutated).
	if err := os.WriteFile(autoexecPath, []byte("fps_max 120\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := env.steamSvc.SetLaunchOptions("1001", "-freq 60"); err != nil {
		t.Fatal(err)
	}

	env.steamActive = true
	res, err := svc.ApplySceneProfile(ApplySceneRequest{
		ProfileID: saved.ID,
		AccountID: "1001",
	})
	if err != nil {
		t.Fatalf("ApplySceneProfile(default): %v", err)
	}
	if !res.AutoexecApplied || res.LaunchOptionsApplied {
		t.Fatalf("expected autoexec applied and launch_options opt-in skipped, got %+v", res)
	}
	if got := mustReadFile(t, autoexecPath); got != "fps_max 400\n" {
		t.Errorf("autoexec = %q, want fps_max 400", got)
	}
	if lo, _ := env.steamSvc.GetLaunchOptions("1001"); lo != "-freq 60" {
		t.Errorf("launch options should remain -freq 60, got %q", lo)
	}
}

func TestSmurfClone_EdgeCases_EmptyAfterStripAndRemoteSource(t *testing.T) {
	env := newTestEnv(t)
	svc := env.service()

	writeTestAccount(t, env.steamDir, "2002", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "old_keys",
	}, "")

	// Only video selected + PreserveTargetVideo=true -> clear error
	if _, err := svc.CloneAccountConfig(SmurfCloneRequest{
		SourceAccountID:     "1001",
		TargetAccountIDs:    []string{"2002"},
		Categories:          []string{backup.RestoreCategoryVideo},
		PreserveTargetVideo: true,
	}); err == nil {
		t.Fatalf("expected error when video is sole category and PreserveTargetVideo=true")
	}

	// Cloning from an archived mirror / remote_* source (no live userdata/<sourceID>/730)
	remoteDir := filepath.Join(env.backupDir, "userdata_backup", "remote_20270102_120000", "730", "local", "cfg")
	if err := os.MkdirAll(remoteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(remoteDir, "cs2_user_keys_0_slot0.vcfg"), []byte("remote_keys"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := svc.CloneAccountConfig(SmurfCloneRequest{
		SourceAccountID:  "remote_20270102_120000",
		TargetAccountIDs: []string{"2002"},
		Categories:       []string{backup.RestoreCategoryKeys},
	})
	if err != nil {
		t.Fatalf("CloneAccountConfig(remote source): %v", err)
	}
	if res.SuccessCount != 1 {
		t.Fatalf("unexpected remote clone result: %+v", res)
	}
	if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "2002", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "remote_keys" {
		t.Errorf("2002 keys = %q, want remote_keys", got)
	}
}

func TestNetcafeSession_ExitSkipsSymlinkAndSupportsSkipLaunchOptions(t *testing.T) {
	env := newTestEnv(t)
	svc := env.service()

	writeTestAccount(t, env.steamDir, "9999", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "host_keys",
	}, "-host-lo")
	if err := os.WriteFile(filepath.Join(env.cfgDir, "host.cfg"), []byte("host\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	zipPath := createPortableTestZip(
		t,
		filepath.Join(env.root, "sym_stage"),
		filepath.Join(env.root, "sym.zip"),
		map[string]string{"local/cfg/cs2_user_keys_0_slot0.vcfg": "guest_keys"},
		map[string]string{"guest.cfg": "guest\n"},
		"-guest-lo",
	)

	env.steamActive = false
	if _, err := svc.EnterNetcafeSession(EnterNetcafeRequest{
		TargetAccountID:    "9999",
		ZipPath:            zipPath,
		ApplyUserdata730:   true,
		ApplyGameCFG:       true,
		ApplyLaunchOptions: true,
	}); err != nil {
		t.Fatalf("EnterNetcafeSession: %v", err)
	}

	// Plant a symlinked file (or junction dir) inside cfgDir pointing outside; exit MUST NOT touch outside target.
	outsideDir := filepath.Join(env.root, "outside_netcafe")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "secret.cfg")
	if err := os.WriteFile(outsideFile, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(env.cfgDir, "linked_sub")
	createDirLinkOrJunction(t, outsideDir, linkDir)

	// Exit with Steam running + SkipLaunchOptions=true should still restore files & emit warning
	env.steamActive = true
	res, err := svc.ExitNetcafeSession(ExitNetcafeRequest{
		DeleteTempImport:  true,
		SkipLaunchOptions: true,
	})
	if err != nil {
		t.Fatalf("ExitNetcafeSession(SkipLaunchOptions): %v", err)
	}
	if res.RestoredLaunchOptions || len(res.Warnings) == 0 {
		t.Fatalf("expected skipped launch options warning, got %+v", res)
	}
	if got := mustReadFile(t, outsideFile); got != "precious" {
		t.Fatalf("external symlink target was damaged: %q", got)
	}
	if _, err := os.Stat(filepath.Join(env.cfgDir, "guest.cfg")); !os.IsNotExist(err) {
		t.Errorf("guest.cfg should have been deleted")
	}
	if got := mustReadFile(t, filepath.Join(env.cfgDir, "host.cfg")); got != "host\n" {
		t.Errorf("host.cfg should be restored, got %q", got)
	}
}

func TestNetcafeSession_MidFlightApplyFailureRestoresHost730(t *testing.T) {
	t.Run("mid-flight Enter failure keeps AppliedUserdata730 persisted and Exit restores host 730", func(t *testing.T) {
		env := newTestEnv(t)
		svc := env.service()

		writeTestAccount(t, env.steamDir, "9999", map[string]string{
			"local/cfg/cs2_user_keys_0_slot0.vcfg": "host_precious_keys",
			"local/cfg/cs2_video.txt":              "host_precious_video",
			"remotecache.vdf":                      "host_cloud_meta",
		}, "-host-lo")
		hostVideo := filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_video.txt")
		if err := atomicfile.SetReadOnly(hostVideo, true); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = atomicfile.SetReadOnly(hostVideo, false) }()

		// Create a directory inside cfgDir with the exact filename of a guest CFG file so step 5
		// fails mid-flight AFTER step 4 has already wiped & replaced host 730/.
		if err := os.MkdirAll(filepath.Join(env.cfgDir, "collide.cfg"), 0o755); err != nil {
			t.Fatal(err)
		}

		zipPath := createPortableTestZip(
			t,
			filepath.Join(env.root, "midflight_stage"),
			filepath.Join(env.root, "midflight.zip"),
			map[string]string{
				"local/cfg/cs2_user_keys_0_slot0.vcfg": "guest_keys",
				"local/cfg/cs2_video.txt":              "guest_video",
			},
			map[string]string{
				"collide.cfg": "guest_collide_content\n",
			},
			"-guest-lo",
		)

		env.steamActive = false
		if _, err := svc.EnterNetcafeSession(EnterNetcafeRequest{
			TargetAccountID:    "9999",
			SourceType:         NetcafeSourceZip,
			ZipPath:            zipPath,
			ApplyUserdata730:   true,
			ApplyGameCFG:       true,
			ApplyLaunchOptions: true,
		}); err == nil {
			t.Fatalf("expected EnterNetcafeSession to fail mid-flight on colliding CFG directory")
		}

		// Session MUST remain active with AppliedUserdata730=true so recovery restores host 730/.
		st, err := svc.GetNetcafeSessionStatus()
		if err != nil {
			t.Fatalf("GetNetcafeSessionStatus: %v", err)
		}
		if !st.Active || !st.BaselineHad730 || !st.AppliedUserdata730 {
			t.Fatalf("expected active recoverable session with AppliedUserdata730=true, got %+v", st)
		}

		// ExitNetcafeSession MUST restore host 730/ completely and preserve remotecache.vdf.
		exitRes, err := svc.ExitNetcafeSession(ExitNetcafeRequest{DeleteTempImport: true})
		if err != nil {
			t.Fatalf("ExitNetcafeSession recovery failed: %v", err)
		}
		if !exitRes.RestoredUserdata730 {
			t.Fatalf("expected RestoredUserdata730=true on recovery, got %+v", exitRes)
		}
		if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "host_precious_keys" {
			t.Errorf("host keys not restored after mid-flight failure: got %q", got)
		}
		if got := mustReadFile(t, hostVideo); got != "host_precious_video" {
			t.Errorf("host video not restored after mid-flight failure: got %q", got)
		}
		if ro, err := atomicfile.IsReadOnly(hostVideo); err != nil || !ro {
			t.Errorf("host video read-only bit not restored: ro=%v err=%v", ro, err)
		}
		if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "remotecache.vdf")); got != "host_cloud_meta" {
			t.Errorf("remotecache.vdf lost on recovery: got %q", got)
		}
	})

	t.Run("legacy or crash-interrupted session with AppliedUserdata730=false still restores baseline_730", func(t *testing.T) {
		env := newTestEnv(t)
		svc := env.service()

		writeTestAccount(t, env.steamDir, "9999", map[string]string{
			"remotecache.vdf": "host_cloud_keep",
		}, "")

		// Simulate a crash right after wiping host 730/ where session.json still had AppliedUserdata730=false
		// while BaselineHad730=true and baseline_730/ exists on disk.
		sessionDir := filepath.Join(env.backupDir, netcafeSessionDirName)
		baselineCfgDir := filepath.Join(sessionDir, netcafeBaseline730Dir, "local", "cfg")
		if err := os.MkdirAll(baselineCfgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(baselineCfgDir, "cs2_user_keys_0_slot0.vcfg"), []byte("recovered_host_keys"), 0o644); err != nil {
			t.Fatal(err)
		}
		metaBytes, _ := json.MarshalIndent(NetcafeSessionStatus{
			Active:               true,
			SessionID:            "netcafe_crash_sim",
			TargetAccountID:      "9999",
			BaselineHad730:       true,
			AppliedUserdata730:   false,
			BaselineCFGInventory: []string{},
			AddedCFGFiles:        []string{},
		}, "", "  ")
		if err := os.WriteFile(filepath.Join(sessionDir, netcafeSessionMetaFile), metaBytes, 0o644); err != nil {
			t.Fatal(err)
		}

		exitRes, err := svc.ExitNetcafeSession(ExitNetcafeRequest{})
		if err != nil {
			t.Fatalf("ExitNetcafeSession failed: %v", err)
		}
		if !exitRes.RestoredUserdata730 {
			t.Fatalf("expected RestoredUserdata730=true whenever BaselineHad730 && baseline_730 exists, got %+v", exitRes)
		}
		if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); got != "recovered_host_keys" {
			t.Errorf("host 730 keys lost instead of restored: got %q", got)
		}
		if got := mustReadFile(t, filepath.Join(env.steamDir, "userdata", "9999", "730", "remotecache.vdf")); got != "host_cloud_keep" {
			t.Errorf("remotecache.vdf lost: got %q", got)
		}
	})
}

func TestProfiles_SymlinkLive730RejectedAndTransientRemoveRetry(t *testing.T) {
	t.Run("retryTransientRemoveAll retries transient directory-not-empty errors", func(t *testing.T) {
		dir := filepath.Join(testutil.TempDir(t), "to_remove")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		attempts := 0
		err := retryTransientRemoveAll(dir, func(p string) error {
			attempts++
			if attempts < 3 {
				return errors.New("remove dir: The directory is not empty.")
			}
			return os.RemoveAll(p)
		})
		if err != nil {
			t.Fatalf("expected retry to succeed on 3rd attempt, got %v", err)
		}
		if attempts != 3 {
			t.Fatalf("expected 3 attempts, got %d", attempts)
		}

		// Non-transient errors must stop immediately without wasting retries.
		nonTransientAttempts := 0
		nonTransientErr := retryTransientRemoveAll(dir, func(p string) error {
			nonTransientAttempts++
			return errors.New("fatal permanent failure")
		})
		if nonTransientErr == nil || nonTransientAttempts != 1 {
			t.Fatalf("expected 1 attempt for non-transient error, got attempts=%d err=%v", nonTransientAttempts, nonTransientErr)
		}
	})

	t.Run("ApplySceneProfile and EnterNetcafeSession reject symlinked live 730 dir", func(t *testing.T) {
		env := newTestEnv(t)
		svc := env.service()

		// Prepare a real scene profile with userdata_730 from account 1001.
		writeTestAccount(t, env.steamDir, "1001", map[string]string{
			"local/cfg/cs2_user_keys_0_slot0.vcfg": "scene_keys",
		}, "")
		saved, err := svc.SaveSceneProfile(SaveSceneRequest{
			Name:               "symlink-guard-scene",
			AccountID:          "1001",
			IncludeUserdata730: true,
		})
		if err != nil {
			t.Fatalf("SaveSceneProfile: %v", err)
		}

		// Make target account 2002's 730/ a symlink/junction pointing outside Steam userdata.
		outside := filepath.Join(env.root, "outside_precious_730")
		if err := os.MkdirAll(filepath.Join(outside, "local", "cfg"), 0o755); err != nil {
			t.Fatal(err)
		}
		preciousFile := filepath.Join(outside, "local", "cfg", "keep.txt")
		if err := os.WriteFile(preciousFile, []byte("DO_NOT_DELETE"), 0o644); err != nil {
			t.Fatal(err)
		}
		acct2002Dir := filepath.Join(env.steamDir, "userdata", "2002")
		if err := os.MkdirAll(acct2002Dir, 0o755); err != nil {
			t.Fatal(err)
		}
		createDirLinkOrJunction(t, outside, filepath.Join(acct2002Dir, "730"))

		if _, err := svc.ApplySceneProfile(ApplySceneRequest{
			ProfileID:        saved.ID,
			AccountID:        "2002",
			ApplyUserdata730: true,
		}); !errors.Is(err, atomicfile.ErrSymlinkRejected) {
			t.Fatalf("expected ErrSymlinkRejected on ApplySceneProfile into symlinked 730/, got %v", err)
		}

		if err := env.backupSvc.BackupUser("1001"); err != nil {
			t.Fatalf("BackupUser(1001): %v", err)
		}
		if _, err := svc.EnterNetcafeSession(EnterNetcafeRequest{
			TargetAccountID:  "2002",
			SourceType:       NetcafeSourceBackup,
			SourceBackupID:   "1001",
			ApplyUserdata730: true,
		}); !errors.Is(err, atomicfile.ErrSymlinkRejected) {
			t.Fatalf("expected ErrSymlinkRejected on EnterNetcafeSession into symlinked 730/, got %v", err)
		}

		if got := mustReadFile(t, preciousFile); got != "DO_NOT_DELETE" {
			t.Fatalf("external symlink target was damaged: %q", got)
		}
	})

	t.Run("concurrent ListSceneProfiles and Save/Delete is race-free", func(t *testing.T) {
		env := newTestEnv(t)
		svc := env.service()
		if err := os.WriteFile(filepath.Join(env.cfgDir, "autoexec.cfg"), []byte("fps_max 300\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		errCh := make(chan error, 20)
		for i := 0; i < 4; i++ {
			i := i
			wg.Add(1)
			go func() {
				defer wg.Done()
				p, err := svc.SaveSceneProfile(SaveSceneRequest{
					Name:            fmt.Sprintf("concurrent_%d", i),
					IncludeAutoexec: true,
				})
				if err != nil {
					errCh <- err
					return
				}
				if _, err := svc.ListSceneProfiles(); err != nil {
					errCh <- err
					return
				}
				if _, err := svc.GetNetcafeSessionStatus(); err != nil {
					errCh <- err
					return
				}
				if err := svc.DeleteSceneProfile(p.ID); err != nil {
					errCh <- err
				}
			}()
		}
		wg.Wait()
		close(errCh)
		for e := range errCh {
			t.Fatalf("concurrent profile operation failed: %v", e)
		}
	})
}
