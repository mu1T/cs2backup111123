package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
)

const (
	// RestoreCategoryKeys matches keybinding configs (local/cfg/cs2_user_keys*.vcfg).
	RestoreCategoryKeys = "keys"
	// RestoreCategoryConvars matches user convar configs (local/cfg/cs2_user_convars*.vcfg).
	RestoreCategoryConvars = "convars"
	// RestoreCategoryVideo matches video settings (local/cfg/cs2_video.txt).
	RestoreCategoryVideo = "video"
	// RestoreCategoryMachine matches machine convar configs (local/cfg/cs2_machine_convars*.vcfg).
	RestoreCategoryMachine = "machine"
	// RestoreCategoryOther matches all remaining files under userdata/<AccountID>/730/.
	RestoreCategoryOther = "other"
)

// AllRestoreCategories defines the canonical order of all 5 selective restore categories.
var AllRestoreCategories = []string{
	RestoreCategoryKeys,
	RestoreCategoryConvars,
	RestoreCategoryVideo,
	RestoreCategoryMachine,
	RestoreCategoryOther,
}

// RestoreResult describes the outcome of a version/snapshot restore operation.
type RestoreResult struct {
	DroppedVersions  []string                `json:"dropped_versions"`
	Selective        bool                    `json:"selective"`
	Categories       []string                `json:"categories"`
	RestoredFiles    []string                `json:"restored_files,omitempty"`
	Changes          []logger.LogChange      `json:"changes,omitempty"`
	SteamCloudStatus *steam.SteamCloudStatus `json:"steam_cloud_status,omitempty"`
}

// ClassifyUserdataFile maps a path relative to userdata/<AccountID>/730/ to one of the 5 restore categories.
// Matching is case-insensitive and accepts both forward and backward slashes.
func ClassifyUserdataFile(relPath string) string {
	norm := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	for strings.HasPrefix(norm, "./") {
		norm = strings.TrimPrefix(norm, "./")
	}
	norm = strings.TrimPrefix(norm, "/")
	lower := strings.ToLower(norm)

	const cfgPrefix = "local/cfg/"
	if strings.HasPrefix(lower, cfgPrefix) {
		base := strings.TrimPrefix(lower, cfgPrefix)
		if !strings.Contains(base, "/") {
			switch {
			case base == "cs2_video.txt":
				return RestoreCategoryVideo
			case strings.HasPrefix(base, "cs2_user_keys") && strings.HasSuffix(base, ".vcfg"):
				return RestoreCategoryKeys
			case strings.HasPrefix(base, "cs2_user_convars") && strings.HasSuffix(base, ".vcfg"):
				return RestoreCategoryConvars
			case strings.HasPrefix(base, "cs2_machine_convars") && strings.HasSuffix(base, ".vcfg"):
				return RestoreCategoryMachine
			}
		}
	}

	return RestoreCategoryOther
}

// IsFullRestoreSelection returns true when categories is empty or contains all 5 canonical categories.
func IsFullRestoreSelection(categories []string) bool {
	if len(categories) == 0 {
		return true
	}

	present := make(map[string]bool, len(categories))
	for _, raw := range categories {
		cat := strings.ToLower(strings.TrimSpace(raw))
		if cat != "" {
			present[cat] = true
		}
	}

	for _, canonical := range AllRestoreCategories {
		if !present[canonical] {
			return false
		}
	}
	return true
}

func isValidRestoreCategory(cat string) bool {
	switch cat {
	case RestoreCategoryKeys,
		RestoreCategoryConvars,
		RestoreCategoryVideo,
		RestoreCategoryMachine,
		RestoreCategoryOther:
		return true
	default:
		return false
	}
}

func normalizeRestoreCategories(categories []string) (selected map[string]bool, canonical []string, isFull bool, err error) {
	if len(categories) == 0 {
		all := make([]string, len(AllRestoreCategories))
		copy(all, AllRestoreCategories)
		return nil, all, true, nil
	}

	selected = make(map[string]bool, len(AllRestoreCategories))
	for _, raw := range categories {
		cat := strings.ToLower(strings.TrimSpace(raw))
		if cat == "" {
			continue
		}
		if !isValidRestoreCategory(cat) {
			return nil, nil, false, fmt.Errorf("未知的还原分类: %s", raw)
		}
		selected[cat] = true
	}

	if len(selected) == 0 {
		return nil, nil, false, errors.New("至少需要选择一个还原分类")
	}

	canonical = make([]string, 0, len(selected))
	for _, cat := range AllRestoreCategories {
		if selected[cat] {
			canonical = append(canonical, cat)
		}
	}

	isFull = len(canonical) == len(AllRestoreCategories)
	return selected, canonical, isFull, nil
}

// CopyDirFiltered copies only files whose category is enabled in selected from src to dst,
// preserving directory structure without clearing existing files in dst.
func CopyDirFiltered(src, dst string, selected map[string]bool) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("source directory %s stat error: %w", src, err)
	}
	if !srcInfo.IsDir() {
		return fmt.Errorf("source %s is not a directory", src)
	}

	if err := os.MkdirAll(dst, 0755); err != nil {
		return fmt.Errorf("failed to create destination root dir %s: %w", dst, err)
	}

	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if relPath == "." {
			return nil
		}

		cat := ClassifyUserdataFile(relPath)
		if !selected[cat] {
			return nil
		}

		targetPath := filepath.Join(dst, relPath)
		return CopyFile(path, targetPath)
	})
}
