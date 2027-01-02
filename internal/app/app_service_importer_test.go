package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/cfgimport"
	"cs2backup/internal/testutil"
)

func setupIsolatedImporterAppService(t *testing.T) (*AppService, string, string) {
	t.Helper()
	tmp := testutil.TempDir(t)

	steamDir := filepath.Join(tmp, "Steam")
	userdataCfgDir := filepath.Join(steamDir, "userdata", "123456", "730", "local", "cfg")
	if err := os.MkdirAll(userdataCfgDir, 0755); err != nil {
		t.Fatalf("mkdir userdata cfg dir: %v", err)
	}

	cfgDir := filepath.Join(tmp, "cs2", "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatalf("mkdir cs2 cfg dir: %v", err)
	}

	svc := NewAppServiceWithConfigDir(filepath.Join(tmp, "appconfig"))
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath: %v", err)
	}
	if err := svc.SetCS2Path(cfgDir); err != nil {
		t.Fatalf("SetCS2Path: %v", err)
	}
	return svc, cfgDir, userdataCfgDir
}

func TestAppServicePickExternalCFGFile(t *testing.T) {
	svc, _, _ := setupIsolatedImporterAppService(t)
	tmp := testutil.TempDir(t)

	// 1. Without picker configured, returns clear error
	if _, err := svc.PickExternalCFGFile(); err == nil {
		t.Fatalf("expected error when singlePicker is not configured")
	}

	// 2. Cancelled dialog returns Cancelled=true with nil error
	svc.SetSingleFilePicker(func(title, filterDisplay, filterPattern string) (string, error) {
		return "", nil
	})
	cancelled, err := svc.PickExternalCFGFile()
	if err != nil {
		t.Fatalf("cancelled pick returned error: %v", err)
	}
	if !cancelled.Cancelled || cancelled.Content != "" {
		t.Fatalf("expected cancelled result, got %+v", cancelled)
	}

	// 3. Valid BOM-prefixed .cfg returns stripped content and filename
	cfgFile := filepath.Join(tmp, "s1mple.cfg")
	bomPayload := append([]byte{0xEF, 0xBB, 0xBF}, []byte("sensitivity 3.09\ncl_radar_scale 0.4\n")...)
	if err := os.WriteFile(cfgFile, bomPayload, 0644); err != nil {
		t.Fatalf("write sample cfg: %v", err)
	}
	svc.SetSingleFilePicker(func(title, filterDisplay, filterPattern string) (string, error) {
		return cfgFile, nil
	})
	loaded, err := svc.PickExternalCFGFile()
	if err != nil {
		t.Fatalf("PickExternalCFGFile: %v", err)
	}
	if loaded.Cancelled || !loaded.HasBOM || loaded.FileName != "s1mple.cfg" || !strings.HasPrefix(loaded.Content, "sensitivity 3.09") {
		t.Fatalf("unexpected loaded result: %+v", loaded)
	}

	// 4. Oversized file (> 1 MB) rejected
	hugeFile := filepath.Join(tmp, "huge.cfg")
	if err := os.WriteFile(hugeFile, make([]byte, cfgimport.MaxExternalCFGBytes+100), 0644); err != nil {
		t.Fatalf("write huge cfg: %v", err)
	}
	svc.SetSingleFilePicker(func(title, filterDisplay, filterPattern string) (string, error) {
		return hugeFile, nil
	})
	if _, err := svc.PickExternalCFGFile(); err == nil {
		t.Fatalf("expected error for oversized external CFG file")
	}
}

func TestAppServicePreviewAndApplyExternalCFGImport_AtomicBackupAndIsolation(t *testing.T) {
	svc, cfgDir, userdataCfgDir := setupIsolatedImporterAppService(t)

	// Seed existing autoexec.cfg with user custom content
	autoexecPath := filepath.Join(cfgDir, "autoexec.cfg")
	initialAutoexec := "// Keep my custom header\necho \"custom_ok\"\ncrosshair 1\n"
	if err := os.WriteFile(autoexecPath, []byte(initialAutoexec), 0644); err != nil {
		t.Fatalf("write initial autoexec: %v", err)
	}

	// Seed userdata .vcfg and cs2_video.txt sentinel files — importer MUST NEVER modify them!
	vcfgPath := filepath.Join(userdataCfgDir, "cs2_user_convars_0_slot0.vcfg")
	videoPath := filepath.Join(userdataCfgDir, "cs2_video.txt")
	vcfgBytes := []byte(`"config" { "convars" { "sensitivity" "2.0" } }`)
	videoBytes := []byte(`"video.cfg" { "setting.defaultres" "1920" }`)
	if err := os.WriteFile(vcfgPath, vcfgBytes, 0644); err != nil {
		t.Fatalf("write vcfg sentinel: %v", err)
	}
	if err := os.WriteFile(videoPath, videoBytes, 0644); err != nil {
		t.Fatalf("write video sentinel: %v", err)
	}

	snippet := `
unbindall
sv_cheats 1
sound_device_override "{GUID}"
bind a "+left; -right"
cl_righthand 0
cl_crosshairstyle 4
cl_crosshair_length 8
cl_crosshair_gap -1
viewmodel_fov 65
viewmodel_offset_x 2
sensitivity 1.5
cl_radar_scale 0.5
volume 0.45
alias "+radarzoom" "cl_radar_scale 0.9"
alias "-radarzoom" "cl_radar_scale 0.5"
bind "capslock" "+radarzoom"
bind "mwheeldown" "+jump"
`

	// 1. Preview with initial default (useSelection=false) is read-only and computes diff
	preview, err := svc.PreviewExternalCFGImport(snippet, nil, false)
	if err != nil {
		t.Fatalf("PreviewExternalCFGImport: %v", err)
	}
	if !preview.AutoexecExists || preview.AutoexecPath != autoexecPath {
		t.Fatalf("unexpected preview target: exists=%v path=%q", preview.AutoexecExists, preview.AutoexecPath)
	}
	if preview.StrippedCount != 5 {
		t.Fatalf("expected 5 stripped items, got %d: %+v", preview.StrippedCount, preview.StrippedItems)
	}
	if !preview.HasChanges || preview.Diff == nil || preview.Diff.AddCount == 0 {
		t.Fatalf("expected preview diff additions, got %+v", preview.Diff)
	}

	// Verify preview did NOT write to disk
	diskAfterPreview, _ := os.ReadFile(autoexecPath)
	if string(diskAfterPreview) != initialAutoexec {
		t.Fatalf("PreviewExternalCFGImport modified autoexec.cfg on disk")
	}

	// 2. Preview with empty selection (useSelection=true, selectedIDs=[]) yields HasChanges=false
	emptyPrev, err := svc.PreviewExternalCFGImport(snippet, []string{}, true)
	if err != nil {
		t.Fatalf("PreviewExternalCFGImport empty selection: %v", err)
	}
	if emptyPrev.SelectedCount != 0 || emptyPrev.HasChanges {
		t.Fatalf("expected 0 selected and no changes, got selected=%d hasChanges=%v", emptyPrev.SelectedCount, emptyPrev.HasChanges)
	}

	// 3. Apply with empty selection fails cleanly without writing disk
	if _, err := svc.ApplyExternalCFGImport(cfgimport.ApplyRequest{
		RawText:      snippet,
		SelectedIDs:  []string{},
		UseSelection: true,
	}); err == nil {
		t.Fatalf("expected error applying empty selection")
	}

	// 4. Apply all safe items atomically with backup
	res, err := svc.ApplyExternalCFGImport(cfgimport.ApplyRequest{
		RawText:    snippet,
		SourceName: "pro_test.cfg",
	})
	if err != nil {
		t.Fatalf("ApplyExternalCFGImport: %v", err)
	}
	if res.Created || res.BackupPath == "" {
		t.Fatalf("expected existing autoexec update with .bak path, got created=%v backup=%q", res.Created, res.BackupPath)
	}
	if _, statErr := os.Stat(res.BackupPath); statErr != nil {
		t.Fatalf("expected backup file at %q: %v", res.BackupPath, statErr)
	}
	bakData, _ := os.ReadFile(res.BackupPath)
	if string(bakData) != initialAutoexec {
		t.Fatalf("backup content mismatch: got %q, want %q", string(bakData), initialAutoexec)
	}

	// Verify user custom lines preserved and dangerous commands absent
	finalBytes, err := os.ReadFile(autoexecPath)
	if err != nil {
		t.Fatalf("read final autoexec: %v", err)
	}
	finalText := string(finalBytes)
	if !strings.Contains(finalText, "// Keep my custom header") ||
		!strings.Contains(finalText, `echo "custom_ok"`) ||
		!strings.Contains(finalText, "crosshair 1") {
		t.Fatalf("custom user lines lost in autoexec.cfg:\n%s", finalText)
	}
	for _, bad := range []string{"unbindall", "sv_cheats", "sound_device_override", "+left; -right", "cl_righthand"} {
		if strings.Contains(finalText, bad) {
			t.Fatalf("forbidden command %q written to autoexec.cfg:\n%s", bad, finalText)
		}
	}

	// Verify existing managed modals/services immediately read back all 5 blocks!
	chState, err := svc.GetCrosshairState("")
	if err != nil || chState.Parsed.Crosshair.Length != 8 || chState.Parsed.Crosshair.Gap != -1 {
		t.Fatalf("GetCrosshairState after import failed: err=%v ch=%+v", err, chState)
	}
	vmState, err := svc.LoadViewmodel("")
	if err != nil || vmState.Viewmodel.FOV != 65 || vmState.Viewmodel.OffsetX != 2 {
		t.Fatalf("LoadViewmodel after import failed: err=%v vm=%+v", err, vmState)
	}
	cvState, err := svc.GetManagedConvars("")
	if err != nil || len(cvState.Entries) != 3 {
		t.Fatalf("GetManagedConvars after import failed: err=%v entries=%+v", err, cvState)
	}
	scState, err := svc.GetManagedScripts("")
	if err != nil || len(scState.Scripts) != 1 || scState.Scripts[0].ID != "radarzoom" {
		t.Fatalf("GetManagedScripts after import failed: err=%v scripts=%+v", err, scState)
	}
	kbState, err := svc.GetManagedKeybinds("")
	if err != nil || len(kbState.Entries) != 2 {
		t.Fatalf("GetManagedKeybinds after import failed: err=%v entries=%+v", err, kbState)
	}

	// Verify .vcfg and cs2_video.txt were NEVER modified
	vcfgAfter, _ := os.ReadFile(vcfgPath)
	videoAfter, _ := os.ReadFile(videoPath)
	if !bytes.Equal(vcfgBytes, vcfgAfter) {
		t.Fatalf("cs2_user_convars_0_slot0.vcfg was modified!")
	}
	if !bytes.Equal(videoBytes, videoAfter) {
		t.Fatalf("cs2_video.txt was modified!")
	}

	// Verify structured log entry recorded under category "cfg_import"
	foundLog := false
	for _, entry := range svc.GetLogs() {
		if entry.Category == "cfg_import" && strings.Contains(entry.Message, "pro_test.cfg") {
			foundLog = true
			break
		}
	}
	if !foundLog {
		t.Fatalf("expected structured log entry with category 'cfg_import'")
	}
}

func TestAppServiceApplyExternalCFGImport_CreatesNewAutoexecFromScratch(t *testing.T) {
	svc, cfgDir, _ := setupIsolatedImporterAppService(t)
	autoexecPath := filepath.Join(cfgDir, "autoexec.cfg")

	// Preview on missing autoexec.cfg reports AutoexecExists=false
	prev, err := svc.PreviewExternalCFGImport("sensitivity 1.2; cl_radar_scale 0.4", nil, false)
	if err != nil {
		t.Fatalf("PreviewExternalCFGImport on missing file: %v", err)
	}
	if prev.AutoexecExists || !prev.HasChanges || prev.SelectedCount != 2 {
		t.Fatalf("unexpected missing-file preview: exists=%v hasChanges=%v sel=%d", prev.AutoexecExists, prev.HasChanges, prev.SelectedCount)
	}

	// Apply creates autoexec.cfg cleanly (Created=true, BackupPath="")
	res, err := svc.ApplyExternalCFGImport(cfgimport.ApplyRequest{
		RawText: "sensitivity 1.2; cl_radar_scale 0.4",
	})
	if err != nil {
		t.Fatalf("ApplyExternalCFGImport create: %v", err)
	}
	if !res.Created || res.BackupPath != "" || res.AppliedCount != 2 {
		t.Fatalf("unexpected create apply result: %+v", res)
	}
	data, err := os.ReadFile(autoexecPath)
	if err != nil {
		t.Fatalf("read created autoexec: %v", err)
	}
	if !strings.Contains(string(data), "sensitivity 1.2") || !strings.Contains(string(data), "cl_radar_scale 0.4") {
		t.Fatalf("created autoexec missing imported values:\n%s", string(data))
	}
}
