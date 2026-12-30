package backup

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// MaxGameCFGScanDepth 限制 game/csgo/cfg 的递归子目录深度（与 vcfg.MaxExecDepth = 3 对齐）。
// 深度 0 为根目录文件，深度 3 为三级子目录文件（如 a/b/c/deep.cfg），深度 4 及以上跳过。
const MaxGameCFGScanDepth = 3

// Game CFG 文件来源分类。
// 分类直接决定前端展示与「仅备份自定义」的取舍，因此放在后端统一判定，
// 避免前端再维护一份易过期的硬编码清单。
const (
	CFGSourceValve    = "valve"    // Valve 随游戏下发的官方配置
	CFGSourcePWA      = "pwa"      // 完美世界竞技平台（PWA）生成
	CFGSource5E       = "fivee"    // 5E 对战平台（5EPlay）注入
	CFGSourcePlatform = "platform" // 其他第三方对战平台生成（FACEIT 等，当前无已知前缀）
	CFGSourcePlayer   = "player"   // 玩家自己编写 / 导入
)

// GameCFGFile 描述 game/csgo/cfg 目录下的单个文件。
type GameCFGFile struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	Ext      string `json:"ext"`
	Source   string `json:"source"`
	ReadOnly bool   `json:"read_only"`
}

// valveGameCFGExact 列出 Valve 官方下发、但不带通用前缀的固定文件名。
var valveGameCFGExact = map[string]bool{
	"boot.vcfg":                    true,
	"server.cfg":                   true,
	"server_default.cfg":           true,
	"perftest.cfg":                 true,
	"machine_convars_default.vcfg": true,
	"user_keys_default.vcfg":       true,
	"user_keys_dev_default.vcfg":   true,
}

// fiveeGameCFGPrefixes 5E 对战平台（5EPlay）注入的别名脚本与集成配置。
// 早期版本把 f5e 归到「其他第三方平台」，导致 5E 的污染文件与真正的自定义脚本难以区分，
// 现已单列一档；判定顺序上 5E 先于 platform。
var fiveeGameCFGPrefixes = []string{
	"f5e", // 5E 注入的别名脚本（f5eautoexec.cfg / f5enostickjump.cfg）
	"5e",
	"gamestate_integration_5e",
}

// platformGameCFGPrefixes 其他第三方对战平台的前缀。
// 目前没有已知会往 game/csgo/cfg 写文件的平台（完美走 pwaGameCFGPrefixes，5E 走 fiveeGameCFGPrefixes）。
// 保留「第三方平台」这一档是为了让概念有落点，出现新平台时往这里追加前缀即可。
var platformGameCFGPrefixes = []string{}

// pwaGameCFGPrefixes 完美世界竞技平台（Perfect World Arena）的文件前缀。
var pwaGameCFGPrefixes = []string{
	"pwa_",
	"pwa.",
	"gamestate_integration_pwa",
}

// ClassifyGameCFG 根据文件名判断该配置来自哪里。
// 接受纯文件名或任意 POSIX/Windows 相对路径，统一按文件基名归类（ADR-0011 修订 2026-12-30）。
func ClassifyGameCFG(filename string) string {
	normalized := strings.ReplaceAll(filename, `\`, "/")
	lower := strings.ToLower(path.Base(normalized))

	for _, p := range pwaGameCFGPrefixes {
		if strings.HasPrefix(lower, p) {
			return CFGSourcePWA
		}
	}

	for _, p := range fiveeGameCFGPrefixes {
		if strings.HasPrefix(lower, p) {
			return CFGSource5E
		}
	}

	for _, p := range platformGameCFGPrefixes {
		if strings.HasPrefix(lower, p) {
			return CFGSourcePlatform
		}
	}

	if valveGameCFGExact[lower] {
		return CFGSourceValve
	}

	// 历史清单兜底：旧版本记录过但未覆盖在固定表里的 Valve 文件
	if DefaultGameCFGs[lower] {
		return CFGSourceValve
	}

	// Valve 官方模式脚本统一以 gamemode_ 开头
	if strings.HasPrefix(lower, "gamemode_") && strings.HasSuffix(lower, ".cfg") {
		return CFGSourceValve
	}

	// 引擎生成的 *_default 模板
	if strings.HasSuffix(lower, "_default.vcfg") || strings.HasSuffix(lower, "_default.cfg") {
		return CFGSourceValve
	}

	return CFGSourcePlayer
}

// ListUserCFGFiles 扫描某个账号的 userdata/<accountID>/730/local/cfg，
// 用于「配置文件编辑器」让用户直接从真实文件里选，而不是手输文件名。
func (s *Service) ListUserCFGFiles(accountID string) ([]GameCFGFile, error) {
	if accountID == "" {
		return nil, fmt.Errorf("账号 ID 为空")
	}

	sp := s.effectiveSteamPath()

	if sp == "" {
		return nil, fmt.Errorf("steam installation path is not set")
	}

	dir := filepath.Join(sp, "userdata", accountID, "730", "local", "cfg")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("账号 [%s] 的配置目录不存在: %s", accountID, dir)
		}
		return nil, fmt.Errorf("读取账号配置目录失败: %w", err)
	}

	files := make([]GameCFGFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if !AllowedSelectedCFGExts[ext] {
			// 过滤掉 cs2_user_keys_0_slot0.vcfg_lastclouded 之类的云同步副本
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, GameCFGFile{
			Name:     name,
			Size:     info.Size(),
			Modified: info.ModTime().Format(time.RFC3339),
			Ext:      ext,
			Source:   CFGSourcePlayer,
			ReadOnly: info.Mode().Perm()&0200 == 0,
		})
	}

	sort.SliceStable(files, func(i, j int) bool {
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})

	return files, nil
}

// walkGameCFGDir 递归遍历 game/csgo/cfg 下最多 maxDepth 层的合法配置文件（.cfg/.vcfg/.txt），
// 跳过符号链接/重解析点与 `.` 开头的隐藏目录，并向回调传递规范化的 POSIX 相对路径。
func walkGameCFGDir(cfgDir string, maxDepth int, fn func(relSlash, absPath string, info os.FileInfo) error) error {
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
			if !AllowedSelectedCFGExts[ext] {
				continue
			}

			if err := fn(relSlash, entryPath, info); err != nil {
				return err
			}
		}

		return nil
	}

	return walk(cfgDir, "", 0)
}

// ListGameCFGFiles 递归扫描 game/csgo/cfg 目录（最多 3 层子目录），返回全部可备份的配置文件。
// 文件名统一为 POSIX 相对路径（如 mycfg/nades.cfg），结果按「来源优先级 + 路径」排序。
func (s *Service) ListGameCFGFiles() ([]GameCFGFile, error) {
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}

	order := map[string]int{
		CFGSourcePlayer:   0,
		CFGSourcePWA:      1,
		CFGSource5E:       2,
		CFGSourcePlatform: 3,
		CFGSourceValve:    4,
	}

	files := make([]GameCFGFile, 0)
	err = walkGameCFGDir(cfgDir, MaxGameCFGScanDepth, func(relSlash, _ string, info os.FileInfo) error {
		ext := strings.ToLower(path.Ext(relSlash))
		files = append(files, GameCFGFile{
			Name:     relSlash,
			Size:     info.Size(),
			Modified: info.ModTime().Format(time.RFC3339),
			Ext:      ext,
			Source:   ClassifyGameCFG(relSlash),
			ReadOnly: info.Mode().Perm()&0200 == 0,
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("读取 CS2 cfg 目录失败: %w", err)
	}

	sort.SliceStable(files, func(i, j int) bool {
		oi, oj := order[files[i].Source], order[files[j].Source]
		if oi != oj {
			return oi < oj
		}
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})

	return files, nil
}

// verifyNoSymlinkEscape ensures no existing path segment strictly inside absBase is a
// symbolic link or reparse point, and that the deepest existing ancestor resolves within absBase.
func verifyNoSymlinkEscape(absBase, absTarget string) error {
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("path escapes base directory: %s", absTarget)
	}

	parts := strings.Split(filepath.ToSlash(rel), "/")
	cur := absBase
	deepestExisting := absBase
	for _, seg := range parts {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return fmt.Errorf("path traversal rejected: %s", absTarget)
		}
		cur = filepath.Join(cur, seg)
		fi, lstatErr := os.Lstat(cur)
		if lstatErr != nil {
			if os.IsNotExist(lstatErr) {
				break
			}
			return fmt.Errorf("failed to inspect path component %s: %w", seg, lstatErr)
		}
		if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fmt.Errorf("symlink or reparse point rejected: %s", filepath.ToSlash(rel))
		}
		deepestExisting = cur
	}

	if realBase, err := filepath.EvalSymlinks(absBase); err == nil {
		if realDeepest, err := filepath.EvalSymlinks(deepestExisting); err == nil {
			realRel, relErr := filepath.Rel(realBase, realDeepest)
			if relErr != nil || realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) || filepath.IsAbs(realRel) {
				return fmt.Errorf("resolved path escapes base directory: %s", filepath.ToSlash(rel))
			}
		}
	}

	return nil
}

// resolveSelectedGameCFGPath resolves a user-selected CFG path (either a POSIX/OS relative path
// under cfgDir or an absolute path inside cfgDir), rejecting traversal, external paths,
// drive-relative paths, NUL bytes, and symlinks/reparse points fail-closed.
func resolveSelectedGameCFGPath(cfgDir, raw string) (absTarget, relSlash string, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", fmt.Errorf("selected cfg path cannot be empty")
	}
	if strings.ContainsRune(trimmed, 0) {
		return "", "", fmt.Errorf("selected cfg path contains invalid null byte")
	}

	absBase, err := filepath.Abs(cfgDir)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve game cfg root: %w", err)
	}

	// Reject Windows drive-relative paths such as "C:secret.cfg".
	if len(trimmed) >= 2 && trimmed[1] == ':' && !filepath.IsAbs(trimmed) {
		return "", "", fmt.Errorf("selected cfg path must not be drive-relative: %s", raw)
	}

	// Reject rooted non-absolute paths (e.g. "/etc/passwd" or "\\windows\\win.ini" on Windows).
	if (strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`)) && !filepath.IsAbs(trimmed) {
		return "", "", fmt.Errorf("selected cfg path outside game cfg directory: %s", raw)
	}

	var candidate string
	if filepath.IsAbs(trimmed) {
		candidate = filepath.Clean(trimmed)
	} else {
		normSlash := strings.ReplaceAll(trimmed, `\`, "/")
		for _, seg := range strings.Split(normSlash, "/") {
			if seg == ".." {
				return "", "", fmt.Errorf("path traversal rejected: %s", raw)
			}
		}
		cleanRel := filepath.Clean(filepath.FromSlash(normSlash))
		if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
			return "", "", fmt.Errorf("path traversal rejected: %s", raw)
		}
		candidate = filepath.Join(absBase, cleanRel)
	}

	absTarget, err = filepath.Abs(candidate)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve selected cfg path %s: %w", raw, err)
	}

	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", "", fmt.Errorf("selected cfg path outside game cfg directory: %s", raw)
	}

	if err := verifyNoSymlinkEscape(absBase, absTarget); err != nil {
		return "", "", err
	}

	return absTarget, filepath.ToSlash(rel), nil
}
