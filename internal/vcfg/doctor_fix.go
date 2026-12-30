package vcfg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
)

// Supported mechanical Config Doctor fix kinds (invoked only after explicit user confirmation).
const (
	DoctorFixDoubleExt        = "double_ext_cfg"
	DoctorFixUTF8BOM          = "utf8_bom"
	DoctorFixMissingAutoexec  = "missing_autoexec_launch"
	DoctorFixDeprecatedLaunch = "deprecated_launch_flags"
)

// DoctorFixReport summarizes the result of a confirmed one-click Config Doctor fix.
type DoctorFixReport struct {
	FixKind     string             `json:"fix_kind"`
	Summary     string             `json:"summary"`
	FixedItems  []string           `json:"fixed_items"`
	BackupPaths []string           `json:"backup_paths"`
	Changes     []logger.LogChange `json:"changes"`
}

func resolveSafeRelativeCFGPath(cfgDir, relPath string) (string, string, error) {
	resolvedDir := ResolveGameCFGDir(cfgDir)
	if resolvedDir == "" {
		return "", "", errors.New("未找到 CS2 配置目录（game/csgo/cfg）")
	}
	cleanRel := filepath.Clean(filepath.FromSlash(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, "/")))
	if cleanRel == "" || cleanRel == "." || cleanRel == ".." ||
		filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("无效的配置文件路径: %s", relPath)
	}
	absBase, err := filepath.Abs(resolvedDir)
	if err != nil {
		return "", "", err
	}
	absTarget, err := filepath.Abs(filepath.Join(absBase, cleanRel))
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", "", fmt.Errorf("配置文件路径越界: %s", relPath)
	}
	// Reject symlinks along every segment from absBase down to absTarget (inclusive).
	relParts := strings.Split(filepath.ToSlash(rel), "/")
	cur := absBase
	for _, part := range relParts {
		cur = filepath.Join(cur, part)
		if _, lerr := atomicfile.LstatNoSymlink(cur); lerr != nil {
			if errors.Is(lerr, os.ErrNotExist) {
				break
			}
			return "", "", fmt.Errorf("拒绝修改符号链接路径 %s: %w", relPath, lerr)
		}
	}
	return absTarget, filepath.ToSlash(rel), nil
}

// FixDoubleExtensionCFG renames one or more *.cfg.txt files under game/csgo/cfg to *.cfg.
// Creates a timestamped .bak backup before mutating and refuses to overwrite an existing .cfg file.
func FixDoubleExtensionCFG(gameCFGDir string, targets []string) (*DoctorFixReport, error) {
	cfgDir := ResolveGameCFGDir(gameCFGDir)
	if cfgDir == "" {
		return nil, errors.New("未找到 CS2 配置目录（game/csgo/cfg），请先在设置中指定路径")
	}

	candidates := make([]string, 0)
	if len(targets) > 0 {
		for _, t := range targets {
			if s := strings.TrimSpace(t); s != "" {
				candidates = append(candidates, s)
			}
		}
	} else {
		entries, err := os.ReadDir(cfgDir)
		if err != nil {
			return nil, fmt.Errorf("读取配置目录失败: %w", err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".cfg.txt") {
				candidates = append(candidates, entry.Name())
			}
		}
	}
	sort.Strings(candidates)

	report := &DoctorFixReport{
		FixKind:     DoctorFixDoubleExt,
		FixedItems:  []string{},
		BackupPaths: []string{},
		Changes:     []logger.LogChange{},
	}

	if len(candidates) == 0 {
		report.Summary = "未发现需要修复的 .cfg.txt 双后缀文件"
		return report, nil
	}

	existingEntries, _ := os.ReadDir(cfgDir)
	ts := time.Now().Format("20060102_150405")

	for _, name := range candidates {
		if !strings.HasSuffix(strings.ToLower(name), ".cfg.txt") {
			return nil, fmt.Errorf("文件 %q 不是 .cfg.txt 双后缀文件", name)
		}
		srcPath, cleanName, err := atomicfile.ResolveSingleChild(cfgDir, name)
		if err != nil {
			return nil, fmt.Errorf("文件名非法 (%s): %w", name, err)
		}
		srcInfo, err := atomicfile.LstatNoSymlink(srcPath)
		if err != nil {
			return nil, fmt.Errorf("检查文件 %s 失败: %w", cleanName, err)
		}
		if srcInfo.IsDir() {
			return nil, fmt.Errorf("拒绝修改目录: %s", cleanName)
		}

		dstName := cleanName[:len(cleanName)-4]
		for _, ent := range existingEntries {
			if strings.EqualFold(ent.Name(), dstName) {
				return nil, fmt.Errorf("目标文件 %s 已存在，为防止覆盖请手动合并或先删除旧文件", ent.Name())
			}
		}
		dstPath, _, err := atomicfile.ResolveSingleChild(cfgDir, dstName)
		if err != nil {
			return nil, fmt.Errorf("目标文件名非法 (%s): %w", dstName, err)
		}

		raw, err := os.ReadFile(srcPath)
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败: %w", cleanName, err)
		}

		// Save safety backup copy alongside source before writing renamed target.
		backupPath := fmt.Sprintf("%s.bak.%s", srcPath, ts)
		if _, err := atomicfile.Write(backupPath, raw, atomicfile.Options{Mode: 0o644}); err != nil {
			return nil, fmt.Errorf("创建修复前备份失败: %w", err)
		}
		if _, err := atomicfile.Write(dstPath, raw, atomicfile.Options{Mode: 0o644}); err != nil {
			return nil, fmt.Errorf("写入 %s 失败: %w", dstName, err)
		}
		_ = atomicfile.SetReadOnly(srcPath, false)
		if err := os.Remove(srcPath); err != nil {
			return nil, fmt.Errorf("移除旧双后缀文件 %s 失败: %w", cleanName, err)
		}

		report.FixedItems = append(report.FixedItems, fmt.Sprintf("%s -> %s", cleanName, dstName))
		report.BackupPaths = append(report.BackupPaths, backupPath)
		report.Changes = append(report.Changes, logger.LogChange{
			Kind:     "file",
			Action:   "replace",
			Key:      cleanName,
			OldValue: cleanName,
			NewValue: dstName,
			Note:     "已去掉多余的 .txt 后缀并留底备份",
		})
	}

	report.Summary = fmt.Sprintf("已修复 %d 个双后缀文件（%s）", len(report.FixedItems), strings.Join(report.FixedItems, "、"))
	return report, nil
}

// FixStripUTF8BOM removes the 3-byte UTF-8 BOM header from one or more CFG files under game/csgo/cfg,
// leaving a timestamped .bak backup before atomic write.
func FixStripUTF8BOM(gameCFGDir string, targets []string) (*DoctorFixReport, error) {
	cfgDir := ResolveGameCFGDir(gameCFGDir)
	if cfgDir == "" {
		return nil, errors.New("未找到 CS2 配置目录（game/csgo/cfg），请先在设置中指定路径")
	}

	report := &DoctorFixReport{
		FixKind:     DoctorFixUTF8BOM,
		FixedItems:  []string{},
		BackupPaths: []string{},
		Changes:     []logger.LogChange{},
	}

	seen := make(map[string]bool)
	for _, rawRel := range targets {
		trimmed := strings.TrimSpace(rawRel)
		if trimmed == "" {
			continue
		}
		absPath, normRel, err := resolveSafeRelativeCFGPath(cfgDir, trimmed)
		if err != nil {
			return nil, err
		}
		lowerKey := strings.ToLower(normRel)
		if seen[lowerKey] {
			continue
		}
		seen[lowerKey] = true

		data, err := os.ReadFile(absPath)
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败: %w", normRel, err)
		}
		if !HasUTF8BOM(data) {
			continue
		}

		stripped := StripUTF8BOM(data)
		res, err := atomicfile.Write(absPath, stripped, atomicfile.Options{Backup: true, Mode: 0o644})
		if err != nil {
			return nil, fmt.Errorf("写入无 BOM 文件 %s 失败: %w", normRel, err)
		}
		report.FixedItems = append(report.FixedItems, normRel)
		if res.BackupPath != "" {
			report.BackupPaths = append(report.BackupPaths, res.BackupPath)
		}
		report.Changes = append(report.Changes, logger.LogChange{
			Kind:     "file",
			Action:   "replace",
			Key:      normRel,
			OldValue: "UTF-8 with BOM",
			NewValue: "UTF-8 (无 BOM)",
			Note:     "已移除文件头 BOM 字节并留底备份",
		})
	}

	if len(report.FixedItems) == 0 {
		report.Summary = "未发现需要移除 UTF-8 BOM 的文件"
	} else {
		report.Summary = fmt.Sprintf("已移除 %d 个文件的 UTF-8 BOM 头（%s）", len(report.FixedItems), strings.Join(report.FixedItems, "、"))
	}
	return report, nil
}

// EnsureAutoexecInLaunchOptions appends "+exec autoexec.cfg" to raw launch options when missing.
func EnsureAutoexecInLaunchOptions(raw string) (string, bool) {
	parsed := ParseLaunchOptions(raw)
	if parsed.HasAutoexec {
		return strings.TrimSpace(raw), false
	}
	base := strings.TrimSpace(raw)
	if base == "" {
		return "+exec autoexec.cfg", true
	}
	return base + " +exec autoexec.cfg", true
}

var deprecatedFlagsTakingValue = map[string]bool{
	"tickrate": true,
	"threads":  true,
}

var deprecatedFlagSet = func() map[string]bool {
	m := make(map[string]bool, len(deprecatedLaunchFlagRules))
	for _, r := range deprecatedLaunchFlagRules {
		m[strings.ToLower(r.name)] = true
	}
	return m
}()

// tokenizeLaunchOptionsPreservingQuotes splits launch options into shell-like tokens keeping quotes intact.
func tokenizeLaunchOptionsPreservingQuotes(raw string) []string {
	var tokens []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if b == '"' {
			inQuote = !inQuote
			cur.WriteByte(b)
			continue
		}
		if !inQuote && (b == ' ' || b == '\t' || b == '\r' || b == '\n') {
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(b)
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// StripDeprecatedLaunchFlags removes deprecated CS:GO launch flags (-tickrate, -threads, -high, -novid)
// along with their immediate numeric/value argument (when applicable) while preserving all other options.
func StripDeprecatedLaunchFlags(raw string) (string, []string) {
	tokens := tokenizeLaunchOptionsPreservingQuotes(strings.TrimSpace(raw))
	kept := make([]string, 0, len(tokens))
	removed := make([]string, 0)

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if strings.HasPrefix(tok, "-") && len(tok) > 1 {
			name := strings.ToLower(strings.TrimPrefix(tok, "-"))
			if deprecatedFlagSet[name] {
				removedLabel := tok
				if deprecatedFlagsTakingValue[name] && i+1 < len(tokens) {
					next := tokens[i+1]
					if !strings.HasPrefix(next, "-") && !strings.HasPrefix(next, "+") {
						removedLabel = tok + " " + next
						i++
					}
				}
				removed = append(removed, removedLabel)
				continue
			}
		}
		kept = append(kept, tok)
	}

	return strings.Join(kept, " "), removed
}
