package lan

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cs2backup/internal/steam"
)

const (
	copyBufferSize     = 64 * 1024 // 64KB per ADR 0002
	maxPackageCFGDepth = 3
)

var allowedPackageCFGExts = map[string]bool{
	".cfg":  true,
	".vcfg": true,
	".txt":  true,
}

func walkPackageCFGDir(cfgDir string, maxDepth int, fn func(relSlash, absPath string) error) error {
	var walk func(curDir, relPrefix string, depth int) error
	walk = func(curDir, relPrefix string, depth int) error {
		entries, err := os.ReadDir(curDir)
		if err != nil {
			if depth == 0 {
				return err
			}
			return nil
		}

		for _, entry := range entries {
			name := entry.Name()
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}

			entryPath := filepath.Join(curDir, name)
			info, err := os.Lstat(entryPath)
			if err != nil {
				continue
			}
			if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
				continue
			}

			relSlash := name
			if relPrefix != "" {
				relSlash = relPrefix + "/" + name
			}

			if info.IsDir() {
				if strings.HasPrefix(name, ".") || depth >= maxDepth {
					continue
				}
				if err := walk(entryPath, relSlash, depth+1); err != nil {
					return err
				}
				continue
			}

			if !info.Mode().IsRegular() {
				continue
			}

			ext := strings.ToLower(path.Ext(name))
			if !allowedPackageCFGExts[ext] {
				continue
			}

			if err := fn(relSlash, entryPath); err != nil {
				return err
			}
		}

		return nil
	}

	return walk(cfgDir, "", 0)
}

var copyBufPool = sync.Pool{
	New: func() interface{} {
		buf := make([]byte, copyBufferSize)
		return &buf
	},
}

type PackageMetadata struct {
	Name                  string            `json:"name"`
	AccountID             string            `json:"account_id,omitempty"`
	Created               string            `json:"created"`
	ContainsCfg           bool              `json:"contains_cfg"`
	ContainsUserdata      bool              `json:"contains_userdata"`
	LaunchOptions         string            `json:"launch_options,omitempty"`
	LaunchOptionsCaptured bool              `json:"launch_options_captured,omitempty"`
	SteamUserdata         string            `json:"steam_userdata_path,omitempty"`
	CS2CfgPath            string            `json:"cs2_cfg_path,omitempty"`
	Files                 []PackageFileInfo `json:"files"`
	Type                  string            `json:"type,omitempty"`
}

// PackageFileInfo holds metadata for an individual file inside a LAN Package.
type PackageFileInfo struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// PackageInfo provides summary information about a created LAN Package on disk.
type PackageInfo struct {
	Filename string `json:"filename"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
}

// PackageOptions configures creation of a LAN Package.
type PackageOptions struct {
	AccountID             string
	Name                  string
	IncludeUserdata       bool
	UserdataDir           string // Root of 730/ folder or directory containing 730/
	IncludeCfg            bool
	CfgDir                string // Root of cfg files
	LaunchOptions         string
	LaunchOptionsCaptured bool
	OutputPath            string
	CreatedAt             time.Time // Optional deterministic timestamp for resumable on-the-fly streaming
}

// RestoreBatOptions controls generation of the offline Windows restore.bat script.
type RestoreBatOptions struct {
	HasCfg                bool
	HasUserdata           bool
	TargetAccountID       string
	LaunchOptionsCaptured bool
	HasLaunchOptionsText  bool
}

// PackageValidationResult reports the validation outcome of a LAN Package.
type PackageValidationResult struct {
	Valid         bool                 `json:"valid"`
	AllValid      bool                 `json:"all_valid"`
	HasRestoreBat bool                 `json:"has_restore_bat"`
	Metadata      PackageMetadata      `json:"metadata"`
	Validation    []FileValidationItem `json:"validation"`
}

// FileValidationItem reports the check status of an individual file in a package.
type FileValidationItem struct {
	Path     string `json:"path"`
	Valid    bool   `json:"valid"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Error    string `json:"error,omitempty"`
}

// GenerateRestoreBat creates the Windows restore.bat script content.
func GenerateRestoreBat(hasCfg, hasUserdata bool, targetAccountID ...string) string {
	accID := ""
	if len(targetAccountID) > 0 {
		accID = targetAccountID[0]
	}
	return GenerateRestoreBatWithOptions(RestoreBatOptions{
		HasCfg:          hasCfg,
		HasUserdata:     hasUserdata,
		TargetAccountID: accID,
	})
}

// GenerateRestoreBatWithOptions creates the Windows restore.bat script content.
// When LaunchOptionsCaptured is true, launch options are printed read-only from launch_options.txt
// via cmd.exe `type` (never mutating localconfig.vdf and never interpolating untrusted strings).
func GenerateRestoreBatWithOptions(opts RestoreBatOptions) string {
	hasCfg := opts.HasCfg
	hasUserdata := opts.HasUserdata
	var targetAccountID []string
	if opts.TargetAccountID != "" {
		targetAccountID = []string{opts.TargetAccountID}
	}
	var sb strings.Builder
	sb.WriteString("@echo off\r\n")
	sb.WriteString("chcp 65001 >nul\r\n")
	sb.WriteString("setlocal enabledelayedexpansion\r\n")
	sb.WriteString("title CS2 CFG Backup Restore\r\n\r\n")
	sb.WriteString("echo.\r\n")
	sb.WriteString("echo  ============================================\r\n")
	sb.WriteString("echo         CS2 CFG Backup Restore\r\n")
	sb.WriteString("echo  ============================================\r\n")
	sb.WriteString("echo.\r\n\r\n")

	sb.WriteString(":: ===== Check CS2 Process =====\r\n")
	sb.WriteString("tasklist /FI \"IMAGENAME eq cs2.exe\" 2>nul | find /I \"cs2.exe\" >nul\r\n")
	sb.WriteString("if !errorlevel! equ 0 (\r\n")
	sb.WriteString("    echo  [WARN] cs2.exe is currently running! Please close CS2 before restoring so files are not overwritten on exit.\r\n")
	sb.WriteString("    echo.\r\n")
	sb.WriteString(")\r\n\r\n")

	sb.WriteString(":: ===== Detect Steam =====\r\n")
	sb.WriteString("set \"STEAM_PATH=\"\r\n")
	sb.WriteString("for /f \"tokens=2,*\" %%A in ('reg query \"HKCU\\Software\\Valve\\Steam\" /v SteamPath 2^>nul ^| find /I \"SteamPath\"') do (\r\n")
	sb.WriteString("    set \"REG_STEAM=%%B\"\r\n")
	sb.WriteString("    set \"REG_STEAM=!REG_STEAM:/=\\!\"\r\n")
	sb.WriteString("    if exist \"!REG_STEAM!\\steam.exe\" (\r\n")
	sb.WriteString("        set \"STEAM_PATH=!REG_STEAM!\"\r\n")
	sb.WriteString("        echo  [OK] Steam ^(Registry^): !STEAM_PATH!\r\n")
	sb.WriteString("    )\r\n")
	sb.WriteString(")\r\n\r\n")
	sb.WriteString("if \"!STEAM_PATH!\"==\"\" (\r\n")
	sb.WriteString("    for %%D in (C D E F G H) do (\r\n")
	sb.WriteString("        for %%P in (\r\n")
	sb.WriteString("            \"%%D:\\Steam\"\r\n")
	sb.WriteString("            \"%%D:\\Program Files (x86)\\Steam\"\r\n")
	sb.WriteString("            \"%%D:\\Program Files\\Steam\"\r\n")
	sb.WriteString("        ) do (\r\n")
	sb.WriteString("            if \"!STEAM_PATH!\"==\"\" if exist \"%%~P\\steam.exe\" (\r\n")
	sb.WriteString("                set \"STEAM_PATH=%%~P\"\r\n")
	sb.WriteString("                echo  [OK] Steam: %%~P\r\n")
	sb.WriteString("            )\r\n")
	sb.WriteString("        )\r\n")
	sb.WriteString("    )\r\n")
	sb.WriteString(")\r\n\r\n")

	sb.WriteString("if \"!STEAM_PATH!\"==\"\" (\r\n")
	sb.WriteString("    echo.\r\n")
	sb.WriteString("    echo  [ERROR] Steam not found!\r\n")
	sb.WriteString("    echo  Please install Steam or place this BAT next to Steam.\r\n")
	sb.WriteString("    echo.\r\n")
	sb.WriteString("    goto :DONE\r\n")
	sb.WriteString(")\r\n\r\n")

	if hasCfg {
		sb.WriteString("echo.\r\n")
		sb.WriteString("echo ===== CFG Restore =====\r\n\r\n")
		sb.WriteString("set \"CS2_CFG=\"\r\n\r\n")
		sb.WriteString("if exist \"!STEAM_PATH!\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\" (\r\n")
		sb.WriteString("    set \"CS2_CFG=!STEAM_PATH!\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\"\r\n")
		sb.WriteString(")\r\n\r\n")

		sb.WriteString("if \"!CS2_CFG!\"==\"\" (\r\n")
		sb.WriteString("    if exist \"!STEAM_PATH!\\steamapps\\libraryfolders.vdf\" (\r\n")
		sb.WriteString("        for /f \"usebackq tokens=1,* delims=\t \" %%a in (\"!STEAM_PATH!\\steamapps\\libraryfolders.vdf\") do (\r\n")
		sb.WriteString("            if /i \"%%~a\"==\"path\" (\r\n")
		sb.WriteString("                set \"LIB_PATH=%%~b\"\r\n")
		sb.WriteString("                set \"LIB_PATH=!LIB_PATH:\\\\=\\!\"\r\n")
		sb.WriteString("                if exist \"!LIB_PATH!\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\" (\r\n")
		sb.WriteString("                    set \"CS2_CFG=!LIB_PATH!\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\"\r\n")
		sb.WriteString("                )\r\n")
		sb.WriteString("            )\r\n")
		sb.WriteString("        )\r\n")
		sb.WriteString("    )\r\n")
		sb.WriteString(")\r\n\r\n")

		sb.WriteString("if \"!CS2_CFG!\"==\"\" (\r\n")
		sb.WriteString("    for %%D in (C D E F G H) do (\r\n")
		sb.WriteString("        for %%L in (\"%%D:\\SteamLibrary\" \"%%D:\\Steam\") do (\r\n")
		sb.WriteString("            if exist \"%%~L\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\" (\r\n")
		sb.WriteString("                set \"CS2_CFG=%%~L\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\"\r\n")
		sb.WriteString("            )\r\n")
		sb.WriteString("        )\r\n")
		sb.WriteString("    )\r\n")
		sb.WriteString(")\r\n\r\n")

		sb.WriteString("if \"!CS2_CFG!\"==\"\" (\r\n")
		sb.WriteString("    echo  [WARN] CS2 cfg directory not found.\r\n")
		sb.WriteString("    echo  Opening backup cfg folder for manual copy...\r\n")
		sb.WriteString("    start \"\" \"%~dp0cfg\"\r\n")
		sb.WriteString(") else (\r\n")
		sb.WriteString("    echo  [OK] CS2 cfg: !CS2_CFG!\r\n")
		sb.WriteString("    echo.\r\n")
		sb.WriteString("    echo  Copying CFG files with xcopy/robocopy...\r\n")
		sb.WriteString("    if exist \"%~dp0cfg\" (\r\n")
		sb.WriteString("        xcopy \"%~dp0cfg\" \"!CS2_CFG!\\\" /e /i /y /r >nul 2>&1\r\n")
		sb.WriteString("        if !errorlevel! neq 0 (\r\n")
		sb.WriteString("            robocopy \"%~dp0cfg\" \"!CS2_CFG!\" /e /np /nfl /ndl >nul 2>&1\r\n")
		sb.WriteString("        )\r\n")
		sb.WriteString("        echo  [OK] CFG files successfully copied to !CS2_CFG!\r\n")
		sb.WriteString("    )\r\n")
		sb.WriteString(")\r\n\r\n")
	}

	if hasUserdata {
		prefilledAcc := ""
		if len(targetAccountID) > 0 && isASCIIAccountDigits(targetAccountID[0]) {
			prefilledAcc = targetAccountID[0]
		}

		sb.WriteString("echo.\r\n")
		sb.WriteString("echo ===== Userdata Restore =====\r\n\r\n")
		sb.WriteString("set \"UD_DIR=\"\r\n")
		sb.WriteString("if exist \"!STEAM_PATH!\\userdata\" set \"UD_DIR=!STEAM_PATH!\\userdata\"\r\n\r\n")
		sb.WriteString("if \"!UD_DIR!\"==\"\" (\r\n")
		sb.WriteString("    echo  [WARN] Steam userdata not found.\r\n")
		sb.WriteString("    goto :SKIP_USERDATA\r\n")
		sb.WriteString(")\r\n\r\n")
		sb.WriteString(fmt.Sprintf("set \"ACCOUNT_ID=%s\"\r\n\r\n", prefilledAcc))
		sb.WriteString("if \"!ACCOUNT_ID!\"==\"\" (\r\n")
		sb.WriteString("    set \"ACC_COUNT=0\"\r\n")
		sb.WriteString("    for /d %%U in (\"!UD_DIR!\\*\") do (\r\n")
		sb.WriteString("        if /i not \"%%~nxU\"==\"0\" if /i not \"%%~nxU\"==\"anonymous\" (\r\n")
		sb.WriteString("            set /a ACC_COUNT+=1\r\n")
		sb.WriteString("            set \"ACC_!ACC_COUNT!=%%~nxU\"\r\n")
		sb.WriteString("        )\r\n")
		sb.WriteString("    )\r\n")
		sb.WriteString("    if !ACC_COUNT! equ 1 (\r\n")
		sb.WriteString("        set \"ACCOUNT_ID=!ACC_1!\"\r\n")
		sb.WriteString("    ) else if !ACC_COUNT! gtr 1 (\r\n")
		sb.WriteString("        echo  [WARN] Multiple Steam accounts detected ^(!ACC_COUNT!^):\r\n")
		sb.WriteString("        for /l %%I in (1,1,!ACC_COUNT!) do (\r\n")
		sb.WriteString("            echo    [%%I] !ACC_%%I!\r\n")
		sb.WriteString("        )\r\n")
		sb.WriteString("        set \"ACC_CHOICE=\"\r\n")
		sb.WriteString("        set /p \"ACC_CHOICE=  Select account number (1-!ACC_COUNT!) or enter AccountID (blank to skip): \"\r\n")
		sb.WriteString("        if not \"!ACC_CHOICE!\"==\"\" (\r\n")
		sb.WriteString("            for /l %%I in (1,1,!ACC_COUNT!) do (\r\n")
		sb.WriteString("                if \"!ACC_CHOICE!\"==\"%%I\" set \"ACCOUNT_ID=!ACC_%%I!\"\r\n")
		sb.WriteString("            )\r\n")
		sb.WriteString("            if \"!ACCOUNT_ID!\"==\"\" set \"ACCOUNT_ID=!ACC_CHOICE!\"\r\n")
		sb.WriteString("        )\r\n")
		sb.WriteString("    )\r\n")
		sb.WriteString(")\r\n\r\n")
		sb.WriteString("if not \"!ACCOUNT_ID!\"==\"\" (\r\n")
		sb.WriteString("    set \"DEST_730=!UD_DIR!\\!ACCOUNT_ID!\\730\"\r\n")
		sb.WriteString("    echo  Target Account ID: !ACCOUNT_ID!\r\n")
		sb.WriteString("    echo  Restoring 730 user configuration to !DEST_730!...\r\n")
		sb.WriteString("    if not exist \"!DEST_730!\" mkdir \"!DEST_730!\"\r\n")
		sb.WriteString("    set \"SRC_730=\"\r\n")
		sb.WriteString("    if exist \"%~dp0730\" set \"SRC_730=%~dp0730\"\r\n")
		sb.WriteString("    if exist \"%~dp0userdata\\730\" set \"SRC_730=%~dp0userdata\\730\"\r\n")
		sb.WriteString("    if \"!SRC_730!\"==\"\" if exist \"%~dp0userdata\" set \"SRC_730=%~dp0userdata\"\r\n")
		sb.WriteString("    if not \"!SRC_730!\"==\"\" (\r\n")
		sb.WriteString("        xcopy \"!SRC_730!\" \"!DEST_730!\\\" /e /i /y /r >nul 2>&1\r\n")
		sb.WriteString("        if !errorlevel! neq 0 (\r\n")
		sb.WriteString("            robocopy \"!SRC_730!\" \"!DEST_730!\" /e /np /nfl /ndl >nul 2>&1\r\n")
		sb.WriteString("        )\r\n")
		sb.WriteString("        echo  [OK] Userdata 730 files copied to !DEST_730!\r\n")
		sb.WriteString("    )\r\n")
		sb.WriteString(") else (\r\n")
		sb.WriteString("    echo  [WARN] No Account ID specified. Opening folders for manual copy...\r\n")
		sb.WriteString("    if exist \"%~dp0730\" start \"\" \"%~dp0730\"\r\n")
		sb.WriteString("    start \"\" \"!UD_DIR!\"\r\n")
		sb.WriteString(")\r\n\r\n")
		sb.WriteString(":SKIP_USERDATA\r\n")
	}

	if opts.LaunchOptionsCaptured {
		sb.WriteString("echo.\r\n")
		sb.WriteString("echo ===== CS2 Launch Options ^(Read-Only^) =====\r\n")
		if opts.HasLaunchOptionsText {
			sb.WriteString("echo  Saved launch options ^(copy into Steam ^> CS2 ^> Properties ^> Launch Options^):\r\n")
			sb.WriteString("echo.\r\n")
			sb.WriteString("if exist \"%~dp0launch_options.txt\" (\r\n")
			sb.WriteString("    type \"%~dp0launch_options.txt\"\r\n")
			sb.WriteString(")\r\n")
			sb.WriteString("echo.\r\n")
			sb.WriteString("echo  Note: Also saved in launch_options.txt. restore.bat never modifies localconfig.vdf.\r\n")
		} else {
			sb.WriteString("echo  Captured launch options: ^(empty^)\r\n")
			sb.WriteString("echo  Note: restore.bat never modifies localconfig.vdf.\r\n")
		}
		sb.WriteString("echo.\r\n")
	}

	sb.WriteString("echo.\r\n")
	sb.WriteString("echo  ============================================\r\n")
	sb.WriteString("echo   Restore complete!\r\n")
	sb.WriteString("echo  ============================================\r\n")
	sb.WriteString("echo.\r\n")
	sb.WriteString("echo  You can close this window and launch CS2.\r\n")
	sb.WriteString("echo.\r\n\r\n")
	sb.WriteString(":DONE\r\n")
	sb.WriteString("echo  Press any key to exit...\r\n")
	sb.WriteString("pause >nul\r\n")

	return sb.String()
}

func isASCIIAccountDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func SanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	res := b.String()
	if res == "" {
		return "package"
	}
	return res
}

// StreamLANPackage builds and streams a standard LAN Package ZIP into the provided io.Writer.
func StreamLANPackage(w io.Writer, opts PackageOptions) (*PackageMetadata, error) {
	if !opts.IncludeUserdata && !opts.IncludeCfg {
		return nil, fmt.Errorf("至少需要包含 Userdata 或全局游戏 CFG 中的一项")
	}

	zw := zip.NewWriter(w)
	defer zw.Close()

	createdAt := opts.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}

	sanitizedLO := ""
	if opts.LaunchOptionsCaptured {
		sanitizedLO = steam.SanitizeLaunchOptions(opts.LaunchOptions)
	}

	metadata := &PackageMetadata{
		Name:                  opts.Name,
		AccountID:             opts.AccountID,
		Created:               createdAt.Format(time.RFC3339),
		ContainsCfg:           false,
		ContainsUserdata:      false,
		LaunchOptions:         sanitizedLO,
		LaunchOptionsCaptured: opts.LaunchOptionsCaptured,
		Files:                 make([]PackageFileInfo, 0),
		Type:                  "lan_package",
	}

	// 1. Add Userdata (730)
	if opts.IncludeUserdata && opts.UserdataDir != "" {
		if fi, err := os.Stat(opts.UserdataDir); err == nil && fi.IsDir() {
			var baseDir string
			var prefix string
			if filepath.Base(opts.UserdataDir) == "730" {
				baseDir = opts.UserdataDir
				prefix = "730/"
			} else if has730, _ := os.Stat(filepath.Join(opts.UserdataDir, "730")); has730 != nil && has730.IsDir() {
				baseDir = filepath.Join(opts.UserdataDir, "730")
				prefix = "730/"
			} else {
				baseDir = opts.UserdataDir
				prefix = "730/"
			}

			err = filepath.Walk(baseDir, func(path string, info os.FileInfo, walkErr error) error {
				if walkErr != nil || info.IsDir() {
					return walkErr
				}
				rel, err := filepath.Rel(baseDir, path)
				if err != nil {
					return err
				}
				zipEntryName := prefix + filepath.ToSlash(rel)
				infoEntry, err := writeFileToZip(zw, path, zipEntryName)
				if err != nil {
					return err
				}
				metadata.Files = append(metadata.Files, *infoEntry)
				return nil
			})
			if err != nil {
				return nil, fmt.Errorf("failed adding userdata to package: %w", err)
			}
			if len(metadata.Files) > 0 {
				metadata.ContainsUserdata = true
			}
		}
	}

	// 2. Add Game CFG (recursive up to maxPackageCFGDepth, skipping hidden dot-dirs and symlinks)
	if opts.IncludeCfg && opts.CfgDir != "" {
		if fi, err := os.Stat(opts.CfgDir); err == nil && fi.IsDir() {
			cfgCount := 0
			err = walkPackageCFGDir(opts.CfgDir, maxPackageCFGDepth, func(relSlash, absPath string) error {
				zipEntryName := "cfg/" + relSlash
				infoEntry, err := writeFileToZip(zw, absPath, zipEntryName)
				if err != nil {
					return err
				}
				metadata.Files = append(metadata.Files, *infoEntry)
				cfgCount++
				return nil
			})
			if err != nil {
				return nil, fmt.Errorf("failed adding cfg to package: %w", err)
			}
			if cfgCount > 0 {
				metadata.ContainsCfg = true
			}
		}
	}

	// 2.5 launch_options.txt (read-only human-readable file when captured, tracked in metadata.Files)
	if metadata.LaunchOptionsCaptured {
		var txtBytes []byte
		if metadata.LaunchOptions != "" {
			txtBytes = []byte(metadata.LaunchOptions + "\r\n")
		}
		infoEntry, err := writeBytesToZip(zw, "launch_options.txt", txtBytes)
		if err != nil {
			return nil, fmt.Errorf("failed writing launch_options.txt: %w", err)
		}
		metadata.Files = append(metadata.Files, *infoEntry)
	}

	// 3. metadata.json
	metaBytes, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed marshalling metadata: %w", err)
	}
	metaWriter, err := zw.Create("metadata.json")
	if err != nil {
		return nil, fmt.Errorf("failed creating metadata.json in zip: %w", err)
	}
	if _, err := metaWriter.Write(metaBytes); err != nil {
		return nil, fmt.Errorf("failed writing metadata.json: %w", err)
	}

	// 4. restore.bat
	batContent := GenerateRestoreBatWithOptions(RestoreBatOptions{
		HasCfg:                metadata.ContainsCfg,
		HasUserdata:           metadata.ContainsUserdata,
		TargetAccountID:       metadata.AccountID,
		LaunchOptionsCaptured: metadata.LaunchOptionsCaptured,
		HasLaunchOptionsText:  metadata.LaunchOptions != "",
	})
	batWriter, err := zw.Create("restore.bat")
	if err != nil {
		return nil, fmt.Errorf("failed creating restore.bat in zip: %w", err)
	}
	if _, err := batWriter.Write([]byte(batContent)); err != nil {
		return nil, fmt.Errorf("failed writing restore.bat: %w", err)
	}

	return metadata, nil
}

func writeBytesToZip(zw *zip.Writer, zipName string, content []byte) (*PackageFileInfo, error) {
	w, err := zw.Create(zipName)
	if err != nil {
		return nil, err
	}
	if len(content) > 0 {
		if _, err := w.Write(content); err != nil {
			return nil, err
		}
	}
	sum := sha256.Sum256(content)
	return &PackageFileInfo{
		Path:   zipName,
		Size:   int64(len(content)),
		SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

func writeFileToZip(zw *zip.Writer, srcPath, zipName string) (*PackageFileInfo, error) {
	srcFile, err := os.Open(srcPath)
	if err != nil {
		return nil, err
	}
	defer srcFile.Close()

	w, err := zw.Create(zipName)
	if err != nil {
		return nil, err
	}

	hasher := sha256.New()
	mw := io.MultiWriter(w, hasher)

	bufPtr := copyBufPool.Get().(*[]byte)
	defer copyBufPool.Put(bufPtr)

	copied, err := io.CopyBuffer(mw, srcFile, *bufPtr)
	if err != nil {
		return nil, err
	}

	return &PackageFileInfo{
		Path:   zipName,
		Size:   copied,
		SHA256: hex.EncodeToString(hasher.Sum(nil)),
	}, nil
}

// CreateLANPackage writes a LAN Package ZIP to disk according to opts.
func CreateLANPackage(opts PackageOptions) (string, error) {
	outPath := opts.OutputPath
	if outPath == "" {
		ts := time.Now().Format("20060102_150405")
		safeName := SanitizeFilename(opts.Name)
		outPath = filepath.Join("backup", "lan_packages", fmt.Sprintf("CS2Backup_%s_%s.zip", safeName, ts))
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return "", fmt.Errorf("failed creating output directory: %w", err)
	}

	f, err := os.Create(outPath)
	if err != nil {
		return "", fmt.Errorf("failed creating zip package file: %w", err)
	}

	if _, err := StreamLANPackage(f, opts); err != nil {
		_ = f.Close()
		_ = os.Remove(outPath)
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("failed closing zip package file: %w", err)
	}

	return outPath, nil
}

// isZipSlip checks whether a zip file entry poses a Zip-Slip directory traversal risk.
func isZipSlip(entryName string) bool {
	clean := filepath.Clean(entryName)
	// Must not escape parent
	if strings.HasPrefix(clean, "..") || strings.Contains(clean, "/../") || strings.Contains(clean, "\\..\\") {
		return true
	}
	// Must not be absolute
	if filepath.IsAbs(clean) || strings.HasPrefix(entryName, "/") || strings.HasPrefix(entryName, "\\") {
		return true
	}
	// Must not contain Windows drive designator
	if len(clean) >= 2 && clean[1] == ':' {
		return true
	}
	return false
}

// ReadPackageMetadata reads only metadata.json from a LAN Package ZIP without hashing payload files.
func ReadPackageMetadata(zipPath string) (*PackageMetadata, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open zip file: %w", err)
	}
	defer r.Close()

	var metadataFile *zip.File
	for _, f := range r.File {
		if isZipSlip(f.Name) {
			return nil, fmt.Errorf("zip-slip path traversal attempt detected in entry: %s", f.Name)
		}
		if strings.HasSuffix(filepath.ToSlash(f.Name), "metadata.json") {
			metadataFile = f
		}
	}

	if metadataFile == nil {
		return nil, fmt.Errorf("missing metadata.json in LAN Package")
	}

	metaRc, err := metadataFile.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to read metadata.json: %w", err)
	}
	defer metaRc.Close()

	var metadata PackageMetadata
	if err := json.NewDecoder(metaRc).Decode(&metadata); err != nil {
		return nil, fmt.Errorf("failed to decode metadata.json: %w", err)
	}

	return &metadata, nil
}

// ValidatePackage inspects a LAN Package ZIP for Zip-Slip vulnerabilities and verifies all file checksums.
func ValidatePackage(zipPath string) (*PackageValidationResult, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open zip file: %w", err)
	}
	defer r.Close()

	var metadataFile *zip.File
	var restoreBatFile *zip.File
	fileMap := make(map[string]*zip.File)

	for _, f := range r.File {
		if isZipSlip(f.Name) {
			return nil, fmt.Errorf("zip-slip path traversal attempt detected in entry: %s", f.Name)
		}
		normName := filepath.ToSlash(f.Name)
		if !f.FileInfo().IsDir() && !strings.HasSuffix(normName, "/") {
			if _, exists := fileMap[normName]; exists {
				return nil, fmt.Errorf("duplicate zip entry detected: %s", f.Name)
			}
			fileMap[normName] = f
		}
		if normName == "metadata.json" || strings.HasSuffix(normName, "/metadata.json") {
			metadataFile = f
		}
		if normName == "restore.bat" || strings.HasSuffix(normName, "/restore.bat") {
			restoreBatFile = f
		}
	}

	if metadataFile == nil {
		return nil, fmt.Errorf("missing metadata.json in LAN Package")
	}

	// Read and parse metadata.json
	metaRc, err := metadataFile.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to read metadata.json: %w", err)
	}
	defer metaRc.Close()

	var metadata PackageMetadata
	if err := json.NewDecoder(metaRc).Decode(&metadata); err != nil {
		return nil, fmt.Errorf("failed to decode metadata.json: %w", err)
	}

	result := &PackageValidationResult{
		Valid:         true,
		AllValid:      true,
		HasRestoreBat: restoreBatFile != nil,
		Metadata:      metadata,
		Validation:    make([]FileValidationItem, 0, len(metadata.Files)),
	}

	// Determine prefix if metadata is under subfolder
	prefix := ""
	metaNorm := filepath.ToSlash(metadataFile.Name)
	if idx := strings.LastIndex(metaNorm, "metadata.json"); idx > 0 {
		prefix = metaNorm[:idx]
	}

	if len(metadata.Files) == 0 {
		result.AllValid = false
		result.Validation = append(result.Validation, FileValidationItem{
			Path:  "metadata.json",
			Valid: false,
			Error: "metadata.json lists no payload files",
		})
	}

	covered := make(map[string]bool, len(metadata.Files))

	for _, fi := range metadata.Files {
		fiPath := filepath.ToSlash(fi.Path)
		lookupKey := fiPath
		if prefix != "" && !strings.HasPrefix(lookupKey, prefix) {
			lookupKey = prefix + fiPath
		}
		matchedKey := lookupKey
		zf, found := fileMap[lookupKey]
		if !found {
			// Try without prefix
			matchedKey = fiPath
			zf, found = fileMap[fiPath]
		}

		if !found {
			result.AllValid = false
			result.Validation = append(result.Validation, FileValidationItem{
				Path:     fi.Path,
				Valid:    false,
				Expected: fi.SHA256,
				Error:    "file missing in zip",
			})
			continue
		}
		covered[matchedKey] = true

		rc, err := zf.Open()
		if err != nil {
			result.AllValid = false
			result.Validation = append(result.Validation, FileValidationItem{
				Path:     fi.Path,
				Valid:    false,
				Expected: fi.SHA256,
				Error:    err.Error(),
			})
			continue
		}

		hasher := sha256.New()
		_, _ = io.Copy(hasher, rc)
		rc.Close()

		actualHash := hex.EncodeToString(hasher.Sum(nil))
		valid := actualHash == fi.SHA256
		if !valid {
			result.AllValid = false
		}
		result.Validation = append(result.Validation, FileValidationItem{
			Path:     fi.Path,
			Valid:    valid,
			Expected: fi.SHA256,
			Actual:   actualHash,
		})
	}

	// Reject any non-directory ZIP payload entry omitted from metadata.Files so unlisted files
	// cannot bypass SHA-256 verification.
	metaEntry := prefix + "metadata.json"
	batEntry := prefix + "restore.bat"
	for _, f := range r.File {
		normName := filepath.ToSlash(f.Name)
		if f.FileInfo().IsDir() || strings.HasSuffix(normName, "/") {
			continue
		}
		if normName == metaEntry || normName == batEntry {
			continue
		}
		if !covered[normName] {
			result.AllValid = false
			result.Validation = append(result.Validation, FileValidationItem{
				Path:  normName,
				Valid: false,
				Error: "unlisted file in zip (missing from metadata.json)",
			})
		}
	}

	return result, nil
}

// UnpackValidatedPackage validates a LAN/portable ZIP package (Zip-Slip, metadata.json, and SHA-256),
// then unpacks it into a collision-safe <backupPath>/userdata_backup/remote_<timestamp> directory
// and writes remote_info.json. Invalid or tampered archives are rejected before creating destDir.
func UnpackValidatedPackage(zipPath, backupPath, sourceLabel string) (*DownloadedBackupResult, error) {
	valResult, err := ValidatePackage(zipPath)
	if err != nil {
		return nil, err
	}
	if valResult == nil || !valResult.Valid || !valResult.AllValid {
		var failed []string
		if valResult != nil {
			for _, item := range valResult.Validation {
				if !item.Valid {
					if item.Error != "" {
						failed = append(failed, fmt.Sprintf("%s (%s)", item.Path, item.Error))
					} else {
						failed = append(failed, item.Path)
					}
				}
			}
		}
		if len(failed) == 0 {
			return nil, fmt.Errorf("LAN package integrity check failed")
		}
		return nil, fmt.Errorf("LAN package SHA-256 verification failed: %s", strings.Join(failed, ", "))
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("invalid zip archive: %w", err)
	}
	defer zr.Close()

	if backupPath == "" {
		backupPath = "backup"
	}
	userdataBackupRoot := filepath.Join(backupPath, "userdata_backup")
	if err := os.MkdirAll(userdataBackupRoot, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create userdata_backup directory %s: %w", userdataBackupRoot, err)
	}

	now := time.Now()
	baseID := fmt.Sprintf("remote_%s", now.Format("20060102_150405"))
	accountID := baseID
	destDir := filepath.Join(userdataBackupRoot, accountID)
	for suffix := 1; ; suffix++ {
		mkdirErr := os.Mkdir(destDir, 0o755)
		if mkdirErr == nil {
			break
		}
		if !os.IsExist(mkdirErr) {
			return nil, fmt.Errorf("failed to create unpacked directory %s: %w", destDir, mkdirErr)
		}
		accountID = fmt.Sprintf("%s_%d", baseID, suffix)
		destDir = filepath.Join(userdataBackupRoot, accountID)
	}

	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			_ = os.RemoveAll(destDir)
		}
	}()

	totalFiles := 0
	var totalBytes int64
	cleanDest := filepath.Clean(destDir)

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}

		norm := filepath.ToSlash(f.Name)
		var targetRelPath string
		if strings.HasPrefix(norm, "730/") {
			targetRelPath = norm
		} else if strings.HasPrefix(norm, "cfg/") {
			targetRelPath = norm
		} else if idx := strings.Index(norm, "/730/"); idx >= 0 {
			targetRelPath = norm[idx+1:]
		} else if idx := strings.Index(norm, "/cfg/"); idx >= 0 {
			targetRelPath = norm[idx+1:]
		} else if strings.HasSuffix(norm, "metadata.json") {
			targetRelPath = "metadata.json"
		} else if strings.HasSuffix(norm, "restore.bat") {
			targetRelPath = "restore.bat"
		} else if strings.HasSuffix(norm, "launch_options.txt") {
			targetRelPath = "launch_options.txt"
		} else {
			targetRelPath = norm
		}

		if isZipSlip(targetRelPath) {
			return nil, fmt.Errorf("zip-slip path traversal attempt detected in entry: %s", f.Name)
		}

		targetFullPath := filepath.Join(cleanDest, filepath.FromSlash(targetRelPath))
		relCheck, relErr := filepath.Rel(cleanDest, targetFullPath)
		if relErr != nil || strings.HasPrefix(relCheck, "..") {
			return nil, fmt.Errorf("zip-slip path escape detected in entry: %s", f.Name)
		}

		if err := os.MkdirAll(filepath.Dir(targetFullPath), 0o755); err != nil {
			return nil, fmt.Errorf("failed creating subfolder: %w", err)
		}

		if err := extractZipEntry(f, targetFullPath); err != nil {
			return nil, fmt.Errorf("failed extracting entry %s: %w", f.Name, err)
		}

		totalFiles++
		totalBytes += f.FileInfo().Size()
	}

	trimmedLabel := strings.TrimSpace(sourceLabel)
	metaName := strings.TrimSpace(valResult.Metadata.Name)
	infoType := "remote"
	var sourceName string

	if trimmedLabel == "本地导入" {
		infoType = "portable"
		if metaName != "" {
			sourceName = "本地导入 · " + metaName
		} else {
			sourceName = "本地导入"
		}
	} else {
		sourceName = trimmedLabel
		if metaName != "" {
			sourceName = metaName
		}
		if sourceName == "" {
			sourceName = filepath.Base(zipPath)
		}
	}

	downloadTimeStr := now.Format("2006-01-02 15:04:05")
	info := RemoteInfoMetadata{
		AccountID:             accountID,
		Username:              "来自其它设备的备份",
		SourceName:            sourceName,
		DownloadTime:          downloadTimeStr,
		Type:                  infoType,
		LaunchOptions:         steam.SanitizeLaunchOptions(valResult.Metadata.LaunchOptions),
		LaunchOptionsCaptured: valResult.Metadata.LaunchOptionsCaptured,
	}

	infoBytes, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed marshalling remote_info.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(destDir, "remote_info.json"), infoBytes, 0o644); err != nil {
		return nil, fmt.Errorf("failed writing remote_info.json: %w", err)
	}

	cleanupOnErr = false
	return &DownloadedBackupResult{
		AccountID:    accountID,
		DestDir:      destDir,
		TotalFiles:   totalFiles,
		TotalBytes:   totalBytes,
		SourceName:   sourceName,
		DownloadTime: downloadTimeStr,
	}, nil
}

func extractZipEntry(zf *zip.File, destPath string) error {
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	bufPtr := copyBufPool.Get().(*[]byte)
	defer copyBufPool.Put(bufPtr)

	_, err = io.CopyBuffer(out, rc, *bufPtr)
	return err
}
