package backup

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
)

// Allowed demo scan folders relative to game/csgo/.
const (
	DemoFolderReplays = "replays"
	DemoFolderCSGO    = "csgo"
)

// DemoFileInfo describes a single CS2 .dem recording and its optional .dem.info sidecar.
type DemoFileInfo struct {
	Name           string `json:"name"`
	RelPath        string `json:"rel_path"`
	Folder         string `json:"folder"`
	SizeBytes      int64  `json:"size_bytes"`
	HasInfoSidecar bool   `json:"has_info_sidecar"`
	InfoSizeBytes  int64  `json:"info_size_bytes"`
	ModTime        string `json:"mod_time"`
	AgeDays        int    `json:"age_days"`
}

// DemoScanReport summarizes CS2 .dem disk usage across game/csgo/replays and game/csgo.
type DemoScanReport struct {
	Items           []DemoFileInfo `json:"items"`
	TotalCount      int            `json:"total_count"`
	TotalBytes      int64          `json:"total_bytes"` // Total reclaimable bytes (.dem + matching .dem.info sidecars)
	ReplaysDir      string         `json:"replays_dir"`
	CSGODir         string         `json:"csgo_dir"`
	SkippedSymlinks int            `json:"skipped_symlinks"`
}

// DemoDeleteResult summarizes the outcome of deleting selected .dem files and their matching .dem.info sidecars.
type DemoDeleteResult struct {
	DeletedCount    int      `json:"deleted_count"`
	SidecarsDeleted int      `json:"sidecars_deleted"`
	FreedBytes      int64    `json:"freed_bytes"`
	SkippedSymlinks int      `json:"skipped_symlinks"`
	DeletedRelPaths []string `json:"deleted_rel_paths"`
	SkippedRelPaths []string `json:"skipped_rel_paths"`
	FailedRelPaths  []string `json:"failed_rel_paths"`
}

// ResolveDemoDirs derives game/csgo/replays and game/csgo from the CS2 cfg directory.
func ResolveDemoDirs(cs2CfgDir string) (replaysDir, csgoDir string, err error) {
	trimmed := strings.TrimSpace(cs2CfgDir)
	if trimmed == "" {
		return "", "", errors.New("CS2 CFG 目录未配置")
	}
	cleanCfg := filepath.Clean(trimmed)
	csgoDir = filepath.Dir(cleanCfg)
	if csgoDir == "" || csgoDir == cleanCfg {
		return "", "", fmt.Errorf("无法从 CS2 CFG 目录推导 game/csgo 路径: %s", cs2CfgDir)
	}
	replaysDir = filepath.Join(csgoDir, DemoFolderReplays)
	return replaysDir, csgoDir, nil
}

func isDemoFileName(name string) bool {
	trimmed := strings.TrimSpace(name)
	if len(trimmed) <= len(".dem") {
		return false
	}
	if strings.ContainsAny(trimmed, `/\`) || strings.ContainsRune(trimmed, 0) {
		return false
	}
	return strings.EqualFold(filepath.Ext(trimmed), ".dem")
}

func scanSingleDemoDir(dir, folder string, now time.Time, items *[]DemoFileInfo, skippedSymlinks *int) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	dirInfo, err := atomicfile.LstatNoSymlink(dir)
	if err != nil {
		if errors.Is(err, atomicfile.ErrSymlinkRejected) {
			*skippedSymlinks++
		}
		return
	}
	if !dirInfo.IsDir() {
		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		name := entry.Name()
		if !isDemoFileName(name) {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			*skippedSymlinks++
			continue
		}
		absPath, relName, resErr := atomicfile.ResolveSingleChild(dir, name)
		if resErr != nil || relName != name {
			continue
		}
		fi, lstatErr := atomicfile.LstatNoSymlink(absPath)
		if lstatErr != nil {
			if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
				*skippedSymlinks++
			}
			continue
		}
		if fi.IsDir() || !fi.Mode().IsRegular() {
			continue
		}

		hasInfo := false
		var infoSize int64
		sidecarName := name + ".info"
		if scAbs, scRel, scResErr := atomicfile.ResolveSingleChild(dir, sidecarName); scResErr == nil && scRel == sidecarName {
			scInfo, scErr := atomicfile.LstatNoSymlink(scAbs)
			if scErr == nil && !scInfo.IsDir() && scInfo.Mode().IsRegular() {
				hasInfo = true
				infoSize = scInfo.Size()
			} else if errors.Is(scErr, atomicfile.ErrSymlinkRejected) {
				*skippedSymlinks++
			}
		}

		*items = append(*items, DemoFileInfo{
			Name:           name,
			RelPath:        path.Join(folder, name),
			Folder:         folder,
			SizeBytes:      fi.Size(),
			HasInfoSidecar: hasInfo,
			InfoSizeBytes:  infoSize,
			ModTime:        fi.ModTime().Format(time.RFC3339),
			AgeDays:        calcAgeDays(fi.ModTime(), now),
		})
	}
}

// ScanDemoFiles inspects game/csgo/replays/*.dem and manual game/csgo/*.dem recordings.
// Only regular .dem files (and matching non-symlink .dem.info sidecars) are reported;
// symlinks are never followed and are counted in SkippedSymlinks.
func ScanDemoFiles(cs2CfgDir string) (*DemoScanReport, error) {
	replaysDir, csgoDir, err := ResolveDemoDirs(cs2CfgDir)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	items := make([]DemoFileInfo, 0)
	skippedSymlinks := 0

	scanSingleDemoDir(replaysDir, DemoFolderReplays, now, &items, &skippedSymlinks)
	scanSingleDemoDir(csgoDir, DemoFolderCSGO, now, &items, &skippedSymlinks)

	// Sort largest total size first, then newest modification time, then rel path.
	sort.Slice(items, func(i, j int) bool {
		ti := items[i].SizeBytes + items[i].InfoSizeBytes
		tj := items[j].SizeBytes + items[j].InfoSizeBytes
		if ti != tj {
			return ti > tj
		}
		if items[i].ModTime != items[j].ModTime {
			return items[i].ModTime > items[j].ModTime
		}
		return items[i].RelPath < items[j].RelPath
	})

	var totalBytes int64
	for _, item := range items {
		totalBytes += item.SizeBytes + item.InfoSizeBytes
	}

	return &DemoScanReport{
		Items:           items,
		TotalCount:      len(items),
		TotalBytes:      totalBytes,
		ReplaysDir:      replaysDir,
		CSGODir:         csgoDir,
		SkippedSymlinks: skippedSymlinks,
	}, nil
}

// DeleteDemoFiles safely deletes whitelisted .dem files (and their matching non-symlink .dem.info sidecars)
// inside allowed demo roots derived from cs2CfgDir. Every path is re-validated via
// atomicfile.ResolveSingleChild + atomicfile.LstatNoSymlink + .dem extension whitelist before os.Remove.
func DeleteDemoFiles(cs2CfgDir string, relPaths []string) (*DemoDeleteResult, error) {
	replaysDir, csgoDir, err := ResolveDemoDirs(cs2CfgDir)
	if err != nil {
		return nil, err
	}

	allowedRoots := map[string]string{
		DemoFolderReplays: replaysDir,
		DemoFolderCSGO:    csgoDir,
	}

	res := &DemoDeleteResult{
		DeletedRelPaths: []string{},
		SkippedRelPaths: []string{},
		FailedRelPaths:  []string{},
	}

	seen := make(map[string]struct{}, len(relPaths))

	for _, rawRel := range relPaths {
		norm := strings.ReplaceAll(strings.TrimSpace(rawRel), "\\", "/")
		if norm == "" || strings.ContainsRune(norm, 0) {
			res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%q: 无效的相对路径", rawRel))
			continue
		}
		if strings.HasPrefix(norm, "/") || strings.HasSuffix(norm, "/") || filepath.IsAbs(rawRel) {
			res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: 不允许绝对路径或非法斜杠", rawRel))
			continue
		}

		parts := strings.Split(norm, "/")
		if len(parts) != 2 {
			res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: 路径必须为 replays/<name>.dem 或 csgo/<name>.dem", rawRel))
			continue
		}
		folder, fileName := parts[0], parts[1]
		rootDir, ok := allowedRoots[folder]
		if !ok {
			res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: 不在允许的 Demo 目录范围内", rawRel))
			continue
		}
		if !isDemoFileName(fileName) {
			res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: 仅允许删除 .dem 文件", rawRel))
			continue
		}

		canonicalRel := path.Join(folder, fileName)
		dedupeKey := strings.ToLower(canonicalRel)
		if _, dup := seen[dedupeKey]; dup {
			continue
		}
		seen[dedupeKey] = struct{}{}

		// Verify allowed root directory itself is not a symlink/junction.
		rootInfo, rootErr := atomicfile.LstatNoSymlink(rootDir)
		if rootErr != nil {
			if errors.Is(rootErr, atomicfile.ErrSymlinkRejected) {
				res.SkippedSymlinks++
				res.SkippedRelPaths = append(res.SkippedRelPaths, canonicalRel)
			} else if os.IsNotExist(rootErr) {
				res.SkippedRelPaths = append(res.SkippedRelPaths, canonicalRel)
			} else {
				res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: %v", canonicalRel, rootErr))
			}
			continue
		}
		if !rootInfo.IsDir() {
			res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: 目标根目录不是文件夹", canonicalRel))
			continue
		}

		absPath, relName, resErr := atomicfile.ResolveSingleChild(rootDir, fileName)
		if resErr != nil || relName != fileName {
			res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: 路径越界被拒绝", rawRel))
			continue
		}

		fi, lstatErr := atomicfile.LstatNoSymlink(absPath)
		if lstatErr != nil {
			if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
				res.SkippedSymlinks++
				res.SkippedRelPaths = append(res.SkippedRelPaths, canonicalRel)
				continue
			}
			if os.IsNotExist(lstatErr) {
				res.SkippedRelPaths = append(res.SkippedRelPaths, canonicalRel)
				continue
			}
			res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: %v", canonicalRel, lstatErr))
			continue
		}
		if fi.IsDir() || !fi.Mode().IsRegular() {
			res.SkippedRelPaths = append(res.SkippedRelPaths, canonicalRel)
			continue
		}

		_ = atomicfile.SetReadOnly(absPath, false)
		if rmErr := os.Remove(absPath); rmErr != nil {
			res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: %v", canonicalRel, rmErr))
			continue
		}

		res.DeletedCount++
		res.FreedBytes += fi.Size()
		res.DeletedRelPaths = append(res.DeletedRelPaths, canonicalRel)

		// Safely delete matching .dem.info sidecar if present and non-symlink regular file.
		sidecarName := fileName + ".info"
		sidecarRel := path.Join(folder, sidecarName)
		if scAbs, scRel, scResErr := atomicfile.ResolveSingleChild(rootDir, sidecarName); scResErr == nil && scRel == sidecarName {
			scInfo, scErr := atomicfile.LstatNoSymlink(scAbs)
			if scErr == nil && !scInfo.IsDir() && scInfo.Mode().IsRegular() {
				_ = atomicfile.SetReadOnly(scAbs, false)
				if scRmErr := os.Remove(scAbs); scRmErr == nil {
					res.SidecarsDeleted++
					res.FreedBytes += scInfo.Size()
				} else if !os.IsNotExist(scRmErr) {
					res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: %v", sidecarRel, scRmErr))
				}
			} else if errors.Is(scErr, atomicfile.ErrSymlinkRejected) {
				res.SkippedSymlinks++
			} else if scErr != nil && !os.IsNotExist(scErr) {
				res.FailedRelPaths = append(res.FailedRelPaths, fmt.Sprintf("%s: %v", sidecarRel, scErr))
			}
		}
	}

	return res, nil
}

// GetDemoDirs returns (replaysDir, csgoDir) derived from the configured or detected CS2 CFG path.
func (s *Service) GetDemoDirs() (replaysDir, csgoDir string, err error) {
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return "", "", err
	}
	return ResolveDemoDirs(cfgDir)
}

// ScanDemoFiles scans game/csgo/replays/*.dem and game/csgo/*.dem using this Service's CS2 path.
func (s *Service) ScanDemoFiles() (*DemoScanReport, error) {
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	return ScanDemoFiles(cfgDir)
}

// DeleteDemoFiles deletes the specified demo relative paths using this Service's CS2 path.
func (s *Service) DeleteDemoFiles(relPaths []string) (*DemoDeleteResult, error) {
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	return DeleteDemoFiles(cfgDir, relPaths)
}
