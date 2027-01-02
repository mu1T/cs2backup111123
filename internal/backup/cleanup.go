package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
)

// Backup residue category constants.
const (
	ResidueCategoryDeletedCFG  = "deleted_cfg"
	ResidueCategoryGameCFGBak  = "game_cfg_bak"
	ResidueCategoryLocalVDFBak = "localconfig_bak"
)

// Matches timestamped safety backups produced by doctor_fix.go and backupAccountLocalConfigVDF,
// e.g. `autoexec.cfg.txt.bak.20260101_120000` or `localconfig.vdf.bak.20260101_120000_2`.
// Deliberately avoids matching user files like `my.bak.cfg` or `notes.bak.txt`.
var reTimestampedBakResidue = regexp.MustCompile(`(?i)\.bak\.\d{8}(?:[_-]\d{6})?(?:[_-]\d+)?$`)

// BackupResidueItem describes a single removable backup residue file.
type BackupResidueItem struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	Category   string `json:"category"`
	Size       int64  `json:"size"`
	ModifiedAt string `json:"modified_at"`
	AgeDays    int    `json:"age_days"`
}

// BackupResidueGroup aggregates residue counts and sizes by category.
type BackupResidueGroup struct {
	Category   string `json:"category"`
	Label      string `json:"label"`
	FileCount  int    `json:"file_count"`
	TotalBytes int64  `json:"total_bytes"`
}

// BackupResiduePreview summarizes removable `.bak.*` and `deleted_cfg/` files without deleting anything.
type BackupResiduePreview struct {
	TotalFiles   int                  `json:"total_files"`
	TotalBytes   int64                `json:"total_bytes"`
	OldestAt     string               `json:"oldest_at"`
	NewestAt     string               `json:"newest_at"`
	MinAgeDays   int                  `json:"min_age_days"`
	SkippedCount int                  `json:"skipped_count"`
	Groups       []BackupResidueGroup `json:"groups"`
	Items        []BackupResidueItem  `json:"items"`
}

// BackupCleanupResult summarizes the outcome of removing backup residue files.
type BackupCleanupResult struct {
	DeletedFiles int      `json:"deleted_files"`
	FreedBytes   int64    `json:"freed_bytes"`
	SkippedFiles int      `json:"skipped_files"`
	DeletedPaths []string `json:"deleted_paths"`
	FailedPaths  []string `json:"failed_paths"`
}

func isDeletedCFGBackupName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	return strings.HasSuffix(lower, ".bak") || reTimestampedBakResidue.MatchString(lower)
}

func isTimestampedBakName(name string) bool {
	return reTimestampedBakResidue.MatchString(strings.TrimSpace(name))
}

func residueCategoryLabel(cat string) string {
	switch cat {
	case ResidueCategoryDeletedCFG:
		return "已删除配置留底 (deleted_cfg/)"
	case ResidueCategoryGameCFGBak:
		return "游戏 CFG 修复备份 (.bak.*)"
	case ResidueCategoryLocalVDFBak:
		return "启动项修复备份 (localconfig.vdf.bak.*)"
	default:
		return cat
	}
}

func calcAgeDays(modTime, now time.Time) int {
	if modTime.After(now) {
		return 0
	}
	days := int(now.Sub(modTime).Hours() / 24)
	if days < 0 {
		return 0
	}
	return days
}

func scanResidueDir(dir, category string, matcher func(string) bool, maxDepth int, minAgeDays int, now time.Time, seen map[string]bool, items *[]BackupResidueItem, skipped *int) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	if _, err := atomicfile.LstatNoSymlink(dir); err != nil {
		if errors.Is(err, atomicfile.ErrSymlinkRejected) {
			*skipped++
		}
		return
	}

	var walk func(cur string, depth int)
	walk = func(cur string, depth int) {
		entries, err := os.ReadDir(cur)
		if err != nil {
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.Type()&os.ModeSymlink != 0 {
				*skipped++
				continue
			}
			absPath, _, resErr := atomicfile.ResolveSingleChild(cur, name)
			if resErr != nil {
				*skipped++
				continue
			}
			info, lstatErr := atomicfile.LstatNoSymlink(absPath)
			if lstatErr != nil {
				if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
					*skipped++
				}
				continue
			}
			if info.IsDir() {
				if depth < maxDepth && !strings.HasPrefix(name, ".") {
					walk(absPath, depth+1)
				}
				continue
			}
			if !info.Mode().IsRegular() || !matcher(name) {
				continue
			}
			age := calcAgeDays(info.ModTime(), now)
			if minAgeDays > 0 && age < minAgeDays {
				continue
			}
			cleanKey := strings.ToLower(filepath.Clean(absPath))
			if seen[cleanKey] {
				continue
			}
			seen[cleanKey] = true
			*items = append(*items, BackupResidueItem{
				Path:       absPath,
				Name:       name,
				Category:   category,
				Size:       info.Size(),
				ModifiedAt: info.ModTime().Format(time.RFC3339),
				AgeDays:    age,
			})
		}
	}
	walk(dir, 0)
}

// ScanBackupResidue previews accumulated `.bak.*` and `deleted_cfg/` backup residue files
// across the backup repository, CS2 game CFG directory, and Steam userdata config directories.
// Never follows symlinks and never modifies any file on disk.
func ScanBackupResidue(backupPath, cs2CfgDir, steamPath string, minAgeDays int) (*BackupResiduePreview, error) {
	if minAgeDays < 0 {
		minAgeDays = 0
	}
	now := time.Now()
	seen := make(map[string]bool)
	items := make([]BackupResidueItem, 0)
	skipped := 0

	// 1. <backupPath>/deleted_cfg/*.bak
	if strings.TrimSpace(backupPath) != "" {
		deletedDir := filepath.Join(filepath.Clean(backupPath), "deleted_cfg")
		scanResidueDir(deletedDir, ResidueCategoryDeletedCFG, isDeletedCFGBackupName, 0, minAgeDays, now, seen, &items, &skipped)
	}

	// 2. <cs2CfgDir>/**/*.bak.<timestamp> (bounded depth, matching game CFG scan depth)
	if strings.TrimSpace(cs2CfgDir) != "" {
		scanResidueDir(filepath.Clean(cs2CfgDir), ResidueCategoryGameCFGBak, isTimestampedBakName, MaxGameCFGScanDepth, minAgeDays, now, seen, &items, &skipped)
	}

	// 3. <steamPath>/userdata/<accountID>/config/localconfig.vdf.bak.<timestamp>
	if strings.TrimSpace(steamPath) != "" {
		userdataDir := filepath.Join(filepath.Clean(steamPath), "userdata")
		if _, err := atomicfile.LstatNoSymlink(userdataDir); err == nil {
			if acctEntries, readErr := os.ReadDir(userdataDir); readErr == nil {
				for _, ent := range acctEntries {
					if ent.Type()&os.ModeSymlink != 0 || !ent.IsDir() {
						continue
					}
					acctDir, _, resErr := atomicfile.ResolveSingleChild(userdataDir, ent.Name())
					if resErr != nil {
						continue
					}
					if _, lstatErr := atomicfile.LstatNoSymlink(acctDir); lstatErr != nil {
						if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
							skipped++
						}
						continue
					}
					cfgDir := filepath.Join(acctDir, "config")
					scanResidueDir(cfgDir, ResidueCategoryLocalVDFBak, func(name string) bool {
						return strings.HasPrefix(strings.ToLower(name), "localconfig.vdf.bak.") && isTimestampedBakName(name)
					}, 0, minAgeDays, now, seen, &items, &skipped)
				}
			}
		} else if errors.Is(err, atomicfile.ErrSymlinkRejected) {
			skipped++
		}
	}

	// Sort oldest first so users see the stalest residue at the top.
	sort.Slice(items, func(i, j int) bool {
		if items[i].ModifiedAt != items[j].ModifiedAt {
			return items[i].ModifiedAt < items[j].ModifiedAt
		}
		return items[i].Path < items[j].Path
	})

	groupOrder := []string{
		ResidueCategoryDeletedCFG,
		ResidueCategoryGameCFGBak,
		ResidueCategoryLocalVDFBak,
	}
	groupMap := make(map[string]*BackupResidueGroup, len(groupOrder))
	for _, cat := range groupOrder {
		groupMap[cat] = &BackupResidueGroup{
			Category: cat,
			Label:    residueCategoryLabel(cat),
		}
	}

	var totalBytes int64
	oldestAt := ""
	newestAt := ""
	for _, it := range items {
		totalBytes += it.Size
		if g, ok := groupMap[it.Category]; ok {
			g.FileCount++
			g.TotalBytes += it.Size
		}
		if oldestAt == "" || it.ModifiedAt < oldestAt {
			oldestAt = it.ModifiedAt
		}
		if newestAt == "" || it.ModifiedAt > newestAt {
			newestAt = it.ModifiedAt
		}
	}

	groups := make([]BackupResidueGroup, 0, len(groupOrder))
	for _, cat := range groupOrder {
		groups = append(groups, *groupMap[cat])
	}

	return &BackupResiduePreview{
		TotalFiles:   len(items),
		TotalBytes:   totalBytes,
		OldestAt:     oldestAt,
		NewestAt:     newestAt,
		MinAgeDays:   minAgeDays,
		SkippedCount: skipped,
		Groups:       groups,
		Items:        items,
	}, nil
}

// CleanBackupResidue re-scans and safely removes only verified `.bak.*` and `deleted_cfg/` residue files.
// Uses atomicfile.ResolveSingleChild, atomicfile.LstatNoSymlink, and atomicfile.ClearReadOnlyTree.
func CleanBackupResidue(backupPath, cs2CfgDir, steamPath string, minAgeDays int) (*BackupCleanupResult, error) {
	preview, err := ScanBackupResidue(backupPath, cs2CfgDir, steamPath, minAgeDays)
	if err != nil {
		return nil, err
	}

	res := &BackupCleanupResult{
		SkippedFiles: preview.SkippedCount,
		DeletedPaths: []string{},
		FailedPaths:  []string{},
	}

	for _, item := range preview.Items {
		absPath, _, resErr := atomicfile.ResolveSingleChild(filepath.Dir(item.Path), filepath.Base(item.Path))
		if resErr != nil {
			res.SkippedFiles++
			continue
		}
		fi, lstatErr := atomicfile.LstatNoSymlink(absPath)
		if lstatErr != nil {
			if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) || os.IsNotExist(lstatErr) {
				res.SkippedFiles++
				continue
			}
			res.FailedPaths = append(res.FailedPaths, fmt.Sprintf("%s: %v", absPath, lstatErr))
			continue
		}
		if fi.IsDir() || !fi.Mode().IsRegular() {
			res.SkippedFiles++
			continue
		}
		atomicfile.ClearReadOnlyTree(absPath)
		if rmErr := os.Remove(absPath); rmErr != nil {
			res.FailedPaths = append(res.FailedPaths, fmt.Sprintf("%s: %v", absPath, rmErr))
			continue
		}
		res.DeletedFiles++
		res.FreedBytes += fi.Size()
		res.DeletedPaths = append(res.DeletedPaths, absPath)
	}

	return res, nil
}

// PreviewBackupCleanup previews removable `.bak.*` and `deleted_cfg/` residue files across this Service's paths.
func (s *Service) PreviewBackupCleanup(minAgeDays int) (*BackupResiduePreview, error) {
	cs2CfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		cs2CfgDir = ""
	}
	return ScanBackupResidue(s.GetBackupPath(), cs2CfgDir, s.GetSteamPath(), minAgeDays)
}

// CleanBackupResidue safely deletes verified `.bak.*` and `deleted_cfg/` residue files across this Service's paths.
func (s *Service) CleanBackupResidue(minAgeDays int) (*BackupCleanupResult, error) {
	cs2CfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		cs2CfgDir = ""
	}
	return CleanBackupResidue(s.GetBackupPath(), cs2CfgDir, s.GetSteamPath(), minAgeDays)
}
