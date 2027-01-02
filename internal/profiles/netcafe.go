package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/backup"
	"cs2backup/internal/lan"
	"cs2backup/internal/steam"
)

func emptyNetcafeStatus() *NetcafeSessionStatus {
	return &NetcafeSessionStatus{
		Active:               false,
		BaselineCFGInventory: []string{},
		AddedCFGFiles:        []string{},
	}
}

func normalizeNetcafeStatus(st *NetcafeSessionStatus) {
	if st.BaselineCFGInventory == nil {
		st.BaselineCFGInventory = []string{}
	}
	if st.AddedCFGFiles == nil {
		st.AddedCFGFiles = []string{}
	}
}

func readNetcafeSessionStatus(bp string) (*NetcafeSessionStatus, error) {
	sessionDir := filepath.Join(bp, netcafeSessionDirName)
	metaPath := filepath.Join(sessionDir, netcafeSessionMetaFile)

	if _, err := atomicfile.LstatNoSymlink(sessionDir); err != nil {
		if os.IsNotExist(err) {
			return emptyNetcafeStatus(), nil
		}
		if errors.Is(err, atomicfile.ErrSymlinkRejected) {
			return nil, fmt.Errorf("检测到异常符号链接网吧会话目录: %w", err)
		}
		return nil, err
	}

	if _, err := atomicfile.LstatNoSymlink(metaPath); err != nil {
		if os.IsNotExist(err) {
			return emptyNetcafeStatus(), nil
		}
		return nil, err
	}

	data, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, fmt.Errorf("读取网吧会话状态失败: %w", err)
	}
	var st NetcafeSessionStatus
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("解析网吧会话 session.json 失败: %w", err)
	}
	normalizeNetcafeStatus(&st)
	return &st, nil
}

func writeNetcafeSessionStatus(sessionDir string, st *NetcafeSessionStatus) error {
	normalizeNetcafeStatus(st)
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化网吧会话状态失败: %w", err)
	}
	if _, err := atomicfile.Write(filepath.Join(sessionDir, netcafeSessionMetaFile), data, atomicfile.Options{}); err != nil {
		return fmt.Errorf("写入网吧会话 session.json 失败: %w", err)
	}
	return nil
}

// GetNetcafeSessionStatus reads persisted session state from <backupPath>/netcafe_session/session.json.
func (s *Service) GetNetcafeSessionStatus() (*NetcafeSessionStatus, error) {
	bp, err := s.backupPath()
	if err != nil {
		return nil, err
	}
	unlock := lockBackupPath(bp)
	defer unlock()

	return readNetcafeSessionStatus(bp)
}

var errTargetIsDir = errors.New("目标路径是目录而非常规文件")

func resolveContainedRelFileNoSymlink(baseDir, relSlash string) (string, error) {
	clean := filepath.ToSlash(filepath.Clean(strings.ReplaceAll(strings.TrimSpace(relSlash), "\\", "/")))
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("非法相对路径: %q", relSlash)
	}
	segments := strings.Split(clean, "/")
	curDir := baseDir
	for i, seg := range segments {
		nextPath, rel, err := atomicfile.ResolveSingleChild(curDir, seg)
		if err != nil || rel != seg {
			return "", fmt.Errorf("路径越界: %s", relSlash)
		}
		fi, lstatErr := atomicfile.LstatNoSymlink(nextPath)
		if lstatErr != nil {
			return "", lstatErr
		}
		isLast := i == len(segments)-1
		if !isLast && !fi.IsDir() {
			return "", fmt.Errorf("中间路径不是目录: %s", relSlash)
		}
		if isLast && fi.IsDir() {
			return "", fmt.Errorf("%w: %s", errTargetIsDir, relSlash)
		}
		curDir = nextPath
	}
	return curDir, nil
}

func pruneEmptyCreatedSubdirs(cfgDir string, relSlash string, baselineDirs map[string]bool) {
	clean := filepath.ToSlash(filepath.Clean(strings.ReplaceAll(relSlash, "\\", "/")))
	for {
		idx := strings.LastIndex(clean, "/")
		if idx <= 0 {
			break
		}
		clean = clean[:idx]
		if baselineDirs[strings.ToLower(clean)] {
			break
		}
		// Walk segment-by-segment using ResolveSingleChild + LstatNoSymlink.
		segments := strings.Split(clean, "/")
		curDir := cfgDir
		valid := true
		for _, seg := range segments {
			nextPath, rel, err := atomicfile.ResolveSingleChild(curDir, seg)
			if err != nil || rel != seg {
				valid = false
				break
			}
			fi, lstatErr := atomicfile.LstatNoSymlink(nextPath)
			if lstatErr != nil || !fi.IsDir() {
				valid = false
				break
			}
			curDir = nextPath
		}
		if !valid {
			break
		}
		entries, err := os.ReadDir(curDir)
		if err != nil || len(entries) > 0 {
			break
		}
		atomicfile.ClearReadOnlyTree(curDir)
		if err := os.Remove(curDir); err != nil {
			break
		}
	}
}

func collectParentDirs(relFiles []string) map[string]bool {
	dirs := make(map[string]bool)
	for _, f := range relFiles {
		cur := filepath.ToSlash(filepath.Clean(strings.ReplaceAll(f, "\\", "/")))
		for {
			idx := strings.LastIndex(cur, "/")
			if idx <= 0 {
				break
			}
			cur = cur[:idx]
			dirs[strings.ToLower(cur)] = true
		}
	}
	return dirs
}

// EnterNetcafeSession snapshots the host machine's baseline (target account 730/, game/csgo/cfg/
// files + full filename inventory, and launch_options) into <backupPath>/netcafe_session/, then
// applies the user's configuration from either a validated portable ZIP package or an existing
// local/remote backup source.
func (s *Service) EnterNetcafeSession(req EnterNetcafeRequest) (*NetcafeSessionStatus, error) {
	bp, err := s.backupPath()
	if err != nil {
		return nil, err
	}
	sp, err := s.steamPath()
	if err != nil {
		return nil, err
	}

	unlock := lockBackupPath(bp)
	defer unlock()

	existing, err := readNetcafeSessionStatus(bp)
	if err != nil {
		return nil, err
	}
	if existing.Active {
		return nil, fmt.Errorf("%w: 会话 [%s] 正在进行中，请先退出并还原当前会话", ErrNetcafeSessionActive, existing.SessionID)
	}

	targetAccountID, err := validateAccountID(req.TargetAccountID)
	if err != nil {
		return nil, fmt.Errorf("目标账号无效: %w", err)
	}

	sourceType := strings.ToLower(strings.TrimSpace(req.SourceType))
	zipPath := strings.TrimSpace(req.ZipPath)
	sourceBackupID := strings.TrimSpace(req.SourceBackupID)
	if sourceType == "" {
		if zipPath != "" {
			sourceType = NetcafeSourceZip
		} else if sourceBackupID != "" {
			sourceType = NetcafeSourceBackup
		}
	}
	switch sourceType {
	case NetcafeSourceZip:
		if zipPath == "" {
			return nil, errors.New("使用便携包进入网吧模式时必须指定 ZIP 文件路径")
		}
	case NetcafeSourceBackup:
		if sourceBackupID == "" {
			return nil, errors.New("使用已有备份进入网吧模式时必须指定备份源 ID")
		}
		if _, err := validateAccountID(sourceBackupID); err != nil {
			return nil, fmt.Errorf("备份源 ID 无效: %w", err)
		}
	default:
		return nil, fmt.Errorf("不支持的网吧配置来源类型: %q（仅支持 zip 或 backup）", req.SourceType)
	}

	// Default behavior when none of the Apply* booleans are set: apply 730/ and game CFG
	// whenever present in the source, keeping launch_options opt-in for Steam-closed safety.
	explicitAny := req.ApplyUserdata730 || req.ApplyGameCFG || req.ApplyLaunchOptions
	want730 := !explicitAny || req.ApplyUserdata730
	wantCFG := !explicitAny || req.ApplyGameCFG
	wantLO := req.ApplyLaunchOptions

	if wantLO {
		if err := s.requireSteamClosed("应用网吧会话启动项"); err != nil {
			return nil, err
		}
	}

	cfgDir, cfgErr := s.cfgDir()
	if wantCFG && cfgErr != nil {
		// Allow proceeding if source turns out to have no cfg/ (validated below).
		cfgDir = ""
	}

	// Stage source payload (validates portable ZIP SHA-256 + Zip-Slip BEFORE touching host files).
	var (
		source730Dir      string
		sourceCFGDir      string
		hasSrc730         bool
		hasSrcCFG         bool
		sourceLO          string
		sourceLOCaptured  bool
		sourceLabel       string
		sourceID          string
		tempImportedID    string
		cleanupTempImport bool
	)

	defer func() {
		if cleanupTempImport && tempImportedID != "" && s.backupSvc != nil {
			_ = s.backupSvc.DeleteRemoteBackup(tempImportedID)
		}
	}()

	if sourceType == NetcafeSourceZip {
		unpacked, unpackErr := lan.UnpackValidatedPackage(zipPath, bp, "网吧临时导入")
		if unpackErr != nil {
			return nil, fmt.Errorf("校验并解包便携配置包失败: %w", unpackErr)
		}
		tempImportedID = unpacked.AccountID
		cleanupTempImport = true
		sourceID = unpacked.AccountID
		sourceLabel = strings.TrimSpace(unpacked.SourceName)
		if sourceLabel == "" {
			sourceLabel = filepath.Base(zipPath)
		}

		cand730 := filepath.Join(unpacked.DestDir, "730")
		if fi, statErr := os.Stat(cand730); statErr == nil && fi.IsDir() {
			source730Dir = cand730
			hasSrc730 = true
		}
		candCFG := filepath.Join(unpacked.DestDir, "cfg")
		if fi, statErr := os.Stat(candCFG); statErr == nil && fi.IsDir() {
			sourceCFGDir = candCFG
			hasSrcCFG = true
		}
		sourceLO, sourceLOCaptured = backup.LoadMirrorLaunchOptions(bp, tempImportedID)
	} else {
		backupRoot := filepath.Join(bp, "userdata_backup")
		absSourceDir, relSource, resolveErr := atomicfile.ResolveSingleChild(backupRoot, sourceBackupID)
		if resolveErr != nil || relSource != sourceBackupID {
			return nil, fmt.Errorf("非法的备份源路径: %s", sourceBackupID)
		}
		sourceID = sourceBackupID
		sourceLabel = sourceBackupID

		cand730 := filepath.Join(absSourceDir, "730")
		if fi, statErr := os.Stat(cand730); statErr == nil && fi.IsDir() {
			source730Dir = cand730
			hasSrc730 = true
		}
		if strings.HasPrefix(sourceBackupID, "remote_") {
			candCFG := filepath.Join(absSourceDir, "cfg")
			if fi, statErr := os.Stat(candCFG); statErr == nil && fi.IsDir() {
				sourceCFGDir = candCFG
				hasSrcCFG = true
			}
		} else {
			candCFG := filepath.Join(bp, "cs2_cfg")
			if fi, statErr := os.Stat(candCFG); statErr == nil && fi.IsDir() {
				sourceCFGDir = candCFG
				hasSrcCFG = true
			}
		}
		sourceLO, sourceLOCaptured = backup.LoadMirrorLaunchOptions(bp, sourceBackupID)
	}

	apply730 := want730 && hasSrc730
	applyCFG := wantCFG && hasSrcCFG
	applyLO := wantLO && sourceLOCaptured

	if applyCFG && cfgDir == "" {
		return nil, fmt.Errorf("无法定位 CS2 game/csgo/cfg 目录: %w", cfgErr)
	}
	if !apply730 && !applyCFG && !applyLO {
		return nil, errors.New("所选来源中未找到可应用的 730 配置、游戏 CFG 或启动项")
	}

	// Prepare clean netcafe_session directory.
	sessionDir, _, err := atomicfile.ResolveSingleChild(bp, netcafeSessionDirName)
	if err != nil {
		return nil, fmt.Errorf("解析网吧会话目录失败: %w", err)
	}
	if _, lstatErr := atomicfile.LstatNoSymlink(sessionDir); lstatErr == nil {
		atomicfile.ClearReadOnlyTree(sessionDir)
		if err := retryTransientRemoveAll(sessionDir, func(p string) error {
			return os.RemoveAll(p)
		}); err != nil {
			return nil, fmt.Errorf("清理残留网吧会话目录失败: %w", err)
		}
	} else if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
		return nil, fmt.Errorf("拒绝使用符号链接网吧会话目录: %s", sessionDir)
	}

	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建网吧会话目录失败: %w", err)
	}

	cleanupSessionDir := true
	defer func() {
		if cleanupSessionDir {
			atomicfile.ClearReadOnlyTree(sessionDir)
			_ = os.RemoveAll(sessionDir)
		}
	}()

	now := s.now()
	status := &NetcafeSessionStatus{
		Active:               true,
		SessionID:            "netcafe_" + now.Format("20060102_150405"),
		TargetAccountID:      targetAccountID,
		SourceType:           sourceType,
		SourceLabel:          sourceLabel,
		SourceID:             sourceID,
		TempImportedSourceID: tempImportedID,
		StartedAt:            now.Format(time.RFC3339),
		BaselineCFGInventory: []string{},
		AddedCFGFiles:        []string{},
	}

	// 1. Capture original machine 730 baseline (excluding Steam Cloud metadata & symlinks).
	live730Dir := filepath.Join(sp, "userdata", targetAccountID, "730")
	if fi, statErr := atomicfile.LstatNoSymlink(live730Dir); statErr == nil && fi.IsDir() {
		status.BaselineHad730 = true
		liveVideo := filepath.Join(live730Dir, "local", "cfg", sceneVideoFilename)
		if _, vErr := os.Stat(liveVideo); vErr == nil {
			status.BaselineVideoReadOnly, _ = atomicfile.IsReadOnly(liveVideo)
		}
		baseline730 := filepath.Join(sessionDir, netcafeBaseline730Dir)
		if err := backup.CopyDirExcludingCloud(live730Dir, baseline730); err != nil {
			return nil, fmt.Errorf("备份网吧原机 730 基线失败: %w", err)
		}
	} else if errors.Is(statErr, atomicfile.ErrSymlinkRejected) {
		return nil, fmt.Errorf("拒绝操作符号链接 730 目录: %w", statErr)
	}

	// 2. Capture original machine game/csgo/cfg baseline + full relative filename inventory.
	baselineCFGSet := make(map[string]bool)
	if cfgDir != "" {
		if fi, statErr := os.Stat(cfgDir); statErr == nil && fi.IsDir() {
			status.BaselineHadCFG = true
			baselineCFG := filepath.Join(sessionDir, netcafeBaselineCFGDir)
			if err := os.MkdirAll(baselineCFG, 0o755); err != nil {
				return nil, fmt.Errorf("创建原机 CFG 基线目录失败: %w", err)
			}
			walkErr := filepath.WalkDir(cfgDir, func(p string, d fs.DirEntry, wErr error) error {
				if wErr != nil {
					return wErr
				}
				if d.Type()&os.ModeSymlink != 0 || d.IsDir() {
					return nil
				}
				rel, relErr := filepath.Rel(cfgDir, p)
				if relErr != nil || rel == "." {
					return relErr
				}
				relSlash := filepath.ToSlash(rel)
				status.BaselineCFGInventory = append(status.BaselineCFGInventory, relSlash)
				baselineCFGSet[strings.ToLower(relSlash)] = true
				return backup.CopyFile(p, filepath.Join(baselineCFG, rel))
			})
			if walkErr != nil {
				return nil, fmt.Errorf("备份网吧原机游戏 CFG 基线失败: %w", walkErr)
			}
			sort.Strings(status.BaselineCFGInventory)
		}
	}

	// 3. Capture original launch options for target account (read-only).
	loMgr := steam.NewLaunchOptionsManager(sp)
	if rawPrevLO, loErr := loMgr.GetLaunchOptions(targetAccountID); loErr == nil {
		status.BaselineLaunchOptions = steam.SanitizeLaunchOptions(rawPrevLO)
	}

	// Pre-compute newly introduced CFG filenames and persist session.json BEFORE mutating live files
	// so even an abrupt crash/restart keeps a complete rollback baseline.
	var cfgFilesToCopy []string
	if applyCFG {
		walkErr := filepath.WalkDir(sourceCFGDir, func(p string, d fs.DirEntry, wErr error) error {
			if wErr != nil {
				return wErr
			}
			if d.Type()&os.ModeSymlink != 0 || d.IsDir() {
				return nil
			}
			rel, relErr := filepath.Rel(sourceCFGDir, p)
			if relErr != nil || rel == "." {
				return relErr
			}
			relSlash := filepath.ToSlash(rel)
			cfgFilesToCopy = append(cfgFilesToCopy, relSlash)
			if !baselineCFGSet[strings.ToLower(relSlash)] {
				status.AddedCFGFiles = append(status.AddedCFGFiles, relSlash)
			}
			return nil
		})
		if walkErr != nil {
			return nil, fmt.Errorf("扫描待应用的网吧 CFG 文件失败: %w", walkErr)
		}
		sort.Strings(cfgFilesToCopy)
		sort.Strings(status.AddedCFGFiles)
	}

	// Persist mutation intent BEFORE wiping host 730/ or modifying live files so that even
	// a mid-flight failure or abrupt crash still lets ExitNetcafeSession restore the host baseline.
	status.AppliedUserdata730 = apply730
	if err := writeNetcafeSessionStatus(sessionDir, status); err != nil {
		return nil, err
	}

	// Once session.json is written and live mutation starts, keep sessionDir on disk even if
	// a mid-flight error occurs so ExitNetcafeSession can still restore the machine baseline.
	cleanupSessionDir = false
	cleanupTempImport = false

	// 4. Apply user's 730/ configuration (preserving Steam Cloud files).
	if apply730 {
		if fi, lstatErr := atomicfile.LstatNoSymlink(live730Dir); lstatErr != nil {
			if !os.IsNotExist(lstatErr) {
				return nil, fmt.Errorf("校验目标 730 目录失败: %w", lstatErr)
			}
			if err := os.MkdirAll(live730Dir, 0o755); err != nil {
				return nil, fmt.Errorf("创建目标 730 目录失败: %w", err)
			}
		} else if !fi.IsDir() {
			return nil, fmt.Errorf("目标 730 路径不是目录: %s", live730Dir)
		}
		if _, lstatErr := atomicfile.LstatNoSymlink(live730Dir); lstatErr != nil {
			return nil, fmt.Errorf("校验目标 730 目录失败: %w", lstatErr)
		}
		if err := clearDirPreservingCloud(live730Dir); err != nil {
			return nil, fmt.Errorf("清理原机 730 配置失败: %w", err)
		}
		if err := backup.CopyDirExcludingCloud(source730Dir, live730Dir); err != nil {
			return nil, fmt.Errorf("写入个人 730 配置失败: %w", err)
		}
	}

	// 5. Apply user's game/csgo/cfg/ files.
	if applyCFG && len(cfgFilesToCopy) > 0 {
		if err := os.MkdirAll(cfgDir, 0o755); err != nil {
			return nil, fmt.Errorf("创建目标游戏 CFG 目录失败: %w", err)
		}
		for _, relSlash := range cfgFilesToCopy {
			srcFile := filepath.Join(sourceCFGDir, filepath.FromSlash(relSlash))
			dstFile := filepath.Join(cfgDir, filepath.FromSlash(relSlash))
			if err := backup.CopyFile(srcFile, dstFile); err != nil {
				return nil, fmt.Errorf("写入网吧临时 CFG [%s] 失败: %w", relSlash, err)
			}
			status.AppliedCFGCount++
		}
	}

	// 6. Apply user's Launch Options (Steam-closed already verified upfront).
	// Persist LaunchOptionsModified intent BEFORE mutating localconfig.vdf so a mid-flight failure
	// still ensures ExitNetcafeSession restores BaselineLaunchOptions.
	if applyLO {
		if sourceLO != status.BaselineLaunchOptions {
			status.LaunchOptionsModified = true
			status.AppliedLaunchOptions = sourceLO
			if err := writeNetcafeSessionStatus(sessionDir, status); err != nil {
				return nil, err
			}
			if err := loMgr.SetLaunchOptions(targetAccountID, sourceLO); err != nil {
				return nil, fmt.Errorf("写入网吧会话启动项失败: %w", err)
			}
		}
	}

	// Persist final applied metadata.
	if err := writeNetcafeSessionStatus(sessionDir, status); err != nil {
		return nil, err
	}

	return status, nil
}

// ExitNetcafeSession restores the original machine baseline (730/ preserving Steam Cloud metadata,
// original game/csgo/cfg/ files, and launch_options when modified), deletes ONLY CFG files added
// during the netcafe session (strictly guarded by ResolveSingleChild + LstatNoSymlink), optionally
// removes any temporary imported remote_* archive, and removes <backupPath>/netcafe_session/.
func (s *Service) ExitNetcafeSession(req ExitNetcafeRequest) (*ExitNetcafeResult, error) {
	bp, err := s.backupPath()
	if err != nil {
		return nil, err
	}
	sp, err := s.steamPath()
	if err != nil {
		return nil, err
	}

	unlock := lockBackupPath(bp)
	defer unlock()

	status, err := readNetcafeSessionStatus(bp)
	if err != nil {
		return nil, err
	}
	if !status.Active {
		return nil, ErrNoActiveNetcafeSession
	}

	targetAccountID, err := validateAccountID(status.TargetAccountID)
	if err != nil {
		return nil, fmt.Errorf("会话记录中的账号 ID 无效: %w", err)
	}

	shouldRestoreLO := status.LaunchOptionsModified && !req.SkipLaunchOptions
	if shouldRestoreLO {
		if err := s.requireSteamClosed("还原网吧会话前的启动项"); err != nil {
			return nil, err
		}
	}

	sessionDir, _, err := atomicfile.ResolveSingleChild(bp, netcafeSessionDirName)
	if err != nil {
		return nil, fmt.Errorf("解析网吧会话目录失败: %w", err)
	}
	if _, err := atomicfile.LstatNoSymlink(sessionDir); err != nil {
		return nil, fmt.Errorf("校验网吧会话目录失败: %w", err)
	}

	res := &ExitNetcafeResult{
		SessionID:        status.SessionID,
		TargetAccountID:  targetAccountID,
		RestoredCFGFiles: []string{},
		DeletedCFGFiles:  []string{},
		Warnings:         []string{},
	}

	// 1. Restore original machine 730/ (always preserving remotecache.vdf and *_lastclouded).
	// Also restore whenever BaselineHad730 and baseline_730 exists on disk, so even a mid-flight
	// crash/failure before session.json was finalized never skips restoring or loses host 730/.
	baseline730 := filepath.Join(sessionDir, netcafeBaseline730Dir)
	baseline730Exists := false
	if status.BaselineHad730 {
		if fi, statErr := atomicfile.LstatNoSymlink(baseline730); statErr == nil && fi.IsDir() {
			baseline730Exists = true
		}
	}
	if status.AppliedUserdata730 || baseline730Exists {
		live730Dir := filepath.Join(sp, "userdata", targetAccountID, "730")
		if fi, lstatErr := atomicfile.LstatNoSymlink(live730Dir); lstatErr != nil {
			if !os.IsNotExist(lstatErr) {
				return nil, fmt.Errorf("校验网吧目标 730 目录失败: %w", lstatErr)
			}
		} else if !fi.IsDir() {
			return nil, fmt.Errorf("网吧目标 730 路径不是目录: %s", live730Dir)
		} else if err := clearDirPreservingCloud(live730Dir); err != nil {
			return nil, fmt.Errorf("清理网吧临时 730 文件失败: %w", err)
		}
		if baseline730Exists {
			if err := os.MkdirAll(live730Dir, 0o755); err != nil {
				return nil, fmt.Errorf("创建原机 730 目录失败: %w", err)
			}
			if err := backup.CopyDirExcludingCloud(baseline730, live730Dir); err != nil {
				return nil, fmt.Errorf("还原网吧原机 730 基线失败: %w", err)
			}
			if status.BaselineVideoReadOnly {
				liveVideo := filepath.Join(live730Dir, "local", "cfg", sceneVideoFilename)
				if _, vErr := os.Stat(liveVideo); vErr == nil {
					_ = atomicfile.SetReadOnly(liveVideo, true)
				}
			}
		}
		res.RestoredUserdata730 = true
	}

	// 2. Restore original game/csgo/cfg/ files and erase ONLY newly introduced CFG files.
	cfgDir, cfgErr := s.cfgDir()
	if cfgErr == nil && cfgDir != "" {
		baselineSet := make(map[string]bool, len(status.BaselineCFGInventory))
		for _, rel := range status.BaselineCFGInventory {
			baselineSet[strings.ToLower(filepath.ToSlash(rel))] = true
		}
		baselineParentDirs := collectParentDirs(status.BaselineCFGInventory)

		// Collect candidate newly introduced CFG files (both recorded AddedCFGFiles and any
		// regular files created inside cfgDir during the session that were not in baseline).
		toDeleteMap := make(map[string]string) // lower(relSlash) -> relSlash
		for _, added := range status.AddedCFGFiles {
			norm := filepath.ToSlash(filepath.Clean(strings.ReplaceAll(added, "\\", "/")))
			lower := strings.ToLower(norm)
			if !baselineSet[lower] {
				toDeleteMap[lower] = norm
			}
		}
		if status.BaselineHadCFG {
			_ = filepath.WalkDir(cfgDir, func(p string, d fs.DirEntry, wErr error) error {
				if wErr != nil || d.IsDir() {
					return nil
				}
				rel, relErr := filepath.Rel(cfgDir, p)
				if relErr != nil || rel == "." {
					return nil
				}
				norm := filepath.ToSlash(rel)
				lower := strings.ToLower(norm)
				if !baselineSet[lower] {
					toDeleteMap[lower] = norm
				}
				return nil
			})
		}

		toDeleteList := make([]string, 0, len(toDeleteMap))
		for _, rel := range toDeleteMap {
			toDeleteList = append(toDeleteList, rel)
		}
		sort.Strings(toDeleteList)

		for _, relSlash := range toDeleteList {
			absFile, resolveErr := resolveContainedRelFileNoSymlink(cfgDir, relSlash)
			if resolveErr != nil {
				if os.IsNotExist(resolveErr) {
					continue
				}
				if errors.Is(resolveErr, atomicfile.ErrSymlinkRejected) {
					res.Warnings = append(res.Warnings, fmt.Sprintf("跳过符号链接文件，未删除: %s", relSlash))
					continue
				}
				if errors.Is(resolveErr, errTargetIsDir) {
					res.Warnings = append(res.Warnings, fmt.Sprintf("跳过目录路径（非常规文件），未删除: %s", relSlash))
					continue
				}
				return nil, fmt.Errorf("校验待清理 CFG 文件 [%s] 失败: %w", relSlash, resolveErr)
			}
			_ = atomicfile.SetReadOnly(absFile, false)
			if err := os.Remove(absFile); err != nil && !os.IsNotExist(err) {
				return nil, fmt.Errorf("删除网吧临时 CFG [%s] 失败: %w", relSlash, err)
			}
			res.DeletedCFGFiles = append(res.DeletedCFGFiles, relSlash)
			pruneEmptyCreatedSubdirs(cfgDir, relSlash, baselineParentDirs)
		}

		// Restore every original baseline CFG file back to its exact pre-session content.
		baselineCFGDir := filepath.Join(sessionDir, netcafeBaselineCFGDir)
		if status.BaselineHadCFG {
			if fi, statErr := os.Stat(baselineCFGDir); statErr == nil && fi.IsDir() {
				walkErr := filepath.WalkDir(baselineCFGDir, func(p string, d fs.DirEntry, wErr error) error {
					if wErr != nil {
						return wErr
					}
					if d.Type()&os.ModeSymlink != 0 || d.IsDir() {
						return nil
					}
					rel, relErr := filepath.Rel(baselineCFGDir, p)
					if relErr != nil || rel == "." {
						return relErr
					}
					dstFile := filepath.Join(cfgDir, rel)
					if err := backup.CopyFile(p, dstFile); err != nil {
						return fmt.Errorf("还原原机 CFG [%s] 失败: %w", filepath.ToSlash(rel), err)
					}
					res.RestoredCFGFiles = append(res.RestoredCFGFiles, filepath.ToSlash(rel))
					return nil
				})
				if walkErr != nil {
					return nil, walkErr
				}
				sort.Strings(res.RestoredCFGFiles)
			}
		}
	} else if status.AppliedCFGCount > 0 || status.BaselineHadCFG {
		return nil, fmt.Errorf("无法定位 CS2 game/csgo/cfg 目录以还原基线: %w", cfgErr)
	}

	// 3. Restore original launch options if modified during the session.
	if shouldRestoreLO {
		loMgr := steam.NewLaunchOptionsManager(sp)
		if err := loMgr.SetLaunchOptions(targetAccountID, status.BaselineLaunchOptions); err != nil {
			return nil, fmt.Errorf("还原原机启动项失败: %w", err)
		}
		res.RestoredLaunchOptions = true
		res.RestoredLaunchOptionsValue = status.BaselineLaunchOptions
	} else if status.LaunchOptionsModified && req.SkipLaunchOptions {
		res.Warnings = append(res.Warnings, "已按要求跳过启动项还原，请关闭 Steam 后手动核对启动项")
	}

	// 4. Optionally delete temporary imported remote_* trace directory created during Enter.
	if req.DeleteTempImport && status.TempImportedSourceID != "" {
		if delErr := s.backupSvc.DeleteRemoteBackup(status.TempImportedSourceID); delErr != nil {
			if !strings.Contains(delErr.Error(), "不存在") {
				res.Warnings = append(res.Warnings, fmt.Sprintf("清理临时导入包 [%s] 失败: %v", status.TempImportedSourceID, delErr))
			}
		} else {
			res.DeletedTempImportID = status.TempImportedSourceID
		}
	}

	// 5. Remove <backupPath>/netcafe_session/ safely via LstatNoSymlink + ClearReadOnlyTree + bounded retry.
	if _, lstatErr := atomicfile.LstatNoSymlink(sessionDir); lstatErr != nil {
		if !os.IsNotExist(lstatErr) {
			return nil, fmt.Errorf("校验待删除网吧会话目录失败: %w", lstatErr)
		}
	} else {
		atomicfile.ClearReadOnlyTree(sessionDir)
		if err := retryTransientRemoveAll(sessionDir, func(p string) error {
			return os.RemoveAll(p)
		}); err != nil {
			return nil, fmt.Errorf("删除网吧会话目录失败: %w", err)
		}
	}

	return res, nil
}
