package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const baseDirEnvVar = "CS2BACKUP_BASE_DIR"

// ResolveDefaultBaseDir determines the application's base directory for default config/backup paths.
//
// In packaged/autostart execution (e.g. Windows Run key launching "<exe> --autostart" with CWD=System32),
// it resolves to the directory containing the executable so data files stay next to the portable binary.
// In development modes (go run, go test, wails dev), it falls back to the working directory.
func ResolveDefaultBaseDir(exePath, wd, tempDir, envOverride string) string {
	if override := strings.TrimSpace(envOverride); override != "" {
		return cleanOrAbs(override)
	}

	if exe := strings.TrimSpace(exePath); exe != "" {
		cleanExe := filepath.Clean(exe)
		if !isDevExecutable(cleanExe, tempDir) {
			return filepath.Dir(cleanExe)
		}
	}

	if work := strings.TrimSpace(wd); work != "" {
		return filepath.Clean(work)
	}
	return "."
}

// DefaultBaseDir returns the resolved base directory for the current process.
func DefaultBaseDir() string {
	exePath, _ := os.Executable()
	wd, _ := os.Getwd()
	return ResolveDefaultBaseDir(exePath, wd, os.TempDir(), os.Getenv(baseDirEnvVar))
}

// DefaultConfigDir returns the absolute default config directory for the current process.
func DefaultConfigDir() string {
	return filepath.Join(DefaultBaseDir(), "config")
}

func cleanOrAbs(p string) string {
	clean := filepath.Clean(p)
	if abs, err := filepath.Abs(clean); err == nil {
		return abs
	}
	return clean
}

func isDevExecutable(exePath, tempDir string) bool {
	baseLower := strings.ToLower(filepath.Base(exePath))
	if strings.HasSuffix(baseLower, ".test") ||
		strings.HasSuffix(baseLower, ".test.exe") ||
		strings.HasSuffix(baseLower, "-dev") ||
		strings.HasSuffix(baseLower, "-dev.exe") {
		return true
	}

	slashLower := strings.ToLower(filepath.ToSlash(exePath))
	if strings.Contains(slashLower, "/go-build") {
		return true
	}

	if td := strings.TrimSpace(tempDir); td != "" {
		cleanTemp := filepath.Clean(td)
		if isWithinDir(exePath, cleanTemp) {
			return true
		}
	}

	return false
}

func isWithinDir(path, dir string) bool {
	cleanPath := filepath.Clean(path)
	cleanDir := filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		cleanPath = strings.ToLower(cleanPath)
		cleanDir = strings.ToLower(cleanDir)
	}
	rel, err := filepath.Rel(cleanDir, cleanPath)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}
