package backup

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
)

// resolveConfigFilePath validates accountID and relPath against path traversal attacks
// and returns the sanitized absolute file path within either CS2 game cfg or Steam userdata cfg.
func (s *Service) resolveConfigFilePath(accountID, relPath string) (string, error) {
	if strings.TrimSpace(accountID) == "" {
		return "", errors.New("accountID cannot be empty")
	}
	if strings.TrimSpace(relPath) == "" {
		return "", errors.New("relPath cannot be empty")
	}

	// 1. Strict relPath validation
	if strings.ContainsRune(relPath, 0) {
		return "", errors.New("relPath contains invalid null byte")
	}
	// Check for leading slashes or Windows drive specifier
	if filepath.IsAbs(relPath) || strings.HasPrefix(relPath, "/") || strings.HasPrefix(relPath, "\\") {
		return "", fmt.Errorf("relPath must be a relative path: %s", relPath)
	}
	if len(relPath) >= 2 && relPath[1] == ':' {
		return "", fmt.Errorf("relPath must not contain a drive letter: %s", relPath)
	}

	cleanRel := filepath.Clean(relPath)
	if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) || strings.HasPrefix(cleanRel, "../") || strings.HasPrefix(cleanRel, `..\`) {
		return "", fmt.Errorf("path traversal rejected: %s", relPath)
	}

	// 2. Base directory resolution and accountID validation
	var baseDir string
	if accountID == "game_cfg" {
		cfgDir, err := s.GetCS2CFGPath()
		if err != nil {
			return "", fmt.Errorf("failed to locate CS2 game cfg path: %w", err)
		}
		if cfgDir == "" {
			return "", errors.New("CS2 game cfg path is not set")
		}
		baseDir = cfgDir
	} else {
		// Strict accountID validation
		cleanAccountID := filepath.Clean(accountID)
		if cleanAccountID != accountID || strings.ContainsAny(accountID, `/\:..`) {
			return "", fmt.Errorf("invalid accountID: %s", accountID)
		}

		sp := s.effectiveSteamPath()
		if sp == "" {
			return "", errors.New("steam installation path is not set")
		}

		baseDir = filepath.Join(sp, "userdata", cleanAccountID, "730", "local", "cfg")
	}

	// 3. Ensure target is strictly inside baseDir
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", fmt.Errorf("failed to get absolute base path: %w", err)
	}
	targetPath := filepath.Join(absBase, cleanRel)
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return "", fmt.Errorf("failed to get absolute target path: %w", err)
	}

	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || strings.HasPrefix(rel, "..") || rel == "." {
		return "", fmt.Errorf("resolved path outside allowed configuration directory: %s", relPath)
	}

	if err := verifyNoSymlinkEscape(absBase, absTarget); err != nil {
		return "", err
	}

	return absTarget, nil
}

// ReadConfigFile safely reads a configuration text file targeting either
// userdata/<accountID>/730/local/cfg/<relPath> or game/csgo/cfg/<relPath> (when accountID == "game_cfg").
func (s *Service) ReadConfigFile(accountID, relPath string) (string, error) {
	targetPath, err := s.resolveConfigFilePath(accountID, relPath)
	if err != nil {
		return "", err
	}

	fi, err := os.Stat(targetPath)
	if err != nil {
		return "", fmt.Errorf("failed to read config file %s: %w", relPath, err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("target path is a directory: %s", relPath)
	}

	data, err := os.ReadFile(targetPath)
	if err != nil {
		return "", fmt.Errorf("failed to read file contents: %w", err)
	}

	return string(data), nil
}

// GetConfigFileReadOnly reports whether the target configuration file has the read-only attribute set.
func (s *Service) GetConfigFileReadOnly(accountID, relPath string) (bool, error) {
	targetPath, err := s.resolveConfigFilePath(accountID, relPath)
	if err != nil {
		return false, err
	}

	fi, err := os.Stat(targetPath)
	if err != nil {
		return false, fmt.Errorf("failed to stat config file %s: %w", relPath, err)
	}
	if fi.IsDir() {
		return false, fmt.Errorf("target path is a directory: %s", relPath)
	}

	return atomicfile.IsReadOnly(targetPath)
}

// SaveConfigFileText safely writes content with 0644 permissions to either
// userdata/<accountID>/730/local/cfg/<relPath> or game/csgo/cfg/<relPath> (when accountID == "game_cfg").
func (s *Service) SaveConfigFileText(accountID, relPath, content string) error {
	return s.SaveConfigFileTextWithOptions(accountID, relPath, content, false)
}

// SaveConfigFileTextWithOptions safely writes content and optionally restores the read-only attribute afterward.
func (s *Service) SaveConfigFileTextWithOptions(accountID, relPath, content string, restoreReadOnly bool) error {
	_, err := s.SaveConfigFileTextWithReportAndOptions(accountID, relPath, content, restoreReadOnly)
	return err
}

// SaveConfigFileTextWithReport saves config text and returns exact command/key-value/line changes.
func (s *Service) SaveConfigFileTextWithReport(accountID, relPath, content string) ([]logger.LogChange, error) {
	return s.SaveConfigFileTextWithReportAndOptions(accountID, relPath, content, false)
}

// SaveConfigFileTextWithReportAndOptions saves config text, optionally restores read-only locking,
// and returns exact command/key-value/line changes.
func (s *Service) SaveConfigFileTextWithReportAndOptions(accountID, relPath, content string, restoreReadOnly bool) ([]logger.LogChange, error) {
	targetPath, err := s.resolveConfigFilePath(accountID, relPath)
	if err != nil {
		return nil, err
	}

	var oldBytes []byte
	if skip, exists, statErr := checkDiffGuardrail(targetPath); statErr == nil && exists && skip == "" {
		if data, readErr := os.ReadFile(targetPath); readErr == nil {
			oldBytes = data
		}
	}

	// 建目录、解只读、临时文件 + rename 都在 atomicfile 里。
	// cfg 是游戏加载时才读的内容，写一半崩掉会让游戏读到半截配置，
	// 所以优先原子写；目标被占用时它会自动退回原地覆盖。
	if _, err := atomicfile.Write(targetPath, []byte(content), atomicfile.Options{}); err != nil {
		return nil, fmt.Errorf("failed to write config file %s: %w", relPath, err)
	}

	if restoreReadOnly {
		if err := atomicfile.SetReadOnly(targetPath, true); err != nil {
			return nil, fmt.Errorf("failed to restore read-only attribute for %s: %w", relPath, err)
		}
	}

	normRel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(strings.ReplaceAll(relPath, `\`, "/"))))
	return diffConfigFileSave(normRel, oldBytes, []byte(content)), nil
}

// windowsReservedNames 是 Windows 不允许用作文件名的设备名。
// 带后缀也不行（`CON.cfg` 一样建不出来），所以校验时比较的是去掉后缀的主名。
var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// 文件名里不允许出现的字符：路径分隔符、Windows 保留字符、控制字符。
const illegalNameChars = `/\:*?"<>|`

// NormalizeNewCFGName 校验并规范化用户输入的新建文件名，返回最终的文件名。
//
// 抽成纯函数是为了能把 Windows 那一堆边角情况测干净——这些规则一旦漏掉，
// 表现是「点了新建没反应」或者「建出来的名字被系统悄悄截掉」，很难排查。
//
// 规则：
//   - 必须是非空；
//   - 不许含路径分隔符或 Windows 保留字符（别让人跳出 cfg 目录）；
//   - 不许是 Windows 设备名（CON / NUL / COM1 …），带后缀也不行；
//   - 不许以点或空格结尾（Windows 会静默截掉，导致名字和用户想的不一样）；
//   - 只接受 .cfg，没写后缀就自动补上，写了别的后缀直接报错（避免
//     `practice.txt.cfg` 这种莫名其妙的结果）。
func NormalizeNewCFGName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", errors.New("文件名不能为空")
	}
	if len(name) > 100 {
		return "", errors.New("文件名太长（最多 100 个字符）")
	}
	if strings.ContainsAny(name, illegalNameChars) {
		return "", fmt.Errorf("文件名不能包含这些字符：%s", illegalNameChars)
	}
	for _, r := range name {
		if r < 32 {
			return "", errors.New("文件名不能包含控制字符")
		}
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return "", errors.New("文件名不能以点或空格结尾")
	}

	// 后缀：有就只认 .cfg，没有就补上
	ext := strings.ToLower(filepath.Ext(name))
	base := name
	if ext != "" {
		if ext != ".cfg" {
			return "", fmt.Errorf("只支持 .cfg 文件，不支持 %s", ext)
		}
		base = name[:len(name)-len(ext)]
	}
	if strings.TrimSpace(base) == "" {
		return "", errors.New("文件名不能只有后缀")
	}
	if windowsReservedNames[strings.ToUpper(base)] {
		return "", fmt.Errorf("%s 是 Windows 保留名，不能用作文件名", base)
	}

	return base + ".cfg", nil
}

// CreateConfigFile 在指定配置目录下新建一个空的 .cfg 文件，返回最终文件名。
//
// 与 SaveConfigFileText 的关键区别：**这个只能新建，绝不覆盖**。
// 保存是覆盖写，如果新建也走那条路，用户输入一个已存在的名字（最典型是
// autoexec）就会把原配置清空——整个工具的前提就是不丢配置。
//
// accountID 传 "game_cfg" 时落在 game/csgo/cfg，否则落在该账号的 userdata cfg 目录。
func (s *Service) CreateConfigFile(accountID, rawName string) (string, error) {
	name, err := NormalizeNewCFGName(rawName)
	if err != nil {
		return "", err
	}

	targetPath, err := s.resolveConfigFilePath(accountID, name)
	if err != nil {
		return "", err
	}

	// 先按目录里现有的名字比一遍（忽略大小写）：Windows 文件系统不区分大小写，
	// `Autoexec.cfg` 和 `autoexec.cfg` 是同一个文件，直接报错比让 O_EXCL 抛
	// 一个系统错误更好懂。
	if entries, err := os.ReadDir(filepath.Dir(targetPath)); err == nil {
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), name) {
				return "", fmt.Errorf("%s 已存在，换个名字", entry.Name())
			}
		}
	}

	// O_EXCL 是真正的兜底：上面那轮扫描和这里之间理论上有竞态。
	f, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		if os.IsExist(err) {
			return "", fmt.Errorf("%s 已存在，换个名字", name)
		}
		return "", fmt.Errorf("新建配置文件失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("新建配置文件失败: %w", err)
	}

	return name, nil
}

// PracticeCFGTemplate is a curated, battle-tested CS2 offline grenade/map practice config.
const PracticeCFGTemplate = `// CS2 离线跑图 / 道具练习配置（由 CS2 配置备份工具生成）
// 进本地自定义地图后，在控制台输入：exec practice
sv_cheats 1
bot_kick
mp_limitteams 0
mp_autoteambalance 0
mp_roundtime 60
mp_roundtime_defuse 60
mp_roundtime_hostage 60
mp_freezetime 0
mp_buytime 9999
mp_buy_anywhere 1
mp_maxmoney 60000
mp_startmoney 60000
mp_warmup_end
sv_infinite_ammo 2
ammo_grenade_limit_total 5
sv_grenade_trajectory_prac_pipreview 1
sv_grenade_trajectory_prac_trailtime 8
sv_showimpacts 1
sv_showimpacts_time 6
sv_regeneration_force_on 1
mp_restartgame 1

// 常用跑图快捷命令参考（可按需取消注释并改键）：
// bind "v" "noclip"
// bind "n" "sv_rethrow_last_grenade"
// bind "k" "ent_fire smokegrenade_projectile kill; stopsound"
echo "practice.cfg loaded! 跑图练习模式已开启"
`

func isProtectedConfigFile(accountID, relPath string) (bool, string) {
	norm := strings.ReplaceAll(strings.TrimSpace(relPath), `\`, "/")
	base := strings.ToLower(path.Base(norm))
	if accountID == "game_cfg" {
		if ClassifyGameCFG(norm) == CFGSourceValve {
			return true, "游戏官方内置配置文件不允许删除或重命名"
		}
		if !strings.HasSuffix(base, ".cfg") {
			return true, "仅支持删除或重命名自定义 .cfg 配置文件"
		}
		return false, ""
	}
	// Userdata scope: protect engine .vcfg and video settings; only custom .cfg files may be deleted/renamed.
	if strings.HasSuffix(base, ".vcfg") || base == "cs2_video.txt" || base == "video.txt" || base == "config.cfg" {
		return true, "账号核心游戏配置不允许删除或重命名，仅支持自定义 .cfg 文件"
	}
	if !strings.HasSuffix(base, ".cfg") {
		return true, "仅支持删除或重命名自定义 .cfg 配置文件"
	}
	return false, ""
}

// CreatePracticeCFG creates a new practice.cfg populated with CS2 offline practice commands.
// Refuses to overwrite an existing practice.cfg.
func (s *Service) CreatePracticeCFG(accountID string) (string, error) {
	name, err := s.CreateConfigFile(accountID, "practice.cfg")
	if err != nil {
		return "", err
	}
	targetPath, err := s.resolveConfigFilePath(accountID, name)
	if err != nil {
		return "", err
	}
	if _, err := atomicfile.Write(targetPath, []byte(PracticeCFGTemplate), atomicfile.Options{Mode: 0o644}); err != nil {
		_ = os.Remove(targetPath)
		return "", fmt.Errorf("写入跑图模板失败: %w", err)
	}
	return name, nil
}

// DeleteConfigFile safely backs up and deletes a custom .cfg file (never official or core .vcfg files).
// Returns the backup file path saved inside <backupPath>/deleted_cfg/.
func (s *Service) DeleteConfigFile(accountID, relPath string) (string, error) {
	if protected, reason := isProtectedConfigFile(accountID, relPath); protected {
		return "", errors.New(reason)
	}
	targetPath, err := s.resolveConfigFilePath(accountID, relPath)
	if err != nil {
		return "", err
	}
	fi, err := atomicfile.LstatNoSymlink(targetPath)
	if err != nil {
		return "", fmt.Errorf("检查待删除配置文件 %s 失败: %w", relPath, err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("不能删除目录: %s", relPath)
	}

	raw, err := os.ReadFile(targetPath)
	if err != nil {
		return "", fmt.Errorf("删除前读取备份内容失败: %w", err)
	}

	ts := time.Now().Format("20060102_150405")
	safeRel := strings.NewReplacer("/", "_", `\`, "_", ":", "_").Replace(strings.TrimSpace(relPath))
	backupRoot := s.GetBackupPath()
	backupDir := filepath.Join(backupRoot, "deleted_cfg")
	backupPath := filepath.Join(backupDir, fmt.Sprintf("%s_%s_%s.bak", accountID, ts, safeRel))
	if _, err := atomicfile.Write(backupPath, raw, atomicfile.Options{Mode: 0o644}); err != nil {
		return "", fmt.Errorf("删除前保存留底备份失败: %w", err)
	}

	_ = atomicfile.SetReadOnly(targetPath, false)
	if err := os.Remove(targetPath); err != nil {
		return "", fmt.Errorf("删除配置文件失败: %w", err)
	}
	return backupPath, nil
}

// RenameConfigFile renames a custom .cfg file within its same directory (never official or core .vcfg files).
// Returns the updated POSIX-style relative path.
func (s *Service) RenameConfigFile(accountID, oldRelPath, newName string) (string, error) {
	if protected, reason := isProtectedConfigFile(accountID, oldRelPath); protected {
		return "", errors.New(reason)
	}
	oldTarget, err := s.resolveConfigFilePath(accountID, oldRelPath)
	if err != nil {
		return "", err
	}
	fi, err := atomicfile.LstatNoSymlink(oldTarget)
	if err != nil {
		return "", fmt.Errorf("检查原配置文件 %s 失败: %w", oldRelPath, err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("不能重命名目录: %s", oldRelPath)
	}

	cleanNewBase, err := NormalizeNewCFGName(newName)
	if err != nil {
		return "", err
	}

	normOld := strings.ReplaceAll(strings.TrimSpace(oldRelPath), `\`, "/")
	oldDir := path.Dir(normOld)
	newRel := cleanNewBase
	if oldDir != "." && oldDir != "" {
		newRel = path.Join(oldDir, cleanNewBase)
	}
	if protected, reason := isProtectedConfigFile(accountID, newRel); protected {
		return "", errors.New(reason)
	}

	newTarget, err := s.resolveConfigFilePath(accountID, newRel)
	if err != nil {
		return "", err
	}

	oldBase := filepath.Base(oldTarget)
	if oldBase == cleanNewBase {
		return newRel, nil
	}

	// Refuse colliding with any other file (case-insensitive on Windows).
	if !strings.EqualFold(oldBase, cleanNewBase) {
		if entries, err := os.ReadDir(filepath.Dir(newTarget)); err == nil {
			for _, ent := range entries {
				if strings.EqualFold(ent.Name(), cleanNewBase) {
					return "", fmt.Errorf("%s 已存在，请换一个文件名", ent.Name())
				}
			}
		}
	}

	wasRO, _ := atomicfile.IsReadOnly(oldTarget)
	if wasRO {
		_ = atomicfile.SetReadOnly(oldTarget, false)
	}
	if err := os.Rename(oldTarget, newTarget); err != nil {
		if wasRO {
			_ = atomicfile.SetReadOnly(oldTarget, true)
		}
		return "", fmt.Errorf("重命名配置文件失败: %w", err)
	}
	if wasRO {
		_ = atomicfile.SetReadOnly(newTarget, true)
	}
	return newRel, nil
}
