package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
	"cs2backup/internal/testutil"
)

func TestResolveDefaultBaseDir_UsesExecutableDirWhenCwdDiffers(t *testing.T) {
	tempDir := filepath.Join(testutil.TempDir(t), "tmp")
	exeDir := filepath.Join(testutil.TempDir(t), "portable-app")
	exePath := filepath.Join(exeDir, "cs2backup.exe")
	system32 := filepath.Join(testutil.TempDir(t), "System32")

	got := ResolveDefaultBaseDir(exePath, system32, tempDir, "")
	if got != exeDir {
		t.Fatalf("ResolveDefaultBaseDir() = %q, want exeDir %q", got, exeDir)
	}
}

func TestResolveDefaultBaseDir_FallsBackToWorkingDirInDevModes(t *testing.T) {
	root := testutil.TempDir(t)
	tempDir := filepath.Join(root, "temp")
	wd := filepath.Join(root, "workspace")

	cases := []struct {
		name    string
		exePath string
	}{
		{
			name:    "go run inside temp dir",
			exePath: filepath.Join(tempDir, "go-build12345", "b001", "exe", "main.exe"),
		},
		{
			name:    "go test binary",
			exePath: filepath.Join(root, "cache", "app.test.exe"),
		},
		{
			name:    "wails dev binary",
			exePath: filepath.Join(wd, "build", "bin", "cs2backup-dev.exe"),
		},
		{
			name:    "empty executable path",
			exePath: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveDefaultBaseDir(tc.exePath, wd, tempDir, "")
			if got != wd {
				t.Fatalf("ResolveDefaultBaseDir(%q) = %q, want wd %q", tc.exePath, got, wd)
			}
		})
	}
}

func TestResolveDefaultBaseDir_EnvOverrideTakesPrecedence(t *testing.T) {
	root := testutil.TempDir(t)
	override := filepath.Join(root, "custom-base")
	exePath := filepath.Join(root, "portable", "cs2backup.exe")
	wd := filepath.Join(root, "System32")

	got := ResolveDefaultBaseDir(exePath, wd, filepath.Join(root, "tmp"), override)
	if got != override {
		t.Fatalf("ResolveDefaultBaseDir() = %q, want override %q", got, override)
	}
}

func TestNewAppServiceWithConfigDir_ResolvesAbsoluteSiblingBackupPath(t *testing.T) {
	root := testutil.TempDir(t)
	appDir := filepath.Join(root, "portable")
	configDir := filepath.Join(appDir, "config")
	wantBackup := filepath.Join(appDir, "backup")

	svc := NewAppServiceWithConfigDir(configDir)
	defer svc.WaitBackground()

	if got := svc.GetBackupPath(); got != wantBackup {
		t.Fatalf("GetBackupPath() = %q, want %q", got, wantBackup)
	}
}

func TestNewAppServiceWithConfigDir_ResolvesRelativeSavedBackupPathAgainstAppDir(t *testing.T) {
	root := testutil.TempDir(t)
	appDir := filepath.Join(root, "portable")
	configDir := filepath.Join(appDir, "config")

	cm, err := steam.NewCacheManager(configDir)
	if err != nil {
		t.Fatalf("NewCacheManager failed: %v", err)
	}
	if err := cm.SaveBackupPath("backup"); err != nil {
		t.Fatalf("SaveBackupPath failed: %v", err)
	}

	svc := NewAppServiceWithConfigDir(configDir)
	defer svc.WaitBackground()

	wantBackup := filepath.Join(appDir, "backup")
	if got := svc.GetBackupPath(); got != wantBackup {
		t.Fatalf("GetBackupPath() = %q, want %q", got, wantBackup)
	}
}

func TestNewAppServiceWithConfigDir_LogsInitErrorsInsteadOfSwallowing(t *testing.T) {
	root := testutil.TempDir(t)
	// Place a regular file where configDir expects a directory so MkdirAll fails cleanly.
	blockingFile := filepath.Join(root, "not-a-dir")
	if err := os.WriteFile(blockingFile, []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewAppServiceWithConfigDir(blockingFile)
	defer svc.WaitBackground()

	logs := svc.GetLogs()
	foundErr := false
	for _, entry := range logs {
		if entry.Level == logger.LevelError && strings.Contains(entry.Message, "初始化") {
			foundErr = true
			break
		}
	}
	if !foundErr {
		t.Fatalf("expected initialization errors to be recorded in log buffer, got logs: %+v", logs)
	}
}
