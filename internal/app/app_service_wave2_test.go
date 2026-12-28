package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/lan"
	"cs2backup/internal/testutil"
)

func TestAppService_ConfigFileReadOnlyAndSaveRestore(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamPath := filepath.Join(tempDir, "Steam")
	accountID := "123456789"
	userCfgDir := filepath.Join(steamPath, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(userCfgDir, 0o755); err != nil {
		t.Fatalf("mkdir userCfgDir: %v", err)
	}

	videoFile := filepath.Join(userCfgDir, "cs2_video.txt")
	if err := os.WriteFile(videoFile, []byte("initial"), 0o644); err != nil {
		t.Fatalf("write videoFile: %v", err)
	}
	if err := atomicfile.SetReadOnly(videoFile, true); err != nil {
		t.Fatalf("SetReadOnly(true): %v", err)
	}
	t.Cleanup(func() {
		_ = atomicfile.SetReadOnly(videoFile, false)
	})

	svc := NewAppServiceWithConfigDir(configDir)
	if err := svc.SetSteamPath(steamPath); err != nil {
		t.Fatalf("SetSteamPath: %v", err)
	}

	ro, err := svc.GetConfigFileReadOnly(accountID, "cs2_video.txt")
	if err != nil {
		t.Fatalf("GetConfigFileReadOnly: %v", err)
	}
	if !ro {
		t.Fatalf("expected cs2_video.txt to be read-only")
	}

	// Save with restoreReadOnly=true -> content updated and read-only lock restored
	if err := svc.SaveConfigFileText(accountID, "cs2_video.txt", "updated-locked", true); err != nil {
		t.Fatalf("SaveConfigFileText(restoreReadOnly=true): %v", err)
	}
	got, err := svc.ReadConfigFile(accountID, "cs2_video.txt")
	if err != nil || got != "updated-locked" {
		t.Fatalf("ReadConfigFile = (%q, %v), want %q", got, err, "updated-locked")
	}
	ro, err = svc.GetConfigFileReadOnly(accountID, "cs2_video.txt")
	if err != nil || !ro {
		t.Fatalf("expected read-only restored after save, got (%v, %v)", ro, err)
	}

	// Save with restoreReadOnly=false -> content updated and read-only cleared
	if err := svc.SaveConfigFileText(accountID, "cs2_video.txt", "updated-unlocked", false); err != nil {
		t.Fatalf("SaveConfigFileText(restoreReadOnly=false): %v", err)
	}
	ro, err = svc.GetConfigFileReadOnly(accountID, "cs2_video.txt")
	if err != nil || ro {
		t.Fatalf("expected read-only cleared after save(false), got (%v, %v)", ro, err)
	}
}

func TestAppService_GetRemoteBackupsIncludesCfgOnlyAndDeleteRemoteBackup(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	backupPath := filepath.Join(tempDir, "backup")

	// Create a cfg-only remote backup (no 730/ subdir)
	remoteID := "remote_20261226_120000"
	remoteDir := filepath.Join(backupPath, "userdata_backup", remoteID)
	if err := os.MkdirAll(filepath.Join(remoteDir, "cfg"), 0o755); err != nil {
		t.Fatalf("mkdir remote cfg: %v", err)
	}
	if err := os.WriteFile(filepath.Join(remoteDir, "cfg", "autoexec.cfg"), []byte("fps_max 0\n"), 0o644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}
	remoteInfo := `{"account_id":"` + remoteID + `","username":"CfgOnlyPeer","source_name":"Laptop","download_time":"2026-12-26 12:00:00","type":"remote"}`
	if err := os.WriteFile(filepath.Join(remoteDir, "remote_info.json"), []byte(remoteInfo), 0o644); err != nil {
		t.Fatalf("write remote_info.json: %v", err)
	}

	svc := NewAppServiceWithConfigDir(configDir)
	if err := svc.SetBackupPath(backupPath); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}

	var emitted []string
	svc.SetEventEmitter(func(_ context.Context, name string, data ...interface{}) {
		emitted = append(emitted, name)
	})

	// GetBackedUpAccounts should NOT include cfg-only remote, but GetRemoteBackups MUST include it
	backedUp, err := svc.GetBackedUpAccounts()
	if err != nil {
		t.Fatalf("GetBackedUpAccounts: %v", err)
	}
	for _, acc := range backedUp {
		if acc == remoteID {
			t.Fatalf("cfg-only remote %s should not be in GetBackedUpAccounts", remoteID)
		}
	}

	remotes := svc.GetRemoteBackups()
	if len(remotes) != 1 || remotes[0].AccountID != remoteID {
		t.Fatalf("expected cfg-only remote %s in GetRemoteBackups, got %+v", remoteID, remotes)
	}
	if !strings.Contains(remotes[0].Username, "CfgOnlyPeer") {
		t.Fatalf("expected metadata username in remote card, got %q", remotes[0].Username)
	}

	// DeleteRemoteBackup rejects traversal / non-remote
	if err := svc.DeleteRemoteBackup("123456789"); err == nil {
		t.Fatalf("expected error deleting non-remote backup")
	}
	if err := svc.DeleteRemoteBackup("../outside"); err == nil {
		t.Fatalf("expected error on traversal remote ID")
	}

	// DeleteRemoteBackup removes the remote backup and emits backup:updated
	if err := svc.DeleteRemoteBackup(remoteID); err != nil {
		t.Fatalf("DeleteRemoteBackup: %v", err)
	}
	if _, err := os.Stat(remoteDir); !os.IsNotExist(err) {
		t.Fatalf("expected remoteDir to be removed, stat err = %v", err)
	}
	if len(svc.GetRemoteBackups()) != 0 {
		t.Fatalf("expected empty remote backups after deletion")
	}
	foundEvent := false
	for _, ev := range emitted {
		if ev == "backup:updated" {
			foundEvent = true
			break
		}
	}
	if !foundEvent {
		t.Fatalf("expected backup:updated event after DeleteRemoteBackup, got %v", emitted)
	}
}

func TestAppService_ExportAndImportPortablePackageRoundtrip(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	backupPath := filepath.Join(tempDir, "backup")
	accountID := "777888999"

	// Prepare backed up 730 and cs2_cfg
	user730 := filepath.Join(backupPath, "userdata_backup", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(user730, 0o755); err != nil {
		t.Fatalf("mkdir user730: %v", err)
	}
	if err := os.WriteFile(filepath.Join(user730, "cs2_user_keys_0_slot0.vcfg"), []byte("keys-data"), 0o644); err != nil {
		t.Fatalf("write keys: %v", err)
	}
	cfgDir := filepath.Join(backupPath, "cs2_cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir cs2_cfg: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte("echo portable\n"), 0o644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}

	svc := NewAppServiceWithConfigDir(configDir)
	if err := svc.SetBackupPath(backupPath); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}

	// 1. User cancels export -> returns "", nil
	svc.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		return "", nil
	})
	cancelledPath, err := svc.ExportPortablePackage(accountID, "MyPortable", true, true)
	if err != nil || cancelledPath != "" {
		t.Fatalf("expected cancelled export to return (\"\", nil), got (%q, %v)", cancelledPath, err)
	}

	// 2. Export to chosen path
	chosenZip := filepath.Join(tempDir, "exports", "portable_out.zip")
	svc.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		if !strings.HasSuffix(defaultFilename, ".zip") {
			t.Errorf("expected defaultFilename to end with .zip, got %q", defaultFilename)
		}
		return chosenZip, nil
	})
	exportedPath, err := svc.ExportPortablePackage(accountID, "MyPortable", true, true)
	if err != nil {
		t.Fatalf("ExportPortablePackage failed: %v", err)
	}
	if exportedPath != chosenZip {
		t.Fatalf("expected exportedPath %q, got %q", chosenZip, exportedPath)
	}
	val, err := lan.ValidatePackage(exportedPath)
	if err != nil || !val.AllValid {
		t.Fatalf("exported portable ZIP failed validation: %+v, err=%v", val, err)
	}

	// 3. User cancels import -> returns nil, nil
	svc.SetSingleFilePicker(func(title, filterDisplay, filterPattern string) (string, error) {
		return "", nil
	})
	if res, err := svc.ImportPortablePackage(); err != nil || res != nil {
		t.Fatalf("expected cancelled import to return (nil, nil), got (%+v, %v)", res, err)
	}

	// 4. Import exported ZIP -> unpacks into remote_<ts> and emits backup:updated
	var emitted []string
	svc.SetEventEmitter(func(_ context.Context, name string, data ...interface{}) {
		emitted = append(emitted, name)
	})
	svc.SetSingleFilePicker(func(title, filterDisplay, filterPattern string) (string, error) {
		return exportedPath, nil
	})
	res, err := svc.ImportPortablePackage()
	if err != nil {
		t.Fatalf("ImportPortablePackage failed: %v", err)
	}
	if res == nil || !strings.HasPrefix(res.AccountID, "remote_") {
		t.Fatalf("expected remote_* import result, got %+v", res)
	}
	if _, err := os.Stat(filepath.Join(res.DestDir, "730", "local", "cfg", "cs2_user_keys_0_slot0.vcfg")); err != nil {
		t.Fatalf("expected unpacked userdata file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(res.DestDir, "cfg", "autoexec.cfg")); err != nil {
		t.Fatalf("expected unpacked cfg file: %v", err)
	}
	foundEvent := false
	for _, ev := range emitted {
		if ev == "backup:updated" {
			foundEvent = true
			break
		}
	}
	if !foundEvent {
		t.Fatalf("expected backup:updated event after ImportPortablePackage, got %v", emitted)
	}
}

func TestAppService_LANSettingsPersistAndHydrateAcrossRestart(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")

	svc1 := NewAppServiceWithConfigDir(configDir)
	defer svc1.Shutdown()

	if err := svc1.SetLANBindAddress("127.0.0.1"); err != nil {
		t.Fatalf("SetLANBindAddress: %v", err)
	}
	if err := svc1.SetLANRateLimit(5 * 1024 * 1024); err != nil {
		t.Fatalf("SetLANRateLimit: %v", err)
	}
	if err := svc1.ToggleLANPin(true); err != nil {
		t.Fatalf("ToggleLANPin: %v", err)
	}
	if err := svc1.AddManualDevice("192.168.50.10", 8765); err != nil {
		t.Fatalf("AddManualDevice 1: %v", err)
	}
	if err := svc1.AddManualDevice("192.168.50.20", 9001); err != nil {
		t.Fatalf("AddManualDevice 2: %v", err)
	}
	if err := svc1.RemoveManualDevice("192.168.50.10", 8765); err != nil {
		t.Fatalf("RemoveManualDevice: %v", err)
	}
	if err := svc1.StartLANServer(0, "Persistent-Host"); err != nil {
		t.Fatalf("StartLANServer: %v", err)
	}
	startedStatus, err := svc1.GetLANServerStatus()
	if err != nil {
		t.Fatalf("GetLANServerStatus: %v", err)
	}
	boundPort := startedStatus.Port
	_ = svc1.StopLANServer()

	// Simulate app restart with the same configDir
	svc2 := NewAppServiceWithConfigDir(configDir)
	defer svc2.Shutdown()

	status2, err := svc2.GetLANServerStatus()
	if err != nil {
		t.Fatalf("svc2 GetLANServerStatus: %v", err)
	}
	if status2.Port != boundPort {
		t.Errorf("hydrated Port = %d, want %d", status2.Port, boundPort)
	}
	if status2.ShareName != "Persistent-Host" {
		t.Errorf("hydrated ShareName = %q, want %q", status2.ShareName, "Persistent-Host")
	}
	if status2.BindAddress != "127.0.0.1" {
		t.Errorf("hydrated BindAddress = %q, want %q", status2.BindAddress, "127.0.0.1")
	}
	if status2.RateLimit != 5*1024*1024 {
		t.Errorf("hydrated RateLimit = %d, want %d", status2.RateLimit, 5*1024*1024)
	}
	if !status2.PINEnabled {
		t.Errorf("hydrated PINEnabled = false, want true")
	}

	devices2, err := svc2.GetDiscoveredDevices()
	if err != nil {
		t.Fatalf("svc2 GetDiscoveredDevices: %v", err)
	}
	if len(devices2) != 1 || devices2[0].IP != "192.168.50.20" || devices2[0].Port != 9001 || !devices2[0].IsManual {
		t.Fatalf("expected only remaining manual device 192.168.50.20:9001, got %+v", devices2)
	}
}

func TestAppService_DeleteLANPackageValidationAndCleanup(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	backupPath := filepath.Join(tempDir, "backup")
	accountID := "123456789"

	user730 := filepath.Join(backupPath, "userdata_backup", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(user730, 0o755); err != nil {
		t.Fatalf("mkdir user730: %v", err)
	}
	if err := os.WriteFile(filepath.Join(user730, "autoexec.cfg"), []byte("fps_max 0\n"), 0o644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}

	svc := NewAppServiceWithConfigDir(configDir)
	if err := svc.SetBackupPath(backupPath); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}

	// Create a legitimate package inside <backupPath>/lan_packages/
	pkgPath, err := svc.CreateLANPackage(accountID, "CleanupTest", false, true)
	if err != nil {
		t.Fatalf("CreateLANPackage: %v", err)
	}

	// Create an outside zip and a non-zip file inside lan_packages
	outsideZip := filepath.Join(tempDir, "outside.zip")
	if err := os.WriteFile(outsideZip, []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outsideZip: %v", err)
	}
	nonZipInside := filepath.Join(backupPath, "lan_packages", "notes.txt")
	if err := os.WriteFile(nonZipInside, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write nonZipInside: %v", err)
	}

	// Reject paths outside lan_packages, traversal, or non-.zip
	if err := svc.DeleteLANPackage(outsideZip); err == nil {
		t.Fatalf("expected error deleting zip outside lan_packages")
	}
	if err := svc.DeleteLANPackage(filepath.Join(backupPath, "lan_packages", "..", "..", "outside.zip")); err == nil {
		t.Fatalf("expected error on path traversal")
	}
	if err := svc.DeleteLANPackage(nonZipInside); err == nil {
		t.Fatalf("expected error deleting non-.zip file")
	}
	if _, err := os.Stat(outsideZip); err != nil {
		t.Fatalf("outside.zip must not be deleted: %v", err)
	}

	// Delete legitimate package -> removes from lanServer shared list AND deletes file
	if err := svc.DeleteLANPackage(pkgPath); err != nil {
		t.Fatalf("DeleteLANPackage failed: %v", err)
	}
	if _, err := os.Stat(pkgPath); !os.IsNotExist(err) {
		t.Fatalf("expected pkgPath to be removed, stat err=%v", err)
	}
	status, _ := svc.GetLANServerStatus()
	for _, zp := range status.SharedZIPPaths {
		if zp == pkgPath {
			t.Fatalf("expected deleted zip to be removed from lanServer.SharedZIPPaths")
		}
	}
}
