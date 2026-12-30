package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func setupTestBackupService(t *testing.T) (*Service, string, string) {
	tempDir := testutil.TempDir(t)
	steamDir := filepath.Join(tempDir, "Steam")
	backupDir := filepath.Join(tempDir, "Backup")

	// Create user cfg directory: userdata/123456/730/local/cfg
	userCfgDir := filepath.Join(steamDir, "userdata", "123456", "730", "local", "cfg")
	if err := os.MkdirAll(userCfgDir, 0755); err != nil {
		t.Fatalf("failed to create user cfg dir: %v", err)
	}

	// Create game cfg directory: steamapps/common/Counter-Strike Global Offensive/game/csgo/cfg
	gameCfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	if err := os.MkdirAll(gameCfgDir, 0755); err != nil {
		t.Fatalf("failed to create game cfg dir: %v", err)
	}

	svc, err := NewService(tempDir, nil)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath failed: %v", err)
	}

	return svc, userCfgDir, gameCfgDir
}

func TestReadConfigFile_UserConfig_Success(t *testing.T) {
	svc, userCfgDir, _ := setupTestBackupService(t)

	testContent := "bind \"w\" \"+forward\"\nbind \"s\" \"+back\"\n"
	filePath := filepath.Join(userCfgDir, "cs2_user_keys.vcfg")
	if err := os.WriteFile(filePath, []byte(testContent), 0644); err != nil {
		t.Fatal(err)
	}

	content, err := svc.ReadConfigFile("123456", "cs2_user_keys.vcfg")
	if err != nil {
		t.Fatalf("ReadConfigFile failed: %v", err)
	}
	if content != testContent {
		t.Errorf("content mismatch: got %q, want %q", content, testContent)
	}
}

func TestReadConfigFile_GameCFG_Success(t *testing.T) {
	svc, _, gameCfgDir := setupTestBackupService(t)

	testContent := "echo \"Autoexec Loaded Successfully\"\nfps_max 0\n"
	filePath := filepath.Join(gameCfgDir, "autoexec.cfg")
	if err := os.WriteFile(filePath, []byte(testContent), 0644); err != nil {
		t.Fatal(err)
	}

	content, err := svc.ReadConfigFile("game_cfg", "autoexec.cfg")
	if err != nil {
		t.Fatalf("ReadConfigFile failed: %v", err)
	}
	if content != testContent {
		t.Errorf("content mismatch: got %q, want %q", content, testContent)
	}
}

func TestReadConfigFile_SecurityTraversals(t *testing.T) {
	svc, _, _ := setupTestBackupService(t)

	badCases := []struct {
		name      string
		accountID string
		relPath   string
	}{
		{"dotdot prefix slash", "123456", "../secret.txt"},
		{"dotdot prefix backslash", "123456", `..\secret.txt`},
		{"nested traversal", "123456", `sub/../../secret.txt`},
		{"absolute unix path", "123456", "/etc/passwd"},
		{"absolute win path", "123456", `\windows\win.ini`},
		{"win drive path", "123456", `C:\Windows\System32\cmd.exe`},
		{"win drive rel path", "123456", `C:secret.txt`},
		{"current dir dot", "123456", "."},
		{"parent dir dotdot", "123456", ".."},
		{"empty relPath", "123456", ""},
		{"null byte relPath", "123456", "file\x00.cfg"},
		{"empty accountID", "", "cs2_video.txt"},
		{"accountID traversal unix", "../123456", "cs2_video.txt"},
		{"accountID traversal win", `..\123456`, "cs2_video.txt"},
		{"accountID slash", "123/456", "cs2_video.txt"},
		{"accountID backslash", `123\456`, "cs2_video.txt"},
		{"accountID colon", "C:123456", "cs2_video.txt"},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ReadConfigFile(tc.accountID, tc.relPath)
			if err == nil {
				t.Fatalf("expected error for path traversal attack (%s, %s), got nil", tc.accountID, tc.relPath)
			}
		})
	}
}

func TestReadConfigFile_NotFoundAndDirectory(t *testing.T) {
	svc, userCfgDir, _ := setupTestBackupService(t)

	// File not found
	_, err := svc.ReadConfigFile("123456", "non_existent.cfg")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}

	// Directory target
	subDir := filepath.Join(userCfgDir, "some_dir")
	_ = os.MkdirAll(subDir, 0755)
	_, err = svc.ReadConfigFile("123456", "some_dir")
	if err == nil {
		t.Fatal("expected error when reading a directory, got nil")
	}
}

func TestSaveConfigFileText_UserConfig_Success(t *testing.T) {
	svc, userCfgDir, _ := setupTestBackupService(t)

	newContent := "bind \"mouse1\" \"+attack\"\nbind \"space\" \"+jump\"\n"
	err := svc.SaveConfigFileText("123456", "test_binds.cfg", newContent)
	if err != nil {
		t.Fatalf("SaveConfigFileText failed: %v", err)
	}

	targetFile := filepath.Join(userCfgDir, "test_binds.cfg")
	data, err := os.ReadFile(targetFile)
	if err != nil {
		t.Fatalf("failed to read saved file on disk: %v", err)
	}
	if string(data) != newContent {
		t.Errorf("saved content mismatch: got %q, want %q", string(data), newContent)
	}
}

func TestSaveConfigFileText_GameCFG_Success(t *testing.T) {
	svc, _, gameCfgDir := setupTestBackupService(t)

	newContent := "sv_cheats 1\nmp_warmup_end\n"
	err := svc.SaveConfigFileText("game_cfg", "practice.cfg", newContent)
	if err != nil {
		t.Fatalf("SaveConfigFileText game_cfg failed: %v", err)
	}

	targetFile := filepath.Join(gameCfgDir, "practice.cfg")
	data, err := os.ReadFile(targetFile)
	if err != nil {
		t.Fatalf("failed to read saved game cfg file: %v", err)
	}
	if string(data) != newContent {
		t.Errorf("saved content mismatch: got %q, want %q", string(data), newContent)
	}
}

func TestSaveConfigFileText_SubdirectoryCreation(t *testing.T) {
	svc, userCfgDir, _ := setupTestBackupService(t)

	content := "echo \"Nested Config\"\n"
	err := svc.SaveConfigFileText("123456", "sub/nested/deep.cfg", content)
	if err != nil {
		t.Fatalf("SaveConfigFileText with subdirs failed: %v", err)
	}

	targetFile := filepath.Join(userCfgDir, "sub", "nested", "deep.cfg")
	data, err := os.ReadFile(targetFile)
	if err != nil {
		t.Fatalf("failed to read nested file: %v", err)
	}
	if string(data) != content {
		t.Errorf("content mismatch: got %q, want %q", string(data), content)
	}
}

func TestSaveConfigFileText_ReadOnlyOverwrite(t *testing.T) {
	svc, userCfgDir, _ := setupTestBackupService(t)

	targetFile := filepath.Join(userCfgDir, "readonly.cfg")
	if err := os.WriteFile(targetFile, []byte("old content"), 0444); err != nil {
		t.Fatal(err)
	}

	newContent := "new overwritten content"
	err := svc.SaveConfigFileText("123456", "readonly.cfg", newContent)
	if err != nil {
		t.Fatalf("SaveConfigFileText failed on readonly file: %v", err)
	}

	data, err := os.ReadFile(targetFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != newContent {
		t.Errorf("content mismatch: got %q, want %q", string(data), newContent)
	}
}

func TestSaveConfigFileText_SecurityTraversals(t *testing.T) {
	svc, _, _ := setupTestBackupService(t)

	badCases := []struct {
		name      string
		accountID string
		relPath   string
	}{
		{"dotdot prefix slash", "123456", "../hacked.cfg"},
		{"dotdot prefix backslash", "123456", `..\hacked.cfg`},
		{"nested traversal", "123456", `sub/../../hacked.cfg`},
		{"absolute win path", "123456", `\hacked.cfg`},
		{"win drive path", "123456", `C:\Windows\hacked.cfg`},
		{"empty relPath", "123456", ""},
		{"empty accountID", "", "test.cfg"},
		{"malicious accountID", "../evil", "test.cfg"},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.SaveConfigFileText(tc.accountID, tc.relPath, "dangerous payload")
			if err == nil {
				t.Fatalf("expected error for save traversal (%s, %s), got nil", tc.accountID, tc.relPath)
			}
		})
	}
}

func TestConfigEditor_UnsetSteamPath(t *testing.T) {
	tempDir := testutil.TempDir(t)
	svc, _ := NewService(tempDir, nil)
	// steamPath is not set

	if _, err := svc.ReadConfigFile("123456", "cs2_video.txt"); err == nil {
		t.Error("expected error when steamPath not set, got nil")
	}
	if err := svc.SaveConfigFileText("123456", "cs2_video.txt", "content"); err == nil {
		t.Error("expected error when steamPath not set, got nil")
	}
}

func TestNormalizeNewCFGName(t *testing.T) {
	cases := []struct {
		raw     string
		want    string
		wantErr bool
		why     string
	}{
		{"practice", "practice.cfg", false, "没写后缀自动补"},
		{"practice.cfg", "practice.cfg", false, "写了后缀不重复补"},
		{"Practice.CFG", "Practice.cfg", false, "后缀大小写不敏感，主名保留原样"},
		{"  surf  ", "surf.cfg", false, "首尾空格去掉"},
		{"nade line", "nade line.cfg", false, "中间空格是合法的"},

		{"", "", true, "空"},
		{"   ", "", true, "全空白"},
		{"a/b", "", true, "斜杠"},
		{`a\b`, "", true, "反斜杠"},
		{"a:b", "", true, "盘符/冒号"},
		{"a?b", "", true, "Windows 保留字符"},
		{"practice.txt", "", true, "只接受 .cfg，别拼成 practice.txt.cfg"},
		{".cfg", "", true, "只有后缀"},
		{"trail.", "", true, "结尾是点：用户看得见的字符，报错比悄悄截掉好"},
		// 行尾空格会被 trim 掉而不是报错——用户看不见它，去掉才是他要的结果
		{"trail ", "trail.cfg", false, "行尾空格静默去掉"},
		{"CON", "", true, "Windows 设备名"},
		{"con.cfg", "", true, "设备名带后缀也不行"},
		{"NUL", "", true, "设备名"},
		{"COM1", "", true, "设备名"},
		{"com9.cfg", "", true, "设备名带后缀"},
		{"a\x01b", "", true, "控制字符"},
	}

	for _, c := range cases {
		got, err := NormalizeNewCFGName(c.raw)
		if c.wantErr {
			if err == nil {
				t.Errorf("%s: 期望报错，实际返回 %q", c.why, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: 期望成功，实际报错 %v", c.why, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.why, got, c.want)
		}
	}
}

func TestCreateConfigFile_UserConfig(t *testing.T) {
	svc, userCfgDir, _ := setupTestBackupService(t)

	name, err := svc.CreateConfigFile("123456", "practice")
	if err != nil {
		t.Fatalf("CreateConfigFile failed: %v", err)
	}
	if name != "practice.cfg" {
		t.Errorf("got %q, want practice.cfg", name)
	}

	info, err := os.Stat(filepath.Join(userCfgDir, "practice.cfg"))
	if err != nil {
		t.Fatalf("文件没建出来: %v", err)
	}
	if info.Size() != 0 {
		t.Errorf("新建的文件应该是空的，实际 %d 字节", info.Size())
	}
}

func TestCreateConfigFile_GameCFG(t *testing.T) {
	svc, _, gameCfgDir := setupTestBackupService(t)

	if _, err := svc.CreateConfigFile("game_cfg", "practice.cfg"); err != nil {
		t.Fatalf("CreateConfigFile failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gameCfgDir, "practice.cfg")); err != nil {
		t.Fatalf("通用 cfg 目录里没建出来: %v", err)
	}
}

// 这条是这个功能的核心：新建**绝不能**覆盖已有文件。
// 用户最可能输的就是 autoexec，一旦被清空，工具的前提就破了。
func TestCreateConfigFile_RefusesToOverwrite(t *testing.T) {
	svc, userCfgDir, _ := setupTestBackupService(t)

	original := "bind MOUSE1 +attack\n"
	target := filepath.Join(userCfgDir, "autoexec.cfg")
	if err := os.WriteFile(target, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CreateConfigFile("123456", "autoexec"); err == nil {
		t.Fatal("同名文件已存在，应该报错")
	}

	// 内容必须原封不动
	after, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != original {
		t.Errorf("原文件被改动了！got %q", string(after))
	}
}

// Windows 文件系统不区分大小写，Autoexec.cfg 和 autoexec.cfg 是同一个文件。
func TestCreateConfigFile_CaseInsensitiveCollision(t *testing.T) {
	svc, userCfgDir, _ := setupTestBackupService(t)

	original := "sensitivity 2\n"
	if err := os.WriteFile(filepath.Join(userCfgDir, "Autoexec.cfg"), []byte(original), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CreateConfigFile("123456", "autoexec.cfg"); err == nil {
		t.Fatal("只差大小写也算重名，应该报错")
	}
	after, _ := os.ReadFile(filepath.Join(userCfgDir, "Autoexec.cfg"))
	if string(after) != original {
		t.Errorf("原文件被改动了！got %q", string(after))
	}
}

func TestCreatePracticeCFG_AndDeleteRenameProtection(t *testing.T) {
	svc, userCfgDir, gameCfgDir := setupTestBackupService(t)

	// 1. CreatePracticeCFG creates populated practice.cfg and refuses overwrite
	name, err := svc.CreatePracticeCFG("game_cfg")
	if err != nil {
		t.Fatalf("CreatePracticeCFG failed: %v", err)
	}
	if name != "practice.cfg" {
		t.Fatalf("expected practice.cfg, got %q", name)
	}
	content, err := os.ReadFile(filepath.Join(gameCfgDir, "practice.cfg"))
	if err != nil || !strings.Contains(string(content), "sv_grenade_trajectory_prac_pipreview 1") {
		t.Fatalf("practice.cfg content unexpected: err=%v", err)
	}
	if _, err := svc.CreatePracticeCFG("game_cfg"); err == nil {
		t.Fatalf("expected error when practice.cfg already exists")
	}

	// 2. Rename custom CFG succeeds and preserves directory
	newName, err := svc.RenameConfigFile("game_cfg", "practice.cfg", "my_prac")
	if err != nil {
		t.Fatalf("RenameConfigFile failed: %v", err)
	}
	if newName != "my_prac.cfg" {
		t.Fatalf("expected my_prac.cfg, got %q", newName)
	}
	if _, err := os.Stat(filepath.Join(gameCfgDir, "my_prac.cfg")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}

	// 3. Delete custom CFG creates backup in deleted_cfg and removes file
	backupPath, err := svc.DeleteConfigFile("game_cfg", "my_prac.cfg")
	if err != nil {
		t.Fatalf("DeleteConfigFile failed: %v", err)
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("deleted_cfg backup missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gameCfgDir, "my_prac.cfg")); !os.IsNotExist(err) {
		t.Fatalf("expected my_prac.cfg to be removed")
	}

	// 4. Official game CFG and user .vcfg/cs2_video.txt are strictly protected
	_ = os.WriteFile(filepath.Join(gameCfgDir, "gamemode_competitive.cfg"), []byte("// official\n"), 0o644)
	if _, err := svc.DeleteConfigFile("game_cfg", "gamemode_competitive.cfg"); err == nil {
		t.Fatalf("official game CFG must not be deletable")
	}
	if _, err := svc.RenameConfigFile("game_cfg", "gamemode_competitive.cfg", "hacked.cfg"); err == nil {
		t.Fatalf("official game CFG must not be renamable")
	}
	_ = os.WriteFile(filepath.Join(userCfgDir, "cs2_user_keys_0_slot0.vcfg"), []byte("{}"), 0o644)
	if _, err := svc.DeleteConfigFile("123456", "cs2_user_keys_0_slot0.vcfg"); err == nil {
		t.Fatalf("core .vcfg file must not be deletable")
	}
}

func TestConfigEditor_GetReadOnlyAndSaveWithOptions(t *testing.T) {
	svc, userCfgDir, _ := setupTestBackupService(t)

	target := filepath.Join(userCfgDir, "cs2_video.txt")
	if err := os.WriteFile(target, []byte("old-video"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Initially writable
	ro, err := svc.GetConfigFileReadOnly("123456", "cs2_video.txt")
	if err != nil {
		t.Fatalf("GetConfigFileReadOnly failed: %v", err)
	}
	if ro {
		t.Fatalf("expected writable initially")
	}

	// Save with restoreReadOnly=true locks the file after atomic write
	if err := svc.SaveConfigFileTextWithOptions("123456", "cs2_video.txt", "locked-v1", true); err != nil {
		t.Fatalf("SaveConfigFileTextWithOptions(restoreReadOnly=true) failed: %v", err)
	}
	ro, err = svc.GetConfigFileReadOnly("123456", "cs2_video.txt")
	if err != nil {
		t.Fatalf("GetConfigFileReadOnly after lock failed: %v", err)
	}
	if !ro {
		t.Fatalf("expected file to be read-only when restoreReadOnly=true")
	}
	got, _ := os.ReadFile(target)
	if string(got) != "locked-v1" {
		t.Fatalf("expected locked-v1, got %q", string(got))
	}

	// Save over read-only file with restoreReadOnly=true keeps read-only attribute restored
	if err := svc.SaveConfigFileTextWithOptions("123456", "cs2_video.txt", "locked-v2", true); err != nil {
		t.Fatalf("second SaveConfigFileTextWithOptions(restoreReadOnly=true) failed: %v", err)
	}
	ro, err = svc.GetConfigFileReadOnly("123456", "cs2_video.txt")
	if err != nil {
		t.Fatalf("GetConfigFileReadOnly after second lock failed: %v", err)
	}
	if !ro {
		t.Fatalf("expected read-only to remain set after re-saving with restoreReadOnly=true")
	}
	got, _ = os.ReadFile(target)
	if string(got) != "locked-v2" {
		t.Fatalf("expected locked-v2, got %q", string(got))
	}

	// Save with restoreReadOnly=false (and default SaveConfigFileText) leaves file writable
	if err := svc.SaveConfigFileTextWithOptions("123456", "cs2_video.txt", "unlocked-v3", false); err != nil {
		t.Fatalf("SaveConfigFileTextWithOptions(restoreReadOnly=false) failed: %v", err)
	}
	ro, err = svc.GetConfigFileReadOnly("123456", "cs2_video.txt")
	if err != nil {
		t.Fatalf("GetConfigFileReadOnly after unlock failed: %v", err)
	}
	if ro {
		t.Fatalf("expected writable when restoreReadOnly=false")
	}
	got, _ = os.ReadFile(target)
	if string(got) != "unlocked-v3" {
		t.Fatalf("expected unlocked-v3, got %q", string(got))
	}

	// Traversal guard on GetConfigFileReadOnly
	if _, err := svc.GetConfigFileReadOnly("123456", "../escape.txt"); err == nil {
		t.Fatal("expected traversal error on GetConfigFileReadOnly")
	}
	if _, err := svc.GetConfigFileReadOnly("123456", "missing.cfg"); err == nil {
		t.Fatal("expected error for missing file on GetConfigFileReadOnly")
	}
}

func TestConfigEditor_GameCFGSubdirectoriesOpenSaveAndTraversal(t *testing.T) {
	svc, _, gameCfgDir := setupTestBackupService(t)

	nestedPath := filepath.Join(gameCfgDir, "mycfg", "nades.cfg")
	if err := os.MkdirAll(filepath.Dir(nestedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nestedPath, []byte("sv_cheats 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Open existing nested file via POSIX relative path
	content, err := svc.ReadConfigFile("game_cfg", "mycfg/nades.cfg")
	if err != nil {
		t.Fatalf("ReadConfigFile(game_cfg, mycfg/nades.cfg) failed: %v", err)
	}
	if content != "sv_cheats 1\n" {
		t.Fatalf("content = %q, want %q", content, "sv_cheats 1\n")
	}

	// Save modified content with report & read-only lock option
	changes, err := svc.SaveConfigFileTextWithReportAndOptions("game_cfg", "mycfg/nades.cfg", "sv_cheats 1\nsv_infinite_ammo 1\n", true)
	if err != nil {
		t.Fatalf("SaveConfigFileTextWithReportAndOptions nested failed: %v", err)
	}
	if len(changes) == 0 {
		t.Errorf("expected semantic changes reported for nested cfg save")
	}
	for _, ch := range changes {
		if ch.Note != "" && ch.Note != "mycfg/nades.cfg" {
			t.Errorf("expected POSIX note mycfg/nades.cfg, got %q", ch.Note)
		}
	}

	ro, err := svc.GetConfigFileReadOnly("game_cfg", "mycfg/nades.cfg")
	if err != nil {
		t.Fatalf("GetConfigFileReadOnly nested failed: %v", err)
	}
	if !ro {
		t.Errorf("expected nested file to be read-only after save with restoreReadOnly=true")
	}

	// Unlock on subsequent save
	if err := svc.SaveConfigFileText("game_cfg", "mycfg/nades.cfg", "sv_cheats 0\n"); err != nil {
		t.Fatalf("SaveConfigFileText unlock failed: %v", err)
	}
	got, _ := os.ReadFile(nestedPath)
	if string(got) != "sv_cheats 0\n" {
		t.Errorf("saved nested content = %q, want %q", string(got), "sv_cheats 0\n")
	}

	// Reject traversals on game_cfg scope
	for _, bad := range []string{
		"../outside.cfg",
		`..\outside.cfg`,
		"mycfg/../../outside.cfg",
		"/etc/passwd",
		`C:\Windows\win.ini`,
		"C:secret.cfg",
	} {
		if _, err := svc.ReadConfigFile("game_cfg", bad); err == nil {
			t.Errorf("ReadConfigFile(game_cfg, %q) should fail", bad)
		}
		if err := svc.SaveConfigFileText("game_cfg", bad, "evil"); err == nil {
			t.Errorf("SaveConfigFileText(game_cfg, %q) should fail", bad)
		}
	}
}

func TestConfigEditor_RejectsSymlinkAndJunctionEscape(t *testing.T) {
	svc, _, gameCfgDir := setupTestBackupService(t)

	outsideDir := filepath.Join(testutil.TempDir(t), "outside_secret")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideSecret := filepath.Join(outsideDir, "secret.cfg")
	if err := os.WriteFile(outsideSecret, []byte("DO_NOT_TOUCH"), 0o644); err != nil {
		t.Fatal(err)
	}

	createDirSymlinkOrJunction(t, outsideDir, filepath.Join(gameCfgDir, "escape_dir"))

	if _, err := svc.ReadConfigFile("game_cfg", "escape_dir/secret.cfg"); err == nil {
		t.Fatal("ReadConfigFile must reject directory symlink/junction escape")
	}
	if _, err := svc.GetConfigFileReadOnly("game_cfg", "escape_dir/secret.cfg"); err == nil {
		t.Fatal("GetConfigFileReadOnly must reject directory symlink/junction escape")
	}
	if err := svc.SaveConfigFileText("game_cfg", "escape_dir/secret.cfg", "OVERWRITTEN"); err == nil {
		t.Fatal("SaveConfigFileText must reject directory symlink/junction escape")
	}
	if err := svc.SaveConfigFileText("game_cfg", "escape_dir/new_file.cfg", "CREATED_OUTSIDE"); err == nil {
		t.Fatal("SaveConfigFileText must reject creating new files through symlink/junction dir")
	}

	// File symlink test (when OS allows file symlinks)
	fileLink := filepath.Join(gameCfgDir, "escape_file.cfg")
	if err := os.Symlink(outsideSecret, fileLink); err == nil {
		if _, err := svc.ReadConfigFile("game_cfg", "escape_file.cfg"); err == nil {
			t.Fatal("ReadConfigFile must reject file symlink escape")
		}
		if _, err := svc.GetConfigFileReadOnly("game_cfg", "escape_file.cfg"); err == nil {
			t.Fatal("GetConfigFileReadOnly must reject file symlink escape")
		}
		if err := svc.SaveConfigFileText("game_cfg", "escape_file.cfg", "OVERWRITTEN_FILE"); err == nil {
			t.Fatal("SaveConfigFileText must reject file symlink escape")
		}
	}

	// Ensure outside file remained untouched
	got, err := os.ReadFile(outsideSecret)
	if err != nil {
		t.Fatalf("failed reading outside secret: %v", err)
	}
	if string(got) != "DO_NOT_TOUCH" {
		t.Fatalf("outside secret was modified! got %q", string(got))
	}
}

