package backup

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestComputeTextDiff_Identical(t *testing.T) {
	lines := []string{"line1", "line2", "line3"}
	res := ComputeTextDiff(lines, lines)

	if res.AddCount != 0 || res.DelCount != 0 || res.ModCount != 0 {
		t.Errorf("expected 0 differences for identical files, got add=%d del=%d mod=%d",
			res.AddCount, res.DelCount, res.ModCount)
	}
	if len(res.Lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(res.Lines))
	}
	for i, l := range res.Lines {
		if l.Type != DiffSame || l.OldLineNum != i+1 || l.NewLineNum != i+1 {
			t.Errorf("line %d mismatch: %+v", i, l)
		}
	}
}

func TestComputeTextDiff_Mod(t *testing.T) {
	a := []string{`bind "e" "+use"`, `volume "0.5"`, `fps_max "300"`}
	b := []string{`bind "e" "+use"`, `volume "0.8"`, `fps_max "300"`}

	res := ComputeTextDiff(a, b)

	if res.ModCount != 1 || res.AddCount != 0 || res.DelCount != 0 {
		t.Errorf("expected 1 mod, got add=%d del=%d mod=%d", res.AddCount, res.DelCount, res.ModCount)
	}
	if len(res.Lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(res.Lines))
	}

	modLine := res.Lines[1]
	if modLine.Type != DiffMod {
		t.Errorf("expected line 2 to be mod, got %s", modLine.Type)
	}
	if modLine.Content != `volume "0.8"` || modLine.OldContent != `volume "0.5"` {
		t.Errorf("unexpected mod contents: content='%s' oldContent='%s'", modLine.Content, modLine.OldContent)
	}
	if modLine.OldLineNum != 2 || modLine.NewLineNum != 2 {
		t.Errorf("unexpected line nums: old=%d new=%d", modLine.OldLineNum, modLine.NewLineNum)
	}
}

func TestComputeTextDiff_AddAndDel(t *testing.T) {
	a := []string{"keep1", "delete_me", "keep2"}
	b := []string{"keep1", "keep2", "added_line"}

	res := ComputeTextDiff(a, b)

	if res.DelCount != 1 || res.AddCount != 1 {
		t.Errorf("expected 1 del and 1 add, got del=%d add=%d", res.DelCount, res.AddCount)
	}

	foundDel := false
	foundAdd := false
	for _, l := range res.Lines {
		if l.Type == DiffDel && l.Content == "delete_me" && l.OldLineNum == 2 {
			foundDel = true
		}
		if l.Type == DiffAdd && l.Content == "added_line" && l.NewLineNum == 3 {
			foundAdd = true
		}
	}

	if !foundDel {
		t.Errorf("expected to find delete_me deleted")
	}
	if !foundAdd {
		t.Errorf("expected to find added_line added")
	}
}

func TestGetTextDiff_CRLF_Normalization(t *testing.T) {
	crlfText := "setting1\r\nsetting2\r\nsetting3\r\n"
	lfText := "setting1\nsetting2\nsetting3\n"

	res, err := GetTextDiff(crlfText, lfText)
	if err != nil {
		t.Fatalf("GetTextDiff failed: %v", err)
	}

	if res.AddCount != 0 || res.DelCount != 0 || res.ModCount != 0 {
		t.Errorf("crlf and lf should be treated as identical content, got add=%d del=%d mod=%d",
			res.AddCount, res.DelCount, res.ModCount)
	}
}

func TestCompareConfigFiles(t *testing.T) {
	tmp := testutil.TempDir(t)
	pathA := filepath.Join(tmp, "a.cfg")
	pathB := filepath.Join(tmp, "b.cfg")

	if err := os.WriteFile(pathA, []byte("sensitivity 1.5\nzoom_sensitivity_ratio 0.8\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, []byte("sensitivity 2.0\nzoom_sensitivity_ratio 0.8\n"), 0644); err != nil {
		t.Fatal(err)
	}

	res, err := CompareConfigFiles(pathA, pathB)
	if err != nil {
		t.Fatalf("CompareConfigFiles failed: %v", err)
	}

	if res.ModCount != 1 {
		t.Errorf("expected 1 mod, got %d", res.ModCount)
	}

	// Compare with empty pathA (new file)
	resNew, err := CompareConfigFiles("", pathB)
	if err != nil {
		t.Fatalf("CompareConfigFiles with empty pathA failed: %v", err)
	}
	if resNew.AddCount != 2 {
		t.Errorf("expected 2 additions, got %d", resNew.AddCount)
	}
}

func TestCompareSnapshotWithLive(t *testing.T) {
	tmp := testutil.TempDir(t)
	steamPath := filepath.Join(tmp, "Steam")
	backupPath := filepath.Join(tmp, "Backup")
	accountID := "44444"

	setupTestSteamUserdata(t, steamPath, accountID)

	snap, err := CreateSnapshot(steamPath, backupPath, accountID, "基准对比快照")
	if err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}

	// Mutate live userdata:
	// 1. Modify cs2_video.txt
	videoFile := filepath.Join(steamPath, "userdata", accountID, "730", "local", "cfg", "cs2_video.txt")
	if err := os.WriteFile(videoFile, []byte(`"VideoConfig" { "setting.csm_quality_level" "1" }`), 0644); err != nil {
		t.Fatal(err)
	}
	// 2. Add cs2_user_convars.vcfg
	convarsFile := filepath.Join(steamPath, "userdata", accountID, "730", "local", "cfg", "cs2_user_convars.vcfg")
	if err := os.WriteFile(convarsFile, []byte(`"convars" { "volume" "0.7" }`), 0644); err != nil {
		t.Fatal(err)
	}

	diffItems, err := CompareSnapshotWithLive(steamPath, backupPath, accountID, snap.ID)
	if err != nil {
		t.Fatalf("CompareSnapshotWithLive failed: %v", err)
	}

	statusMap := make(map[string]string)
	for _, item := range diffItems {
		statusMap[item.RelPath] = item.Status
	}

	if statusMap["local/cfg/cs2_video.txt"] != "modified" {
		t.Errorf("expected video file to be modified, got %s", statusMap["local/cfg/cs2_video.txt"])
	}
	if statusMap["local/cfg/cs2_user_keys.vcfg"] != "identical" {
		t.Errorf("expected keys file to be identical, got %s", statusMap["local/cfg/cs2_user_keys.vcfg"])
	}
	if statusMap["local/cfg/cs2_user_convars.vcfg"] != "added" {
		t.Errorf("expected convars file to be added, got %s", statusMap["local/cfg/cs2_user_convars.vcfg"])
	}
}

func TestCompareConfigFiles_SkipsOversizedFile(t *testing.T) {
	tmp := testutil.TempDir(t)
	bigPath := filepath.Join(tmp, "big.cfg")
	smallPath := filepath.Join(tmp, "small.cfg")

	bigData := bytes.Repeat([]byte("a"), MaxDiffFileSize+1)
	if err := os.WriteFile(bigPath, bigData, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(smallPath, []byte("sensitivity 1.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, pair := range [][2]string{
		{bigPath, smallPath},
		{smallPath, bigPath},
		{"", bigPath},
	} {
		res, err := CompareConfigFiles(pair[0], pair[1])
		if err != nil {
			t.Fatalf("CompareConfigFiles(%q, %q) failed: %v", pair[0], pair[1], err)
		}
		if res == nil || len(res.Lines) != 1 {
			t.Fatalf("expected single notice line for oversized file, got %+v", res)
		}
		if !strings.Contains(res.Lines[0].Content, "2 MB") {
			t.Errorf("expected oversized notice mentioning 2 MB, got %q", res.Lines[0].Content)
		}
		if res.AddCount != 0 || res.DelCount != 0 || res.ModCount != 0 {
			t.Errorf("expected zero diff counts when skipped, got add=%d del=%d mod=%d", res.AddCount, res.DelCount, res.ModCount)
		}
	}
}

func TestCompareConfigFiles_SkipsBinaryFile(t *testing.T) {
	tmp := testutil.TempDir(t)
	binPath := filepath.Join(tmp, "data.bin")
	txtPath := filepath.Join(tmp, "normal.cfg")

	if err := os.WriteFile(binPath, []byte("HDR\x00binary\x01payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtPath, []byte("fps_max 300\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, pair := range [][2]string{
		{binPath, txtPath},
		{txtPath, binPath},
		{"", binPath},
	} {
		res, err := CompareConfigFiles(pair[0], pair[1])
		if err != nil {
			t.Fatalf("CompareConfigFiles(%q, %q) failed: %v", pair[0], pair[1], err)
		}
		if res == nil || len(res.Lines) != 1 {
			t.Fatalf("expected single notice line for binary file, got %+v", res)
		}
		if !strings.Contains(res.Lines[0].Content, "二进制") {
			t.Errorf("expected binary notice, got %q", res.Lines[0].Content)
		}
	}
}

func TestCompareSnapshotWithLive_BinaryAndOversizedGuardrails(t *testing.T) {
	tmp := testutil.TempDir(t)
	steamPath := filepath.Join(tmp, "Steam")
	backupPath := filepath.Join(tmp, "Backup")
	accountID := "44445"

	setupTestSteamUserdata(t, steamPath, accountID)

	snap, err := CreateSnapshot(steamPath, backupPath, accountID, "护栏基线")
	if err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}

	liveCfgDir := filepath.Join(steamPath, "userdata", accountID, "730", "local", "cfg")
	if err := os.WriteFile(filepath.Join(liveCfgDir, "cache.bin"), []byte{0x89, 0x50, 0x4E, 0x47, 0x00, 0x01}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(liveCfgDir, "huge.log"), bytes.Repeat([]byte("x"), MaxDiffFileSize+16), 0o644); err != nil {
		t.Fatal(err)
	}

	items, err := CompareSnapshotWithLive(steamPath, backupPath, accountID, snap.ID)
	if err != nil {
		t.Fatalf("CompareSnapshotWithLive failed: %v", err)
	}

	byPath := make(map[string]FileDiffItem, len(items))
	for _, it := range items {
		byPath[it.RelPath] = it
	}

	binItem, ok := byPath["local/cfg/cache.bin"]
	if !ok || binItem.Status != "added" {
		t.Fatalf("expected cache.bin added, got %+v", binItem)
	}
	if binItem.Diff == nil || len(binItem.Diff.Lines) != 1 || !strings.Contains(binItem.Diff.Lines[0].Content, "二进制") {
		t.Errorf("expected binary skip notice for cache.bin, got %+v", binItem.Diff)
	}

	hugeItem, ok := byPath["local/cfg/huge.log"]
	if !ok || hugeItem.Status != "added" {
		t.Fatalf("expected huge.log added, got %+v", hugeItem)
	}
	if hugeItem.Diff == nil || len(hugeItem.Diff.Lines) != 1 || !strings.Contains(hugeItem.Diff.Lines[0].Content, "2 MB") {
		t.Errorf("expected oversized skip notice for huge.log, got %+v", hugeItem.Diff)
	}
}

func TestCompareSnapshots(t *testing.T) {
	tmp := testutil.TempDir(t)
	steamPath := filepath.Join(tmp, "Steam")
	backupPath := filepath.Join(tmp, "Backup")
	accountID := "44446"

	setupTestSteamUserdata(t, steamPath, accountID)
	cfgDir := filepath.Join(steamPath, "userdata", accountID, "730", "local", "cfg")
	if err := os.WriteFile(filepath.Join(cfgDir, "removed.cfg"), []byte("echo old\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	snapA, err := CreateSnapshot(steamPath, backupPath, accountID, "快照 A")
	if err != nil {
		t.Fatalf("snapA failed: %v", err)
	}

	// Modify video, remove removed.cfg, add convars + binary file
	if err := os.WriteFile(filepath.Join(cfgDir, "cs2_video.txt"), []byte(`"VideoConfig" { "setting.csm_quality_level" "1" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(cfgDir, "removed.cfg")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "cs2_user_convars.vcfg"), []byte(`"convars" { "volume" "0.6" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "blob.bin"), []byte{0x00, 0x01, 0x02}, 0o644); err != nil {
		t.Fatal(err)
	}

	snapB, err := CreateSnapshot(steamPath, backupPath, accountID, "快照 B")
	if err != nil {
		t.Fatalf("snapB failed: %v", err)
	}

	items, err := CompareSnapshots(backupPath, accountID, snapA.ID, snapB.ID)
	if err != nil {
		t.Fatalf("CompareSnapshots failed: %v", err)
	}
	if items == nil {
		t.Fatal("expected non-nil slice")
	}

	byPath := make(map[string]FileDiffItem, len(items))
	for _, it := range items {
		byPath[it.RelPath] = it
	}

	if byPath["local/cfg/cs2_video.txt"].Status != "modified" {
		t.Errorf("expected cs2_video.txt modified, got %q", byPath["local/cfg/cs2_video.txt"].Status)
	}
	if byPath["local/cfg/cs2_user_keys.vcfg"].Status != "identical" {
		t.Errorf("expected cs2_user_keys.vcfg identical, got %q", byPath["local/cfg/cs2_user_keys.vcfg"].Status)
	}
	if byPath["local/cfg/removed.cfg"].Status != "deleted" {
		t.Errorf("expected removed.cfg deleted, got %q", byPath["local/cfg/removed.cfg"].Status)
	}
	if byPath["local/cfg/cs2_user_convars.vcfg"].Status != "added" {
		t.Errorf("expected cs2_user_convars.vcfg added, got %q", byPath["local/cfg/cs2_user_convars.vcfg"].Status)
	}
	blobItem := byPath["local/cfg/blob.bin"]
	if blobItem.Status != "added" || blobItem.Diff == nil || len(blobItem.Diff.Lines) != 1 || !strings.Contains(blobItem.Diff.Lines[0].Content, "二进制") {
		t.Errorf("expected binary guardrail for blob.bin, got %+v", blobItem)
	}

	if _, err := CompareSnapshots(backupPath, accountID, snapA.ID, "nonexistent"); err == nil {
		t.Error("expected error when target snapshot does not exist")
	}
}
