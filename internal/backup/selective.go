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
	// RestoreCategoryLaunchOptions matches AppID 730 Launch Options metadata (written safely via VDF parser).
	RestoreCategoryLaunchOptions = "launch_options"
)

// UserdataFileRestoreCategories defines the canonical order of the 5 file-based categories under 730/.
var UserdataFileRestoreCategories = []string{
	RestoreCategoryKeys,
	RestoreCategoryConvars,
	RestoreCategoryVideo,
	RestoreCategoryMachine,
	RestoreCategoryOther,
}

// AllRestoreCategories defines the canonical order of all 6 selective restore categories.
var AllRestoreCategories = []string{
	RestoreCategoryKeys,
	RestoreCategoryConvars,
	RestoreCategoryVideo,
	RestoreCategoryMachine,
	RestoreCategoryOther,
	RestoreCategoryLaunchOptions,
}

// RestoreResult describes the outcome of a version/snapshot or mirror restore operation.
type RestoreResult struct {
	DroppedVersions       []string                `json:"dropped_versions"`
	Selective             bool                    `json:"selective"`
	Categories            []string                `json:"categories"`
	RestoredFiles         []string                `json:"restored_files,omitempty"`
	Changes               []logger.LogChange      `json:"changes,omitempty"`
	SteamCloudStatus      *steam.SteamCloudStatus `json:"steam_cloud_status,omitempty"`
	LaunchOptionsRestored bool                    `json:"launch_options_restored"`
	LaunchOptionsSkipped  bool                    `json:"launch_options_skipped"`
	LaunchOptionsValue    string                  `json:"launch_options_value,omitempty"`
}

type restoreSelection struct {
	selectedFiles        map[string]bool // nil when restoring all 5 file categories; non-nil when filtering files
	canonical            []string
	isFullFiles          bool
	hasAnyFileCategory   bool
	includeLaunchOptions bool
	explicitCategories   bool
}

// ClassifyUserdataFile maps a path relative to userdata/<AccountID>/730/ to one of the 5 file categories.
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

// IsFullRestoreSelection returns true when categories is empty or contains all 5 userdata file categories.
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

	for _, canonical := range UserdataFileRestoreCategories {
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
		RestoreCategoryOther,
		RestoreCategoryLaunchOptions:
		return true
	default:
		return false
	}
}

func parseRestoreSelection(categories []string) (*restoreSelection, error) {
	if len(categories) == 0 {
		all := make([]string, len(UserdataFileRestoreCategories))
		copy(all, UserdataFileRestoreCategories)
		return &restoreSelection{
			selectedFiles:        nil,
			canonical:            all,
			isFullFiles:          true,
			hasAnyFileCategory:   true,
			includeLaunchOptions: true,
			explicitCategories:   false,
		}, nil
	}

	selected := make(map[string]bool, len(AllRestoreCategories))
	for _, raw := range categories {
		cat := strings.ToLower(strings.TrimSpace(raw))
		if cat == "" {
			continue
		}
		if !isValidRestoreCategory(cat) {
			return nil, fmt.Errorf("未知的还原分类: %s", raw)
		}
		selected[cat] = true
	}

	if len(selected) == 0 {
		return nil, errors.New("至少需要选择一个还原分类")
	}

	canonical := make([]string, 0, len(selected))
	fileMap := make(map[string]bool, len(UserdataFileRestoreCategories))
	fileCount := 0
	for _, cat := range UserdataFileRestoreCategories {
		if selected[cat] {
			canonical = append(canonical, cat)
			fileMap[cat] = true
			fileCount++
		}
	}
	includeLO := selected[RestoreCategoryLaunchOptions]
	if includeLO {
		canonical = append(canonical, RestoreCategoryLaunchOptions)
	}

	isFullFiles := fileCount == len(UserdataFileRestoreCategories)
	var selectedFiles map[string]bool
	if !isFullFiles {
		selectedFiles = fileMap
	}

	return &restoreSelection{
		selectedFiles:        selectedFiles,
		canonical:            canonical,
		isFullFiles:          isFullFiles,
		hasAnyFileCategory:   fileCount > 0,
		includeLaunchOptions: includeLO,
		explicitCategories:   true,
	}, nil
}

func (sel *restoreSelection) resolvedResultCategories(srcLaunchCaptured bool) (canonical []string, selective bool) {
	if !sel.explicitCategories {
		if srcLaunchCaptured {
			out := make([]string, len(AllRestoreCategories))
			copy(out, AllRestoreCategories)
			return out, false
		}
		out := make([]string, len(UserdataFileRestoreCategories))
		copy(out, UserdataFileRestoreCategories)
		return out, false
	}

	out := make([]string, 0, len(sel.canonical))
	for _, cat := range sel.canonical {
		if cat == RestoreCategoryLaunchOptions && !srcLaunchCaptured {
			continue
		}
		out = append(out, cat)
	}

	if srcLaunchCaptured {
		selective = !(sel.isFullFiles && sel.includeLaunchOptions)
	} else {
		selective = !sel.isFullFiles
	}
	return out, selective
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
		if d.Type()&os.ModeSymlink != 0 || d.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if relPath == "." {
			return nil
		}
		if isSteamCloudMetaFile(relPath) {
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
