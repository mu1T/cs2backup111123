package lan

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestCreateAndValidateLANPackage(t *testing.T) {
	tempDir := testutil.TempDir(t)

	// Setup fake userdata (730)
	userdataDir := filepath.Join(tempDir, "userdata_source", "730", "local", "cfg")
	if err := os.MkdirAll(userdataDir, 0755); err != nil {
		t.Fatalf("failed to create userdataDir: %v", err)
	}
	videoFile := filepath.Join(userdataDir, "cs2_video.txt")
	if err := os.WriteFile(videoFile, []byte(`"VideoConfig" { "setting.csm" "3" }`), 0644); err != nil {
		t.Fatalf("failed to write videoFile: %v", err)
	}

	// Setup fake game cfg
	cfgDir := filepath.Join(tempDir, "game_cfg")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatalf("failed to create cfgDir: %v", err)
	}
	autoexecFile := filepath.Join(cfgDir, "autoexec.cfg")
	if err := os.WriteFile(autoexecFile, []byte(`echo "CS2 Pro Config Loaded"`), 0644); err != nil {
		t.Fatalf("failed to write autoexec: %v", err)
	}

	outZipPath := filepath.Join(tempDir, "output", "test_package.zip")

	opts := PackageOptions{
		AccountID:       "123456789",
		Name:            "ZywOo_Test",
		IncludeUserdata: true,
		UserdataDir:     filepath.Join(tempDir, "userdata_source", "730"),
		IncludeCfg:      true,
		CfgDir:          cfgDir,
		OutputPath:      outZipPath,
	}

	resultZip, err := CreateLANPackage(opts)
	if err != nil {
		t.Fatalf("CreateLANPackage failed: %v", err)
	}
	if resultZip != outZipPath {
		t.Errorf("resultZip = %s; want %s", resultZip, outZipPath)
	}

	// Validate the created package
	valResult, err := ValidatePackage(outZipPath)
	if err != nil {
		t.Fatalf("ValidatePackage failed: %v", err)
	}
	if !valResult.AllValid {
		t.Errorf("ValidatePackage returned AllValid=false, details: %+v", valResult)
	}
	if valResult.Metadata.Name != "ZywOo_Test" {
		t.Errorf("Metadata.Name = %s; want ZywOo_Test", valResult.Metadata.Name)
	}
	if !valResult.Metadata.ContainsCfg || !valResult.Metadata.ContainsUserdata {
		t.Errorf("Metadata flags invalid: cfg=%v, userdata=%v", valResult.Metadata.ContainsCfg, valResult.Metadata.ContainsUserdata)
	}
	if !valResult.HasRestoreBat {
		t.Errorf("Package should contain restore.bat")
	}

	// Verify restore.bat content
	r, err := zip.OpenReader(outZipPath)
	if err != nil {
		t.Fatalf("open zip failed: %v", err)
	}
	defer r.Close()

	foundBat := false
	found730 := false
	foundCfg := false
	for _, f := range r.File {
		if strings.HasSuffix(f.Name, "restore.bat") {
			foundBat = true
		}
		if strings.HasPrefix(f.Name, "730/") {
			found730 = true
		}
		if strings.HasPrefix(f.Name, "cfg/") {
			foundCfg = true
		}
	}
	if !foundBat || !found730 || !foundCfg {
		t.Errorf("zip contents missing components: bat=%v, 730=%v, cfg=%v", foundBat, found730, foundCfg)
	}
}

func TestValidatePackageZipSlip(t *testing.T) {
	tempDir := testutil.TempDir(t)
	maliciousZipPath := filepath.Join(tempDir, "evil.zip")

	// Create a zip with path traversal attempt
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)

	// Safe files
	w, _ := zw.Create("metadata.json")
	w.Write([]byte(`{"name":"Evil","files":[]}`))
	w, _ = zw.Create("restore.bat")
	w.Write([]byte(`@echo off`))

	// Malicious file
	w, _ = zw.Create("../../../windows/system32/cmd.exe")
	w.Write([]byte("malicious"))

	zw.Close()

	if err := os.WriteFile(maliciousZipPath, buf.Bytes(), 0644); err != nil {
		t.Fatalf("failed to write evil zip: %v", err)
	}

	_, err := ValidatePackage(maliciousZipPath)
	if err == nil {
		t.Fatalf("expected Zip-Slip error, got nil")
	}
	if !strings.Contains(err.Error(), "traversal") && !strings.Contains(err.Error(), "zip-slip") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidatePackageTampered(t *testing.T) {
	tempDir := testutil.TempDir(t)

	userdataDir := filepath.Join(tempDir, "730", "local", "cfg")
	os.MkdirAll(userdataDir, 0755)
	os.WriteFile(filepath.Join(userdataDir, "cs2_video.txt"), []byte("original"), 0644)

	zipPath := filepath.Join(tempDir, "tamper.zip")
	_, err := CreateLANPackage(PackageOptions{
		AccountID:       "123",
		Name:            "TamperTest",
		IncludeUserdata: true,
		UserdataDir:     filepath.Join(tempDir, "730"),
		OutputPath:      zipPath,
	})
	if err != nil {
		t.Fatalf("CreateLANPackage failed: %v", err)
	}

	// Create tampered zip by rewriting cs2_video.txt with different content
	tamperedZipPath := filepath.Join(tempDir, "tampered_result.zip")
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open original zip failed: %v", err)
	}
	defer r.Close()

	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	for _, f := range r.File {
		w, _ := zw.Create(f.Name)
		if strings.HasSuffix(f.Name, "cs2_video.txt") {
			w.Write([]byte("TAMPERED_CONTENT_DIFF"))
		} else {
			rc, _ := f.Open()
			bufData := make([]byte, f.UncompressedSize64)
			rc.Read(bufData)
			rc.Close()
			w.Write(bufData)
		}
	}
	zw.Close()
	os.WriteFile(tamperedZipPath, buf.Bytes(), 0644)

	valResult, err := ValidatePackage(tamperedZipPath)
	if err != nil {
		t.Fatalf("ValidatePackage returned unexpected error: %v", err)
	}
	if valResult.AllValid {
		t.Errorf("expected AllValid to be false for tampered zip")
	}
}

func TestReadPackageMetadata_LightweightWithoutHashingPayload(t *testing.T) {
	tempDir := testutil.TempDir(t)

	userdataDir := filepath.Join(tempDir, "730", "local", "cfg")
	if err := os.MkdirAll(userdataDir, 0755); err != nil {
		t.Fatalf("mkdir userdataDir failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userdataDir, "cs2_video.txt"), []byte("original"), 0644); err != nil {
		t.Fatalf("write cs2_video.txt failed: %v", err)
	}

	zipPath := filepath.Join(tempDir, "orig.zip")
	_, err := CreateLANPackage(PackageOptions{
		AccountID:       "987654321",
		Name:            "LightweightMetaTest",
		IncludeUserdata: true,
		UserdataDir:     filepath.Join(tempDir, "730"),
		OutputPath:      zipPath,
	})
	if err != nil {
		t.Fatalf("CreateLANPackage failed: %v", err)
	}

	// Build a tampered zip where cs2_video.txt content no longer matches metadata.json SHA-256.
	tamperedZipPath := filepath.Join(tempDir, "tampered_meta.zip")
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open orig zip failed: %v", err)
	}
	defer r.Close()

	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	for _, f := range r.File {
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatalf("create zip entry %s failed: %v", f.Name, err)
		}
		if strings.HasSuffix(f.Name, "cs2_video.txt") {
			_, _ = w.Write([]byte("TAMPERED_PAYLOAD_CONTENT"))
		} else {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open entry %s failed: %v", f.Name, err)
			}
			data := make([]byte, f.UncompressedSize64)
			_, _ = rc.Read(data)
			rc.Close()
			_, _ = w.Write(data)
		}
	}
	zw.Close()
	if err := os.WriteFile(tamperedZipPath, buf.Bytes(), 0644); err != nil {
		t.Fatalf("write tampered zip failed: %v", err)
	}

	// ReadPackageMetadata should succeed by reading only metadata.json.
	meta, err := ReadPackageMetadata(tamperedZipPath)
	if err != nil {
		t.Fatalf("ReadPackageMetadata failed: %v", err)
	}
	if meta.Name != "LightweightMetaTest" {
		t.Errorf("meta.Name = %q; want LightweightMetaTest", meta.Name)
	}
	if meta.AccountID != "987654321" {
		t.Errorf("meta.AccountID = %q; want 987654321", meta.AccountID)
	}
	if !meta.ContainsUserdata || meta.ContainsCfg {
		t.Errorf("meta flags = (userdata:%v, cfg:%v); want (true, false)", meta.ContainsUserdata, meta.ContainsCfg)
	}

	// ValidatePackage must still perform full SHA-256 verification and detect tampering.
	valResult, err := ValidatePackage(tamperedZipPath)
	if err != nil {
		t.Fatalf("ValidatePackage returned unexpected error: %v", err)
	}
	if valResult.AllValid {
		t.Errorf("ValidatePackage should still detect tampered payload (AllValid=false)")
	}
}

func TestGenerateRestoreBat_ActiveCopy(t *testing.T) {
	bat := GenerateRestoreBat(true, true, "123456789")
	if !strings.Contains(bat, "xcopy") {
		t.Errorf("restore.bat should use xcopy for active file copying")
	}
	if !strings.Contains(bat, "robocopy") {
		t.Errorf("restore.bat should have robocopy fallback")
	}
	if !strings.Contains(bat, "ACCOUNT_ID=123456789") {
		t.Errorf("restore.bat should set ACCOUNT_ID when provided")
	}
	if !strings.Contains(bat, "DEST_730") {
		t.Errorf("restore.bat should define DEST_730 destination")
	}
}

func TestGenerateRestoreBat_EmptyTargetAccountSelection(t *testing.T) {
	bat := GenerateRestoreBat(false, true)

	// Must count valid userdata directories into ACC_1..ACC_N (excluding 0 and anonymous)
	if !strings.Contains(bat, `set "ACC_COUNT=0"`) {
		t.Errorf("restore.bat should initialize ACC_COUNT=0")
	}
	if !strings.Contains(bat, `set /a ACC_COUNT+=1`) {
		t.Errorf("restore.bat should increment ACC_COUNT for each valid account directory")
	}
	if !strings.Contains(bat, `set "ACC_!ACC_COUNT!=%%~nxU"`) {
		t.Errorf("restore.bat should record account directories into ACC_1..ACC_N")
	}

	// Must auto-select ONLY when ACC_COUNT == 1
	if !strings.Contains(bat, `if !ACC_COUNT! equ 1`) || !strings.Contains(bat, `set "ACCOUNT_ID=!ACC_1!"`) {
		t.Errorf("restore.bat should auto-select ACCOUNT_ID only when ACC_COUNT == 1")
	}
	// Must NOT blindly overwrite ACCOUNT_ID inside the for /d scan loop
	if strings.Contains(bat, `set "ACCOUNT_ID=%%~nxU"`) {
		t.Errorf("restore.bat must not blindly overwrite ACCOUNT_ID inside for /d loop")
	}

	// Must list numbered accounts and prompt via set /p when ACC_COUNT > 1
	if !strings.Contains(bat, `if !ACC_COUNT! gtr 1`) {
		t.Errorf("restore.bat should handle ACC_COUNT > 1 branch")
	}
	if !strings.Contains(bat, `set /p `) {
		t.Errorf("restore.bat should prompt user with set /p when multiple accounts exist")
	}

	// Must keep warn + open fallback when ACCOUNT_ID remains empty (0 accounts or blank choice)
	if !strings.Contains(bat, `Opening folders for manual copy`) {
		t.Errorf("restore.bat should retain manual-copy fallback when no Account ID is selected")
	}

	// On Windows, execute the extracted account-selection block under real cmd.exe
	// to prove batch syntax, delayed expansion, and set /p handling end-to-end.
	if runtime.GOOS != "windows" {
		return
	}
	startMarker := `set "ACCOUNT_ID="`
	endMarker := `if not "!ACCOUNT_ID!"=="" (`
	startIdx := strings.Index(bat, startMarker)
	endIdx := strings.Index(bat, endMarker)
	if startIdx < 0 || endIdx <= startIdx {
		t.Fatalf("could not locate account selection block in restore.bat")
	}
	block := bat[startIdx:endIdx]

	runBlock := func(t *testing.T, udDir, stdin string) string {
		t.Helper()
		script := "@echo off\r\nsetlocal enabledelayedexpansion\r\n" +
			"set \"UD_DIR=" + udDir + "\"\r\n" +
			block +
			"echo RESULT=[!ACCOUNT_ID!]\r\n"
		scriptPath := filepath.Join(testutil.TempDir(t), "test_select.bat")
		if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("cmd.exe", "/c", scriptPath)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("cmd.exe failed: %v\noutput:\n%s", err, string(out))
		}
		return string(out)
	}

	// Case 1: 0 valid accounts (only 0 and anonymous) -> empty ACCOUNT_ID
	udZero := filepath.Join(testutil.TempDir(t), "userdata")
	_ = os.MkdirAll(filepath.Join(udZero, "0"), 0o755)
	_ = os.MkdirAll(filepath.Join(udZero, "anonymous"), 0o755)
	if out := runBlock(t, udZero, ""); !strings.Contains(out, "RESULT=[]") {
		t.Errorf("0 valid accounts: want RESULT=[], got:\n%s", out)
	}

	// Case 2: 1 valid account -> auto-selects it
	udOne := filepath.Join(testutil.TempDir(t), "userdata")
	_ = os.MkdirAll(filepath.Join(udOne, "0"), 0o755)
	_ = os.MkdirAll(filepath.Join(udOne, "anonymous"), 0o755)
	_ = os.MkdirAll(filepath.Join(udOne, "111111"), 0o755)
	if out := runBlock(t, udOne, ""); !strings.Contains(out, "RESULT=[111111]") {
		t.Errorf("1 valid account: want RESULT=[111111], got:\n%s", out)
	}

	// Case 3: 2 valid accounts -> index selection, direct AccountID, and blank skip
	udTwo := filepath.Join(testutil.TempDir(t), "userdata")
	_ = os.MkdirAll(filepath.Join(udTwo, "111111"), 0o755)
	_ = os.MkdirAll(filepath.Join(udTwo, "222222"), 0o755)
	if out := runBlock(t, udTwo, "2\r\n"); !strings.Contains(out, "RESULT=[222222]") {
		t.Errorf("2 accounts choose index 2: want RESULT=[222222], got:\n%s", out)
	}
	if out := runBlock(t, udTwo, "999999\r\n"); !strings.Contains(out, "RESULT=[999999]") {
		t.Errorf("2 accounts enter custom AccountID: want RESULT=[999999], got:\n%s", out)
	}
	if out := runBlock(t, udTwo, "\r\n"); !strings.Contains(out, "RESULT=[]") {
		t.Errorf("2 accounts blank input: want RESULT=[] (skip to manual copy), got:\n%s", out)
	}
}

func TestUnpackValidatedPackage_ValidAndCollisionSafe(t *testing.T) {
	tempDir := testutil.TempDir(t)

	userdataDir := filepath.Join(tempDir, "src", "730", "local", "cfg")
	cfgDir := filepath.Join(tempDir, "src", "cfg")
	if err := os.MkdirAll(userdataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userdataDir, "cs2_video.txt"), []byte("video-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte("echo hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(tempDir, "valid.zip")
	if _, err := CreateLANPackage(PackageOptions{
		AccountID:       "123456",
		Name:            "ProConfig",
		IncludeUserdata: true,
		UserdataDir:     filepath.Join(tempDir, "src", "730"),
		IncludeCfg:      true,
		CfgDir:          cfgDir,
		OutputPath:      zipPath,
	}); err != nil {
		t.Fatalf("CreateLANPackage failed: %v", err)
	}

	backupDir := filepath.Join(tempDir, "backup_repo")
	res1, err := UnpackValidatedPackage(zipPath, backupDir, "fallback-label")
	if err != nil {
		t.Fatalf("first UnpackValidatedPackage failed: %v", err)
	}
	res2, err := UnpackValidatedPackage(zipPath, backupDir, "fallback-label")
	if err != nil {
		t.Fatalf("second UnpackValidatedPackage failed: %v", err)
	}

	if res1.AccountID == res2.AccountID || res1.DestDir == res2.DestDir {
		t.Fatalf("expected collision-safe distinct dirs, got %q and %q", res1.DestDir, res2.DestDir)
	}
	if !strings.HasPrefix(res1.AccountID, "remote_") || !strings.HasPrefix(res2.AccountID, "remote_") {
		t.Errorf("expected remote_ prefix, got %q and %q", res1.AccountID, res2.AccountID)
	}
	if res1.SourceName != "ProConfig" {
		t.Errorf("SourceName = %q; want ProConfig", res1.SourceName)
	}
	if _, err := os.Stat(filepath.Join(res1.DestDir, "730", "local", "cfg", "cs2_video.txt")); err != nil {
		t.Errorf("missing unpacked userdata file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(res1.DestDir, "cfg", "autoexec.cfg")); err != nil {
		t.Errorf("missing unpacked cfg file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(res1.DestDir, "remote_info.json")); err != nil {
		t.Errorf("missing remote_info.json: %v", err)
	}

	// Verify sourceLabel fallback when metadata.Name is empty
	unnamedZip := filepath.Join(tempDir, "unnamed.zip")
	if _, err := CreateLANPackage(PackageOptions{
		AccountID:       "123456",
		Name:            "",
		IncludeUserdata: true,
		UserdataDir:     filepath.Join(tempDir, "src", "730"),
		OutputPath:      unnamedZip,
	}); err != nil {
		t.Fatalf("CreateLANPackage(unnamed) failed: %v", err)
	}
	res3, err := UnpackValidatedPackage(unnamedZip, backupDir, "192.168.1.9:8765")
	if err != nil {
		t.Fatalf("UnpackValidatedPackage(unnamed) failed: %v", err)
	}
	if res3.SourceName != "192.168.1.9:8765" {
		t.Errorf("SourceName = %q; want fallback sourceLabel 192.168.1.9:8765", res3.SourceName)
	}
}

func TestUnpackValidatedPackage_RejectsInvalidWithoutCreatingDestDir(t *testing.T) {
	tempDir := testutil.TempDir(t)

	// 1. Tampered SHA-256 ZIP
	userdataDir := filepath.Join(tempDir, "src", "730")
	if err := os.MkdirAll(userdataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userdataDir, "cs2_video.txt"), []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	origZip := filepath.Join(tempDir, "orig.zip")
	if _, err := CreateLANPackage(PackageOptions{
		AccountID:       "123",
		Name:            "ValidPkg",
		IncludeUserdata: true,
		UserdataDir:     userdataDir,
		OutputPath:      origZip,
	}); err != nil {
		t.Fatal(err)
	}

	tamperedZip := filepath.Join(tempDir, "tampered.zip")
	zr, err := zip.OpenReader(origZip)
	if err != nil {
		t.Fatal(err)
	}
	var tamperedBuf bytes.Buffer
	zw := zip.NewWriter(&tamperedBuf)
	for _, f := range zr.File {
		w, _ := zw.Create(f.Name)
		if strings.HasSuffix(f.Name, "cs2_video.txt") {
			_, _ = w.Write([]byte("TAMPERED"))
		} else {
			rc, _ := f.Open()
			data := make([]byte, f.UncompressedSize64)
			_, _ = rc.Read(data)
			rc.Close()
			_, _ = w.Write(data)
		}
	}
	zw.Close()
	zr.Close()
	if err := os.WriteFile(tamperedZip, tamperedBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	backupDir1 := filepath.Join(tempDir, "backup_tampered")
	if _, err := UnpackValidatedPackage(tamperedZip, backupDir1, "tampered"); err == nil {
		t.Fatalf("expected error for tampered SHA-256 package, got nil")
	}
	matches, _ := filepath.Glob(filepath.Join(backupDir1, "userdata_backup", "remote_*"))
	if len(matches) != 0 {
		t.Fatalf("expected no destDir created for tampered package, found: %v", matches)
	}

	// 2. ZIP missing metadata.json
	noMetaZip := filepath.Join(tempDir, "nometa.zip")
	var noMetaBuf bytes.Buffer
	zw2 := zip.NewWriter(&noMetaBuf)
	w2, _ := zw2.Create("730/local/cfg/cs2_video.txt")
	_, _ = w2.Write([]byte("hello"))
	zw2.Close()
	if err := os.WriteFile(noMetaZip, noMetaBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	backupDir2 := filepath.Join(tempDir, "backup_nometa")
	if _, err := UnpackValidatedPackage(noMetaZip, backupDir2, "nometa"); err == nil {
		t.Fatalf("expected error for ZIP missing metadata.json, got nil")
	}
	matches2, _ := filepath.Glob(filepath.Join(backupDir2, "userdata_backup", "remote_*"))
	if len(matches2) != 0 {
		t.Fatalf("expected no destDir created for missing metadata.json, found: %v", matches2)
	}

	// 3. ZIP with empty "files": [] manifest
	emptyManifestZip := filepath.Join(tempDir, "empty_manifest.zip")
	var emptyBuf bytes.Buffer
	zw3 := zip.NewWriter(&emptyBuf)
	w3, _ := zw3.Create("metadata.json")
	_, _ = w3.Write([]byte(`{"name":"EmptyManifest","files":[]}`))
	zw3.Close()
	if err := os.WriteFile(emptyManifestZip, emptyBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	valEmpty, err := ValidatePackage(emptyManifestZip)
	if err != nil {
		t.Fatalf("ValidatePackage(empty manifest) returned unexpected error: %v", err)
	}
	if valEmpty.AllValid {
		t.Fatalf("expected ValidatePackage to mark empty metadata.files as AllValid=false")
	}
	backupDir3 := filepath.Join(tempDir, "backup_empty_manifest")
	if _, err := UnpackValidatedPackage(emptyManifestZip, backupDir3, "empty"); err == nil {
		t.Fatalf("expected UnpackValidatedPackage to reject empty metadata.files")
	}
	matches3, _ := filepath.Glob(filepath.Join(backupDir3, "userdata_backup", "remote_*"))
	if len(matches3) != 0 {
		t.Fatalf("expected no destDir created for empty metadata.files, found: %v", matches3)
	}

	// 4. ZIP with unlisted extra payload file (valid metadata.Files + unhashed cfg/evil.cfg)
	unlistedZip := filepath.Join(tempDir, "unlisted.zip")
	zrOrig, err := zip.OpenReader(origZip)
	if err != nil {
		t.Fatal(err)
	}
	var unlistedBuf bytes.Buffer
	zw4 := zip.NewWriter(&unlistedBuf)
	for _, f := range zrOrig.File {
		w, _ := zw4.Create(f.Name)
		rc, _ := f.Open()
		data := make([]byte, f.UncompressedSize64)
		_, _ = rc.Read(data)
		rc.Close()
		_, _ = w.Write(data)
	}
	extraW, _ := zw4.Create("cfg/evil.cfg")
	_, _ = extraW.Write([]byte("echo injected"))
	zw4.Close()
	zrOrig.Close()
	if err := os.WriteFile(unlistedZip, unlistedBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	valUnlisted, err := ValidatePackage(unlistedZip)
	if err != nil {
		t.Fatalf("ValidatePackage(unlisted) returned unexpected error: %v", err)
	}
	if valUnlisted.AllValid {
		t.Fatalf("expected ValidatePackage to reject unlisted extra payload file (AllValid=false)")
	}
	backupDir4 := filepath.Join(tempDir, "backup_unlisted")
	if _, err := UnpackValidatedPackage(unlistedZip, backupDir4, "unlisted"); err == nil {
		t.Fatalf("expected UnpackValidatedPackage to reject unlisted extra payload file")
	}
	matches4, _ := filepath.Glob(filepath.Join(backupDir4, "userdata_backup", "remote_*"))
	if len(matches4) != 0 {
		t.Fatalf("expected no destDir created for unlisted extra payload file, found: %v", matches4)
	}
}

func TestGenerateRestoreBat_SanitizesAccountIDMetacharacters(t *testing.T) {
	maliciousInputs := []string{
		`12345" & calc.exe & rem `,
		`123|whoami`,
		"123\r\necho pwned",
		`%TEMP%`,
		`!PATH!`,
		`123<>456`,
		`abc123`,
	}
	for _, bad := range maliciousInputs {
		bat := GenerateRestoreBat(false, true, bad)
		if !strings.Contains(bat, "set \"ACCOUNT_ID=\"\r\n") {
			t.Errorf("input %q should be sanitized to empty ACCOUNT_ID; got:\n%s", bad, bat)
		}
		if strings.Contains(bat, bad) {
			t.Errorf("restore.bat leaked unsanitized targetAccountID %q", bad)
		}
	}

	// Valid digits-only Account ID is preserved
	goodBat := GenerateRestoreBat(false, true, "765611980")
	if !strings.Contains(goodBat, "set \"ACCOUNT_ID=765611980\"\r\n") {
		t.Errorf("valid digits-only Account ID should be preserved in restore.bat")
	}
}

func TestUnpackValidatedPackage_PortableImportPreservesMarkerAndType(t *testing.T) {
	tempDir := testutil.TempDir(t)

	userdataDir := filepath.Join(tempDir, "src", "730", "local", "cfg")
	if err := os.MkdirAll(userdataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userdataDir, "cs2_video.txt"), []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}

	namedZip := filepath.Join(tempDir, "named.zip")
	if _, err := CreateLANPackage(PackageOptions{
		AccountID:       "123456",
		Name:            "LAN_Export_Pack",
		IncludeUserdata: true,
		UserdataDir:     filepath.Join(tempDir, "src", "730"),
		OutputPath:      namedZip,
	}); err != nil {
		t.Fatal(err)
	}

	backupDir := filepath.Join(tempDir, "backup_repo")
	resNamed, err := UnpackValidatedPackage(namedZip, backupDir, "本地导入")
	if err != nil {
		t.Fatalf("UnpackValidatedPackage(named portable) failed: %v", err)
	}
	if resNamed.SourceName != "本地导入 · LAN_Export_Pack" {
		t.Errorf("SourceName = %q; want %q", resNamed.SourceName, "本地导入 · LAN_Export_Pack")
	}
	infoBytes, err := os.ReadFile(filepath.Join(resNamed.DestDir, "remote_info.json"))
	if err != nil {
		t.Fatalf("failed reading remote_info.json: %v", err)
	}
	infoStr := string(infoBytes)
	if !strings.Contains(infoStr, `"type": "portable"`) {
		t.Errorf("remote_info.json missing type portable: %s", infoStr)
	}
	if !strings.Contains(infoStr, `"source_name": "本地导入 · LAN_Export_Pack"`) {
		t.Errorf("remote_info.json missing portable source_name: %s", infoStr)
	}

	// Unnamed package imported locally -> source_name is "本地导入" and type is "portable"
	unnamedZip := filepath.Join(tempDir, "unnamed.zip")
	if _, err := CreateLANPackage(PackageOptions{
		AccountID:       "123456",
		Name:            "",
		IncludeUserdata: true,
		UserdataDir:     filepath.Join(tempDir, "src", "730"),
		OutputPath:      unnamedZip,
	}); err != nil {
		t.Fatal(err)
	}
	resUnnamed, err := UnpackValidatedPackage(unnamedZip, backupDir, "本地导入")
	if err != nil {
		t.Fatalf("UnpackValidatedPackage(unnamed portable) failed: %v", err)
	}
	if resUnnamed.SourceName != "本地导入" {
		t.Errorf("SourceName = %q; want %q", resUnnamed.SourceName, "本地导入")
	}
	infoBytes2, err := os.ReadFile(filepath.Join(resUnnamed.DestDir, "remote_info.json"))
	if err != nil {
		t.Fatalf("failed reading remote_info.json (unnamed): %v", err)
	}
	infoStr2 := string(infoBytes2)
	if !strings.Contains(infoStr2, `"type": "portable"`) || !strings.Contains(infoStr2, `"source_name": "本地导入"`) {
		t.Errorf("unnamed portable remote_info.json mismatch: %s", infoStr2)
	}
}

func TestLANPackage_NestedGameCFGSubdirsExportValidateAndImport(t *testing.T) {
	tempDir := testutil.TempDir(t)
	cfgDir := filepath.Join(tempDir, "game_cfg")
	outsideDir := filepath.Join(tempDir, "outside_cfg")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "escaped.cfg")
	if err := os.WriteFile(outsideFile, []byte("echo escaped"), 0o644); err != nil {
		t.Fatal(err)
	}

	writeCfg := func(rel, content string) {
		t.Helper()
		full := filepath.Join(cfgDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Included depths 0..3 (including a subdir literally named "730" to guard prefix matching)
	wantFiles := map[string]string{
		"autoexec.cfg":   "echo root",
		"mycfg/nades.cfg": "echo nades",
		"a/b/smoke.vcfg": "smoke-vcfg",
		"a/b/c/deep.txt": "deep-notes",
		"730/nades.cfg":  "echo subdir-730",
	}
	for rel, content := range wantFiles {
		writeCfg(rel, content)
	}

	// Excluded: depth 4, hidden dot-dirs, disallowed ext, symlinks/junctions
	writeCfg("a/b/c/d/too_deep.cfg", "skip-depth-4")
	writeCfg(".git/config.cfg", "skip-dot-root")
	writeCfg("mycfg/.hidden/skip.cfg", "skip-dot-nested")
	writeCfg("mycfg/readme.md", "skip-md")

	linkDir := filepath.Join(cfgDir, "linked_dir")
	if err := os.Symlink(outsideDir, linkDir); err != nil && runtime.GOOS == "windows" {
		_ = exec.Command("cmd", "/C", "mklink", "/J", linkDir, outsideDir).Run()
	}
	_ = os.Symlink(outsideFile, filepath.Join(cfgDir, "linked_file.cfg"))

	zipPath := filepath.Join(tempDir, "nested_cfg.zip")
	if _, err := CreateLANPackage(PackageOptions{
		AccountID:  "123456",
		Name:       "NestedCFGPack",
		IncludeCfg: true,
		CfgDir:     cfgDir,
		OutputPath: zipPath,
	}); err != nil {
		t.Fatalf("CreateLANPackage failed: %v", err)
	}

	// ValidatePackage must verify SHA-256 of every nested cfg entry
	valResult, err := ValidatePackage(zipPath)
	if err != nil {
		t.Fatalf("ValidatePackage failed: %v", err)
	}
	if !valResult.AllValid {
		t.Fatalf("expected AllValid=true, got %+v", valResult)
	}
	if !valResult.Metadata.ContainsCfg {
		t.Fatalf("expected ContainsCfg=true")
	}

	gotEntries := make(map[string]bool)
	for _, fi := range valResult.Metadata.Files {
		gotEntries[fi.Path] = true
	}
	if len(gotEntries) != len(wantFiles) {
		t.Fatalf("packaged files = %v (len=%d), want %d files", gotEntries, len(gotEntries), len(wantFiles))
	}
	for rel := range wantFiles {
		zipEntry := "cfg/" + rel
		if !gotEntries[zipEntry] {
			t.Errorf("missing expected zip entry %q in metadata.Files", zipEntry)
		}
	}

	// UnpackValidatedPackage must preserve nested cfg subdirectories (including cfg/730/nades.cfg)
	backupRepo := filepath.Join(tempDir, "backup_repo")
	unpacked, err := UnpackValidatedPackage(zipPath, backupRepo, "本地导入")
	if err != nil {
		t.Fatalf("UnpackValidatedPackage failed: %v", err)
	}
	for rel, wantContent := range wantFiles {
		full := filepath.Join(unpacked.DestDir, "cfg", filepath.FromSlash(rel))
		gotBytes, err := os.ReadFile(full)
		if err != nil {
			t.Errorf("missing unpacked file cfg/%s: %v", rel, err)
			continue
		}
		if string(gotBytes) != wantContent {
			t.Errorf("cfg/%s content = %q, want %q", rel, string(gotBytes), wantContent)
		}
	}
	if _, err := os.Stat(filepath.Join(unpacked.DestDir, "730", "nades.cfg")); err == nil {
		t.Errorf("cfg/730/nades.cfg was misrouted to userdata 730/nades.cfg")
	}

	// Tampering a nested cfg entry must fail SHA-256 verification and block unpack
	tamperedZip := filepath.Join(tempDir, "nested_tampered.zip")
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		w, _ := zw.Create(f.Name)
		if f.Name == "cfg/mycfg/nades.cfg" {
			_, _ = w.Write([]byte("TAMPERED_NESTED_CFG"))
		} else {
			rc, _ := f.Open()
			data := make([]byte, f.UncompressedSize64)
			_, _ = rc.Read(data)
			rc.Close()
			_, _ = w.Write(data)
		}
	}
	zw.Close()
	zr.Close()
	if err := os.WriteFile(tamperedZip, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	tamperedVal, err := ValidatePackage(tamperedZip)
	if err != nil {
		t.Fatalf("ValidatePackage(tampered) returned error: %v", err)
	}
	if tamperedVal.AllValid {
		t.Fatalf("expected AllValid=false when nested cfg/mycfg/nades.cfg is tampered")
	}
	if _, err := UnpackValidatedPackage(tamperedZip, filepath.Join(tempDir, "backup_tampered"), "本地导入"); err == nil {
		t.Fatalf("expected UnpackValidatedPackage to reject tampered nested cfg archive")
	}
}
