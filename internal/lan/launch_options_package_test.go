package lan

import (
	"archive/zip"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func readZipEntryString(t *testing.T, zipPath, entryName string) (string, bool) {
	t.Helper()
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip %s: %v", zipPath, err)
	}
	defer r.Close()
	for _, f := range r.File {
		if filepath.ToSlash(f.Name) == entryName {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open entry %s: %v", entryName, err)
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				t.Fatalf("read entry %s: %v", entryName, err)
			}
			return string(data), true
		}
	}
	return "", false
}

func TestLANPackageLaunchOptions_CreateValidateAndUnpack(t *testing.T) {
	tmp := testutil.TempDir(t)
	userdata730 := filepath.Join(tmp, "src", "730", "local", "cfg")
	if err := os.MkdirAll(userdata730, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userdata730, "cs2_video.txt"), []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(tmp, "out", "with_launch_opts.zip")
	_, err := CreateLANPackage(PackageOptions{
		AccountID:             "123456789",
		Name:                  "MainAcc",
		IncludeUserdata:       true,
		UserdataDir:           filepath.Join(tmp, "src", "730"),
		LaunchOptions:         "  -freq 240\r\n+exec autoexec.cfg  ",
		LaunchOptionsCaptured: true,
		OutputPath:            zipPath,
	})
	if err != nil {
		t.Fatalf("CreateLANPackage failed: %v", err)
	}

	// Full SHA-256 validation must pass (launch_options.txt covered by metadata.Files)
	val, err := ValidatePackage(zipPath)
	if err != nil {
		t.Fatalf("ValidatePackage error: %v", err)
	}
	if !val.AllValid {
		t.Fatalf("ValidatePackage AllValid=false: %+v", val.Validation)
	}
	if !val.Metadata.LaunchOptionsCaptured {
		t.Fatalf("expected Metadata.LaunchOptionsCaptured=true")
	}
	if val.Metadata.LaunchOptions != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("Metadata.LaunchOptions = %q, want %q", val.Metadata.LaunchOptions, "-freq 240 +exec autoexec.cfg")
	}

	// Must include launch_options.txt and NEVER include localconfig.vdf
	loTxt, ok := readZipEntryString(t, zipPath, "launch_options.txt")
	if !ok {
		t.Fatalf("expected launch_options.txt inside ZIP")
	}
	if strings.TrimSpace(loTxt) != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("launch_options.txt = %q, want %q", strings.TrimSpace(loTxt), "-freq 240 +exec autoexec.cfg")
	}
	if _, hasVDF := readZipEntryString(t, zipPath, "localconfig.vdf"); hasVDF {
		t.Fatalf("ADR-0017 violation: localconfig.vdf must never be included in LAN Package")
	}

	// restore.bat must print launch_options.txt safely and never write localconfig.vdf
	bat, ok := readZipEntryString(t, zipPath, "restore.bat")
	if !ok {
		t.Fatalf("missing restore.bat")
	}
	if !strings.Contains(bat, `type "%~dp0launch_options.txt"`) {
		t.Errorf("restore.bat should safely print launch_options.txt via type command")
	}
	if strings.Contains(strings.ToLower(bat), ">localconfig.vdf") || strings.Contains(strings.ToLower(bat), "xcopy \"localconfig.vdf") {
		t.Errorf("restore.bat must never write localconfig.vdf")
	}

	// UnpackValidatedPackage must preserve LaunchOptions + LaunchOptionsCaptured in remote_info.json
	backupRepo := filepath.Join(tmp, "repo")
	res, err := UnpackValidatedPackage(zipPath, backupRepo, "本地导入")
	if err != nil {
		t.Fatalf("UnpackValidatedPackage failed: %v", err)
	}
	infoBytes, err := os.ReadFile(filepath.Join(res.DestDir, "remote_info.json"))
	if err != nil {
		t.Fatalf("read remote_info.json: %v", err)
	}
	var info RemoteInfoMetadata
	if err := json.Unmarshal(infoBytes, &info); err != nil {
		t.Fatalf("unmarshal remote_info.json: %v", err)
	}
	if !info.LaunchOptionsCaptured || info.LaunchOptions != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("remote_info.json did not preserve launch options: %+v", info)
	}
	if _, err := os.Stat(filepath.Join(res.DestDir, "launch_options.txt")); err != nil {
		t.Fatalf("expected unpacked launch_options.txt in destDir: %v", err)
	}
}

func TestLANPackageLaunchOptions_RestoreBatSafeAgainstBatchInjection(t *testing.T) {
	tmp := testutil.TempDir(t)
	userdata730 := filepath.Join(tmp, "src", "730")
	if err := os.MkdirAll(userdata730, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userdata730, "a.vcfg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Payload packed with cmd.exe metacharacters
	trickyOpts := `-novid & echo INJECTED_RUN > evil.txt | %TEMP% !PATH! ^test`
	zipPath := filepath.Join(tmp, "tricky.zip")
	if _, err := CreateLANPackage(PackageOptions{
		AccountID:             "123456",
		Name:                  "Tricky",
		IncludeUserdata:       true,
		UserdataDir:           userdata730,
		LaunchOptions:         trickyOpts,
		LaunchOptionsCaptured: true,
		OutputPath:            zipPath,
	}); err != nil {
		t.Fatal(err)
	}

	bat, ok := readZipEntryString(t, zipPath, "restore.bat")
	if !ok {
		t.Fatal("missing restore.bat")
	}
	// Raw tricky string must NEVER be interpolated directly into restore.bat
	if strings.Contains(bat, "INJECTED_RUN") || strings.Contains(bat, "evil.txt") {
		t.Fatalf("restore.bat interpolated untrusted launch options directly!")
	}

	if runtime.GOOS != "windows" {
		return
	}

	// Actually execute the launch options section of restore.bat in cmd.exe!
	loTxt, _ := readZipEntryString(t, zipPath, "launch_options.txt")
	runDir := testutil.TempDir(t)
	if err := os.WriteFile(filepath.Join(runDir, "launch_options.txt"), []byte(loTxt), 0o644); err != nil {
		t.Fatal(err)
	}
	startIdx := strings.Index(bat, "===== CS2 Launch Options")
	doneIdx := strings.Index(bat, "\r\n:DONE\r\n")
	if startIdx < 0 || doneIdx <= startIdx {
		t.Fatalf("could not find launch options section in restore.bat:\n%s", bat)
	}
	// Include the echo line preceding the header
	lineStart := strings.LastIndex(bat[:startIdx], "\n")
	section := bat[lineStart+1 : doneIdx]
	script := "@echo off\r\nchcp 65001 >nul\r\nsetlocal enabledelayedexpansion\r\n" + section
	scriptPath := filepath.Join(runDir, "test_lo.bat")
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("cmd.exe", "/c", scriptPath)
	cmd.Dir = runDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("cmd.exe failed: %v\noutput:\n%s", err, string(out))
	}
	if _, statErr := os.Stat(filepath.Join(runDir, "evil.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("batch injection occurred: evil.txt was created!")
	}
	if !strings.Contains(string(out), trickyOpts) {
		t.Fatalf("expected literal launch options printed by type, got:\n%s", string(out))
	}
}

func TestLANPackageLaunchOptions_EmptyCapturedVsLegacyAndServerStreaming(t *testing.T) {
	tmp := testutil.TempDir(t)
	userdata730 := filepath.Join(tmp, "src", "730")
	if err := os.MkdirAll(userdata730, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userdata730, "cs2_video.txt"), []byte("v"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Captured empty launch options
	emptyZip := filepath.Join(tmp, "empty_lo.zip")
	if _, err := CreateLANPackage(PackageOptions{
		AccountID:             "111",
		Name:                  "EmptyLO",
		IncludeUserdata:       true,
		UserdataDir:           userdata730,
		LaunchOptions:         "",
		LaunchOptionsCaptured: true,
		OutputPath:            emptyZip,
	}); err != nil {
		t.Fatal(err)
	}
	valEmpty, err := ValidatePackage(emptyZip)
	if err != nil || !valEmpty.AllValid {
		t.Fatalf("ValidatePackage(empty_lo) failed: %+v, err=%v", valEmpty, err)
	}
	if !valEmpty.Metadata.LaunchOptionsCaptured || valEmpty.Metadata.LaunchOptions != "" {
		t.Fatalf("expected captured empty launch options, got %+v", valEmpty.Metadata)
	}

	// 2. Legacy uncaptured package (LaunchOptionsCaptured=false)
	legacyZip := filepath.Join(tmp, "legacy_lo.zip")
	if _, err := CreateLANPackage(PackageOptions{
		AccountID:       "111",
		Name:            "LegacyLO",
		IncludeUserdata: true,
		UserdataDir:     userdata730,
		OutputPath:      legacyZip,
	}); err != nil {
		t.Fatal(err)
	}
	if _, hasTxt := readZipEntryString(t, legacyZip, "launch_options.txt"); hasTxt {
		t.Fatalf("uncaptured package must not contain launch_options.txt")
	}
	valLegacy, err := ValidatePackage(legacyZip)
	if err != nil || !valLegacy.AllValid || valLegacy.Metadata.LaunchOptionsCaptured {
		t.Fatalf("unexpected legacy validation result: %+v, err=%v", valLegacy, err)
	}

	// 3. Server on-the-fly streaming of local backup with backup_meta.json
	localBackupDir := filepath.Join(tmp, "userdata_backup", "555666")
	if err := os.MkdirAll(filepath.Join(localBackupDir, "730", "local", "cfg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localBackupDir, "730", "local", "cfg", "cs2_video.txt"), []byte("v"), 0o644); err != nil {
		t.Fatal(err)
	}
	metaJSON := `{"account_id":"555666","launch_options":"  -freq 240\r\n\t-high  ","launch_options_captured":true}`
	if err := os.WriteFile(filepath.Join(localBackupDir, "backup_meta.json"), []byte(metaJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := NewServer()
	srv.SetPort(0)
	srv.SetBindAddress("127.0.0.1")
	srv.AddLocalBackup("555666", "StreamedAcc", localBackupDir)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start LAN server: %v", err)
	}
	defer srv.Stop()

	id := makeItemID("local_555666")
	resp, err := http.Get(srv.GetStatus().URL + "/api/lan/download/" + id)
	if err != nil {
		t.Fatalf("GET streamed backup: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	streamedZip := filepath.Join(tmp, "streamed.zip")
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(streamedZip, data, 0o644); err != nil {
		t.Fatal(err)
	}
	valStream, err := ValidatePackage(streamedZip)
	if err != nil || !valStream.AllValid {
		t.Fatalf("streamed package validation failed: %+v, err=%v", valStream, err)
	}
	if !valStream.Metadata.LaunchOptionsCaptured || valStream.Metadata.LaunchOptions != "-freq 240 -high" {
		t.Fatalf("streamed metadata missing launch options: %+v", valStream.Metadata)
	}
}
