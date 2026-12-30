package backup

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
	"cs2backup/internal/vcfg"
	"cs2backup/internal/video"
)

func hasNULWithinSniff(data []byte) bool {
	n := len(data)
	if n > binarySniffBytes {
		n = binarySniffBytes
	}
	return bytes.IndexByte(data[:n], 0) >= 0
}

func parseVideoKVBytes(data []byte) map[string]string {
	out := make(map[string]string)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "\"") {
			continue
		}
		q2 := strings.IndexByte(line[1:], '"')
		if q2 < 0 {
			continue
		}
		key := line[1 : 1+q2]
		rem := strings.TrimSpace(line[1+q2+1:])
		if !strings.HasPrefix(rem, "\"") {
			continue
		}
		q4 := strings.IndexByte(rem[1:], '"')
		if q4 < 0 {
			continue
		}
		val := rem[1 : 1+q4]
		out[key] = val
	}
	return out
}

func diffConfigBytes(relPath string, oldBytes, newBytes []byte, fileLabel string) []logger.LogChange {
	if len(oldBytes) > MaxDiffFileSize || len(newBytes) > MaxDiffFileSize {
		return nil
	}
	if hasNULWithinSniff(oldBytes) || hasNULWithinSniff(newBytes) {
		return nil
	}

	base := strings.ToLower(filepath.Base(relPath))
	if strings.HasSuffix(base, "_lastclouded") {
		return nil
	}

	if base == "cs2_video.txt" {
		changes := video.DiffVideoSettings(parseVideoKVBytes(oldBytes), parseVideoKVBytes(newBytes))
		for i := range changes {
			changes[i].Note = fileLabel
		}
		return changes
	}
	if strings.HasSuffix(base, ".vcfg") {
		return vcfg.DiffVCFG(oldBytes, newBytes, fileLabel)
	}
	if strings.HasSuffix(base, ".cfg") {
		return vcfg.DiffCFGText(oldBytes, newBytes, fileLabel)
	}
	return nil
}

// diffConfigFileSave computes semantic changes first, falling back to line-level diff preview
// when a text file (or comment-only edit) produced no command/key-value changes.
func diffConfigFileSave(relPath string, oldBytes, newBytes []byte) []logger.LogChange {
	if bytes.Equal(oldBytes, newBytes) {
		return nil
	}
	if len(oldBytes) > MaxDiffFileSize || len(newBytes) > MaxDiffFileSize {
		return []logger.LogChange{{
			Kind:   "file",
			Action: "replace",
			Key:    relPath,
			Note:   "文件超过 2 MB，跳过指令级解析",
		}}
	}
	if hasNULWithinSniff(oldBytes) || hasNULWithinSniff(newBytes) {
		return []logger.LogChange{{
			Kind:   "file",
			Action: "replace",
			Key:    relPath,
			Note:   "二进制文件，跳过指令级解析",
		}}
	}

	if semantic := diffConfigBytes(relPath, oldBytes, newBytes, relPath); len(semantic) > 0 {
		return semantic
	}

	diffRes := ComputeTextDiff(splitLines(string(oldBytes)), splitLines(string(newBytes)))
	changes := make([]logger.LogChange, 0)
	const maxPreviewLines = 25
	for _, dl := range diffRes.Lines {
		if len(changes) >= maxPreviewLines {
			break
		}
		switch dl.Type {
		case DiffMod:
			changes = append(changes, logger.LogChange{
				Kind:     "line",
				Action:   "replace",
				Key:      fmt.Sprintf("%s:%d", relPath, dl.NewLineNum),
				OldValue: strings.TrimSpace(dl.OldContent),
				NewValue: strings.TrimSpace(dl.Content),
			})
		case DiffAdd:
			changes = append(changes, logger.LogChange{
				Kind:     "line",
				Action:   "add",
				Key:      fmt.Sprintf("%s:%d", relPath, dl.NewLineNum),
				NewValue: strings.TrimSpace(dl.Content),
			})
		case DiffDel:
			changes = append(changes, logger.LogChange{
				Kind:     "line",
				Action:   "remove",
				Key:      fmt.Sprintf("%s:%d", relPath, dl.OldLineNum),
				OldValue: strings.TrimSpace(dl.Content),
			})
		}
	}
	return changes
}

func isKeyConfigFile(relSlash string) bool {
	base := strings.ToLower(filepath.Base(relSlash))
	return base == "cs2_video.txt" || strings.HasSuffix(base, ".vcfg") || strings.HasSuffix(base, ".cfg")
}

// collectRestoreChanges inspects srcDir vs dstDir prior to restoration to produce
// exact file and semantic command/key-value diffs without reading oversized or binary files.
func collectRestoreChanges(srcDir, dstDir string, selected map[string]bool) ([]string, []logger.LogChange) {
	var restoredFiles []string
	var changes []logger.LogChange

	_ = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil || rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		cat := ClassifyUserdataFile(relPathOrSlash(relSlash))

		if selected != nil && !selected[cat] {
			if isKeyConfigFile(relSlash) {
				changes = append(changes, logger.LogChange{
					Kind:   "file",
					Action: "skip",
					Key:    relSlash,
					Note:   "未勾选分类 (" + cat + ")，保留目标现值",
				})
			}
			return nil
		}

		restoredFiles = append(restoredFiles, relSlash)
		base := strings.ToLower(filepath.Base(relSlash))
		if strings.HasSuffix(base, "_lastclouded") {
			return nil
		}

		dstPath := filepath.Join(dstDir, filepath.FromSlash(relSlash))
		srcSkip, _, srcErr := checkDiffGuardrail(path)
		dstSkip, dstExists, dstErr := checkDiffGuardrail(dstPath)

		if srcErr != nil || dstErr != nil || srcSkip != "" || dstSkip != "" {
			if !dstExists {
				changes = append(changes, logger.LogChange{
					Kind:   "file",
					Action: "add",
					Key:    relSlash,
					Note:   firstNonEmpty(srcSkip, dstSkip, "恢复文件"),
				})
			} else {
				changes = append(changes, logger.LogChange{
					Kind:   "file",
					Action: "restore",
					Key:    relSlash,
					Note:   firstNonEmpty(srcSkip, dstSkip, "已覆盖文件"),
				})
			}
			return nil
		}

		srcBytes, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var dstBytes []byte
		if dstExists {
			dstBytes, err = os.ReadFile(dstPath)
			if err != nil {
				return nil
			}
			if bytes.Equal(srcBytes, dstBytes) {
				return nil
			}
		}

		semantic := diffConfigBytes(relSlash, dstBytes, srcBytes, relSlash)
		if len(semantic) > 0 {
			changes = append(changes, semantic...)
			return nil
		}

		action := "restore"
		note := "文件内容已覆盖更新"
		if !dstExists {
			action = "add"
			note = "新增恢复文件"
		}
		changes = append(changes, logger.LogChange{
			Kind:   "file",
			Action: action,
			Key:    relSlash,
			Note:   note,
		})
		return nil
	})

	sort.Strings(restoredFiles)
	return restoredFiles, changes
}

func relPathOrSlash(p string) string {
	return filepath.ToSlash(p)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// DiffSnapshotWithPrevious compares two snapshot manifests and summarizes file-level changes.
func DiffSnapshotWithPrevious(prev, curr *SnapshotInfo) []logger.LogChange {
	if curr == nil {
		return nil
	}
	if prev == nil {
		keys := make([]string, 0, len(curr.FileHashes))
		for k := range curr.FileHashes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		changes := make([]logger.LogChange, 0, len(keys))
		for _, k := range keys {
			changes = append(changes, logger.LogChange{
				Kind:   "file",
				Action: "add",
				Key:    k,
				Note:   "首次快照归档",
			})
		}
		if curr.LaunchOptionsCaptured && curr.LaunchOptions != "" {
			changes = append(changes, logger.LogChange{
				Kind:     "kv",
				Action:   "add",
				Key:      "Apps/730/LaunchOptions",
				NewValue: curr.LaunchOptions,
				Note:     "首次快照归档",
			})
		}
		return changes
	}

	keySet := make(map[string]struct{}, len(prev.FileHashes)+len(curr.FileHashes))
	for k := range prev.FileHashes {
		keySet[k] = struct{}{}
	}
	for k := range curr.FileHashes {
		keySet[k] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var changes []logger.LogChange
	for _, k := range keys {
		oldHash, hadOld := prev.FileHashes[k]
		newHash, hasNew := curr.FileHashes[k]
		switch {
		case !hadOld && hasNew:
			changes = append(changes, logger.LogChange{
				Kind:   "file",
				Action: "add",
				Key:    k,
				Note:   "新增文件",
			})
		case hadOld && !hasNew:
			changes = append(changes, logger.LogChange{
				Kind:   "file",
				Action: "remove",
				Key:    k,
				Note:   "目标目录已移除",
			})
		case oldHash != newHash:
			changes = append(changes, logger.LogChange{
				Kind:   "file",
				Action: "replace",
				Key:    k,
				Note:   "文件内容已变更",
			})
		}
	}
	if prev.LaunchOptionsCaptured && curr.LaunchOptionsCaptured && prev.LaunchOptions != curr.LaunchOptions {
		changes = append(changes, steam.DiffLaunchOptions(prev.LaunchOptions, curr.LaunchOptions)...)
	}
	return changes
}
