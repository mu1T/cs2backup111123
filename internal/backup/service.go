package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
	"cs2backup/internal/store"
)

// Service provides userdata and CS2 game configuration backup and restore functionality.
type Service struct {
	mu           sync.RWMutex
	accountLocks sync.Map // accountID (string) -> *sync.Mutex
	configDir    string
	cfgStore     *store.ConfigStore
	steamPath    string
	lastSteamSeq uint64
	backupPath   string
	// cs2Path 是用户手动指定的 game/csgo/cfg；空串表示交给自动探测。
	// 一台机器装多份 CS2、或游戏不在 Steam 默认库时用它兜底。
	cs2Path string
	// retentionLimit 是每个账号保留的历史版本数，<=0 表示不清理。
	retentionLimit int
}

// lockAccount acquires a per-account mutex to serialize write operations on the same account
// without blocking operations on different accounts.
func (s *Service) lockAccount(accountID string) func() {
	if accountID == "" {
		return func() {}
	}
	actual, _ := s.accountLocks.LoadOrStore(accountID, &sync.Mutex{})
	mu := actual.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// baseDirForConfig returns the application root corresponding to configDir.
// When configDir ends with "config" (e.g. D:\Apps\CS2Backup\config), its parent is the app root;
// otherwise (e.g. a dedicated test TempDir), configDir itself serves as the root.
func baseDirForConfig(configDir string) string {
	clean := filepath.Clean(configDir)
	if strings.EqualFold(filepath.Base(clean), "config") {
		return filepath.Dir(clean)
	}
	return clean
}

// DefaultBackupPath derives the default backup repository directory from configDir.
func DefaultBackupPath(configDir string) string {
	if strings.TrimSpace(configDir) == "" {
		return "backup"
	}
	return filepath.Join(baseDirForConfig(configDir), "backup")
}

// NewService creates a new backup Service initialized with saved configuration if available.
func NewService(configDir string, cacheMgr *steam.CacheManager) (*Service, error) {
	var cfgStore *store.ConfigStore
	if cacheMgr != nil {
		cfgStore = cacheMgr.ConfigStore()
	}
	return NewServiceWithStore(configDir, cfgStore)
}

// NewServiceWithStore creates a new backup Service sharing a unified ConfigStore.
func NewServiceWithStore(configDir string, cfgStore *store.ConfigStore) (*Service, error) {
	if strings.TrimSpace(configDir) == "" {
		configDir = "config"
	}
	configDir = filepath.Clean(configDir)

	svc := &Service{
		configDir:      configDir,
		cfgStore:       cfgStore,
		retentionLimit: DefaultRetentionLimit,
	}

	defaultBackup := DefaultBackupPath(configDir)
	if cfgStore != nil {
		svc.steamPath = cfgStore.GetSteamPath()
		svc.lastSteamSeq = cfgStore.SteamPathSeq()
		svc.cs2Path = cfgStore.GetCS2Path()
		if n := cfgStore.GetBackupRetention(); n != nil {
			if *n < 0 {
				svc.retentionLimit = 0
			} else {
				svc.retentionLimit = *n
			}
		}
		savedBackup := strings.TrimSpace(cfgStore.GetBackupPath())
		if savedBackup != "" {
			if filepath.IsAbs(savedBackup) {
				svc.backupPath = filepath.Clean(savedBackup)
			} else {
				svc.backupPath = filepath.Join(baseDirForConfig(configDir), savedBackup)
			}
		} else {
			svc.backupPath = defaultBackup
		}
	} else {
		svc.backupPath = defaultBackup
	}

	return svc, nil
}

// effectiveSteamPath returns the current Steam path, observing live updates written
// to the shared ConfigStore (e.g. Steam auto-detection) without requiring manual mirroring.
func (s *Service) effectiveSteamPath() string {
	s.mu.RLock()
	sp := s.steamPath
	cs := s.cfgStore
	lastSeq := s.lastSteamSeq
	s.mu.RUnlock()

	if cs != nil && cs.SteamPathSeq() != lastSeq {
		if storePath := strings.TrimSpace(cs.GetSteamPath()); storePath != "" {
			return filepath.Clean(storePath)
		}
	}
	return sp
}

// GetBackupPath returns the active backup repository path.
func (s *Service) GetBackupPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.backupPath
}

// SetBackupPath validates, creates if needed, and persists the backup repository path.
func (s *Service) SetBackupPath(path string) error {
	if path == "" {
		return errors.New("backup path cannot be empty")
	}

	cleanPath := filepath.Clean(path)
	if err := os.MkdirAll(cleanPath, 0755); err != nil {
		return fmt.Errorf("failed to create backup directory %s: %w", cleanPath, err)
	}

	s.mu.Lock()
	s.backupPath = cleanPath
	cfgStore := s.cfgStore
	s.mu.Unlock()

	if cfgStore != nil {
		return cfgStore.SetBackupPath(cleanPath)
	}
	return nil
}

// GetSteamPath returns the currently configured Steam path.
func (s *Service) GetSteamPath() string {
	return s.effectiveSteamPath()
}

// SetSteamPath updates the Steam installation path used for operations.
func (s *Service) SetSteamPath(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(path) == "" {
		s.steamPath = ""
	} else {
		s.steamPath = filepath.Clean(path)
	}
	if s.cfgStore != nil {
		s.lastSteamSeq = s.cfgStore.SteamPathSeq()
	}
}

// GetCS2Path returns the manually configured CS2 cfg directory, or "" when auto-detecting.
func (s *Service) GetCS2Path() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cs2Path
}

// SetCS2Path 手动指定 CS2 的配置目录。
//
// 接受任意层级（CS2 安装目录 / Counter-Strike Global Offensive / game/csgo / cfg 都行），
// 内部归一成 game/csgo/cfg 再存。传空串表示恢复自动探测。
func (s *Service) SetCS2Path(raw string) error {
	trimmed := strings.TrimSpace(raw)

	if trimmed == "" {
		s.mu.Lock()
		s.cs2Path = ""
		cfgStore := s.cfgStore
		s.mu.Unlock()
		if cfgStore != nil {
			return cfgStore.SetCS2Path("")
		}
		return nil
	}

	normalized, err := NormalizeCS2CFGPath(trimmed)
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.cs2Path = normalized
	cfgStore := s.cfgStore
	s.mu.Unlock()

	if cfgStore != nil {
		return cfgStore.SetCS2Path(normalized)
	}
	return nil
}

// GetCS2CFGPath locates the CS2 game cfg directory based on the configured Steam installation.
//
// 手动指定优先；没指定时按 Steam 安装目录自动探测（会读 libraryfolders.vdf，
// 能覆盖游戏装在非默认库的情况）。
func (s *Service) GetCS2CFGPath() (string, error) {
	sp := s.effectiveSteamPath()
	s.mu.RLock()
	manual := s.cs2Path
	s.mu.RUnlock()

	if manual != "" {
		// 手动路径可能因为盘符变化 / 目录被删而失效，给一句能直接照做的提示，
		// 而不是让后续读写报一个看不懂的错。
		if fi, err := os.Stat(manual); err != nil || !fi.IsDir() {
			return "", fmt.Errorf("自定义的 CS2 配置目录已不存在：%s，请在「路径设置」里重新选择", manual)
		}
		return manual, nil
	}

	if sp == "" {
		return "", errors.New("steam installation path is not set")
	}

	return DetectCS2CFGPath(sp)
}

// BackupUser 为一个账号创建一个带时间戳的历史版本，并把镜像刷新到该版本。
//
// 以前是「先 RemoveAll 再 CopyDir」的单份覆盖：用户点第二次备份，第一次的状态
// 就没了。现在走快照的存储（时间戳版本 + 哈希去重 + 硬链接），顺带把
// userdata_backup 镜像刷新到最新——镜像路径保持不变，因为 GetBackedUpAccounts
// 和局域网打包都还指着它。
//
// 代价：备份现在要算一遍 SHA-256，比纯复制慢一点，换来的是第二次备份不再覆盖
// 第一次。ADR 0002 关心的内存占用没有变化（哈希是流式的）。
func (s *Service) BackupUser(accountID string) error {
	if accountID == "" {
		return errors.New("account ID cannot be empty")
	}

	sp := s.effectiveSteamPath()
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	if sp == "" || bp == "" {
		return errors.New("steam path or backup path is not configured")
	}

	_, err := s.BackupUserWithReport(accountID)
	return err
}

// BackupUserWithReport 与 BackupUser 相同，但返回被裁剪掉的历史版本 ID。
//
// 自动删除不该弹窗打断用户，但也不能毫无痕迹——上层拿到这个列表写进日志。
func (s *Service) BackupUserWithReport(accountID string) ([]string, error) {
	dropped, _, _, err := s.BackupUserWithDetailedReport(accountID)
	return dropped, err
}

// BackupUserWithDetailedReport performs a user backup and returns dropped versions, snapshot info, and file-level changes.
func (s *Service) BackupUserWithDetailedReport(accountID string) ([]string, *SnapshotInfo, []logger.LogChange, error) {
	if accountID == "" {
		return nil, nil, nil, errors.New("account ID cannot be empty")
	}

	unlock := s.lockAccount(accountID)
	defer unlock()

	sp := s.effectiveSteamPath()
	s.mu.RLock()
	bp := s.backupPath
	keep := s.retentionLimit
	s.mu.RUnlock()

	if sp == "" || bp == "" {
		return nil, nil, nil, errors.New("steam path or backup path is not configured")
	}

	// 备注留空：备份是快捷路径，要写备注的用户走「创建快照」。
	snap, dropped, changes, err := CreateSnapshotWithDiff(sp, bp, accountID, "", keep)
	return dropped, snap, changes, err
}

// RestoreVersion 把账号还原到指定历史版本，并在还原前自动留底。
//
// 与 RestoreUser 的区别：RestoreUser 只认 userdata_backup 镜像（最新那份），
// 这个方法能回到任意一个历史版本，并且还原后会把镜像刷到该版本。
func (s *Service) RestoreVersion(accountID, versionID string) ([]string, error) {
	res, err := s.RestoreVersionSelective(accountID, versionID, nil)
	if res == nil {
		return nil, err
	}
	return res.DroppedVersions, err
}

// RestoreVersionSelective 把账号还原到指定历史版本（支持按分类选择性还原），并在还原前自动留底。
func (s *Service) RestoreVersionSelective(accountID, snapshotID string, categories []string) (*RestoreResult, error) {
	unlock := s.lockAccount(accountID)
	defer unlock()

	sp := s.effectiveSteamPath()
	s.mu.RLock()
	bp := s.backupPath
	keep := s.retentionLimit
	s.mu.RUnlock()

	if sp == "" || bp == "" {
		return nil, errors.New("steam path or backup path is not configured")
	}
	return RestoreVersionSelective(sp, bp, accountID, snapshotID, keep, categories)
}

// PreviewPrune 返回「如果现在按上限收敛，会删掉哪些版本」，一个都不删。
//
// 存量收敛要用它：用户机器上可能已经堆了远超上限的历史（这个上限是新加的），
// 直接删是破坏性的。先让他看清要删哪些、再决定。
func (s *Service) PreviewPrune(accountID string) ([]string, error) {
	s.mu.RLock()
	bp := s.backupPath
	keep := s.retentionLimit
	s.mu.RUnlock()

	if bp == "" || accountID == "" {
		return []string{}, nil
	}
	_, dropped, err := planPrune(bp, accountID, keep)
	if err != nil {
		return nil, err
	}
	return VersionIDs(dropped), nil
}

// ApplyPrune 按当前上限收敛，返回被删的版本 ID。
func (s *Service) ApplyPrune(accountID string) ([]string, error) {
	unlock := s.lockAccount(accountID)
	defer unlock()

	s.mu.RLock()
	bp := s.backupPath
	keep := s.retentionLimit
	s.mu.RUnlock()

	if bp == "" || accountID == "" {
		return []string{}, nil
	}
	return pruneSnapshots(bp, accountID, keep)
}

// GetRetentionLimit 返回每个账号保留的历史版本数。0 表示不清理。
func (s *Service) GetRetentionLimit() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.retentionLimit
}

// SetRetentionLimit 设置保留的历史版本数。0 或负数表示不清理。
//
// 只影响之后的备份：改小不会立刻删掉现有历史，等下一次备份时才收敛。
// 立刻删存量是另一件事（需要用户确认），不在这个 setter 里做。
func (s *Service) SetRetentionLimit(n int) error {
	if n < 0 {
		n = 0
	}
	s.mu.Lock()
	s.retentionLimit = n
	cfgStore := s.cfgStore
	s.mu.Unlock()

	if cfgStore != nil {
		return cfgStore.SetBackupRetention(n)
	}
	return nil
}

// RestoreUser creates a rollback snapshot of current target userdata/730,
// and copies backupPath/userdata_backup/<sourceAccountID>/730 into target userdata/730.
func (s *Service) RestoreUser(targetAccountID, sourceAccountID string) error {
	return s.RestoreUserSelective(targetAccountID, sourceAccountID, nil)
}

// RestoreUserSelective restores userdata/730 from backupPath/userdata_backup/<sourceAccountID>/730
// into target userdata/730, either in full or restricted to selected categories.
func (s *Service) RestoreUserSelective(targetAccountID, sourceAccountID string, categories []string) error {
	_, err := s.RestoreUserSelectiveWithReport(targetAccountID, sourceAccountID, categories)
	return err
}

// RestoreUserSelectiveWithReport restores userdata/730 (and captured Launch Options when selected)
// and returns file-level and semantic command/key-value changes.
func (s *Service) RestoreUserSelectiveWithReport(targetAccountID, sourceAccountID string, categories []string) (*RestoreResult, error) {
	if targetAccountID == "" {
		return nil, errors.New("target account ID cannot be empty")
	}
	if sourceAccountID == "" {
		sourceAccountID = targetAccountID
	}

	sel, err := parseRestoreSelection(categories)
	if err != nil {
		return nil, err
	}

	unlock := s.lockAccount(targetAccountID)
	defer unlock()

	sp := s.effectiveSteamPath()
	s.mu.RLock()
	bp := s.backupPath
	keep := s.retentionLimit
	s.mu.RUnlock()

	if sp == "" || bp == "" {
		return nil, errors.New("steam path or backup path is not configured")
	}

	src := filepath.Join(bp, "userdata_backup", sourceAccountID, "730")
	if fi, err := os.Stat(src); err != nil || !fi.IsDir() {
		if isValidRemoteBackupID(sourceAccountID) {
			cfgSrc := filepath.Join(bp, "userdata_backup", sourceAccountID, "cfg")
			if cfgFi, cfgErr := os.Stat(cfgSrc); cfgErr == nil && cfgFi.IsDir() {
				return nil, fmt.Errorf("远程备份 [%s] 仅包含游戏通用 CFG 配置，不含个人 Userdata (730) 数据；请前往「游戏通用 CFG」的还原版本中选择此远程备份进行还原", sourceAccountID)
			}
		}
		return nil, fmt.Errorf("恢复源不存在: %s", src)
	}

	// Capture source mirror/remote launch options BEFORE refreshing target mirror.
	srcLO, srcLOCaptured := LoadMirrorLaunchOptions(bp, sourceAccountID)

	dst := filepath.Join(sp, "userdata", targetAccountID, "730")
	var cloudStatus *steam.SteamCloudStatus
	if sel.hasAnyFileCategory {
		cloudStatus = steam.DetectSteamCloudStatus(sp, targetAccountID)
	}
	rollbackDir := filepath.Join(bp, "restore_originals", "user_730", targetAccountID)

	var restoredFiles []string
	var changes []logger.LogChange
	if sel.hasAnyFileCategory {
		restoredFiles, changes = collectRestoreChanges(src, dst, sel.selectedFiles)
	}

	var dropped []string
	filesModified := false
	// Save rollback point and automatic pre-restore snapshot of existing destination data if present.
	if fi, err := os.Stat(dst); err == nil && fi.IsDir() {
		var snapErr error
		_, dropped, snapErr = createSnapshotInternal(sp, bp, targetAccountID, preRestoreAutoSnapshotNote, keep, false)
		if snapErr != nil {
			return nil, fmt.Errorf("还原前自动历史版本留底失败，已中止: %w", snapErr)
		}
		if sel.hasAnyFileCategory {
			if _, rbErr := os.Stat(rollbackDir); rbErr == nil {
				atomicfile.ClearReadOnlyTree(rollbackDir)
				_ = os.RemoveAll(rollbackDir)
			}
			if err := CopyDir(dst, rollbackDir); err != nil {
				return nil, fmt.Errorf("failed to create rollback snapshot at %s: %w", rollbackDir, err)
			}
			filesModified = true
			if sel.isFullFiles {
				if err := clearUserdataDirPreservingCloud(dst); err != nil {
					return nil, fmt.Errorf("failed to clear destination directory %s: %w", dst, err)
				}
			}
		} else {
			atomicfile.ClearReadOnlyTree(rollbackDir)
			_ = os.RemoveAll(rollbackDir)
		}
	} else {
		atomicfile.ClearReadOnlyTree(rollbackDir)
		_ = os.RemoveAll(rollbackDir)
	}

	if sel.hasAnyFileCategory {
		if sel.isFullFiles {
			if err := CopyDirExcludingCloud(src, dst); err != nil {
				return nil, err
			}
		} else {
			if err := CopyDirFiltered(src, dst, sel.selectedFiles); err != nil {
				return nil, err
			}
		}
	}

	loRestored, loModified, loSkipped, prevLO, loChanges, loErr := applyRestoredLaunchOptions(
		sp, targetAccountID, srcLO, srcLOCaptured, sel.includeLaunchOptions,
	)
	if loErr != nil {
		return nil, loErr
	}
	changes = append(changes, loChanges...)

	_ = saveUserRollbackMetadata(bp, targetAccountID, UserRollbackMetadata{
		FilesModified:         filesModified,
		LaunchOptionsModified: loModified,
		PreviousLaunchOptions: prevLO,
	})

	// Keep userdata_backup/<target>/730 mirror in sync with the restored live state so
	// LAN sharing and change detection do not drift against stale pre-restore data.
	if sel.hasAnyFileCategory {
		legacyDst := filepath.Join(bp, "userdata_backup", targetAccountID, "730")
		if err := syncLegacyMirrorAtomic(dst, legacyDst); err != nil {
			return nil, fmt.Errorf("还原成功但刷新镜像失败: %w", err)
		}
	}
	postLO, postCaptured := captureAccountLaunchOptions(sp, targetAccountID)
	if postCaptured && mirror730Exists(bp, targetAccountID) {
		_ = writeMirrorMetadata(bp, targetAccountID, "", postLO, true)
	}

	canonical, selective := sel.resolvedResultCategories(srcLOCaptured)
	res := &RestoreResult{
		DroppedVersions:       dropped,
		Selective:             selective,
		Categories:            canonical,
		RestoredFiles:         restoredFiles,
		Changes:               changes,
		SteamCloudStatus:      cloudStatus,
		LaunchOptionsRestored: loRestored,
		LaunchOptionsSkipped:  loSkipped,
	}
	if loRestored {
		res.LaunchOptionsValue = srcLO
	}
	return res, nil
}

// BackupGameCFG backs up CS2 game configuration files according to the specified mode ("all", "custom", "selected").
// Returns the number of files backed up.
func (s *Service) BackupGameCFG(mode string, selectedFiles []string) (int, error) {
	n, _, err := s.BackupGameCFGWithReport(mode, selectedFiles)
	return n, err
}

// BackupGameCFGWithReport backs up CS2 game configuration files and returns detailed file changes.
func (s *Service) BackupGameCFGWithReport(mode string, selectedFiles []string) (int, []logger.LogChange, error) {
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return 0, nil, err
	}

	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	if bp == "" {
		return 0, nil, errors.New("backup path is not configured")
	}

	if mode != "all" && mode != "custom" && mode != "selected" {
		return 0, nil, fmt.Errorf("unknown backup mode: %s", mode)
	}

	// Pre-validate all selected paths before creating a version directory on disk
	// so traversal/escape errors fail closed without leaving empty version artifacts.
	type resolvedSelectedCFG struct {
		absPath  string
		relSlash string
	}
	var resolvedSelected []resolvedSelectedCFG
	if mode == "selected" {
		seen := make(map[string]bool, len(selectedFiles))
		for _, raw := range selectedFiles {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			absTarget, relSlash, resolveErr := resolveSelectedGameCFGPath(cfgDir, raw)
			if resolveErr != nil {
				return 0, nil, resolveErr
			}
			ext := strings.ToLower(path.Ext(relSlash))
			if !AllowedSelectedCFGExts[ext] {
				continue
			}
			key := strings.ToLower(relSlash)
			if seen[key] {
				continue
			}
			seen[key] = true
			resolvedSelected = append(resolvedSelected, resolvedSelectedCFG{
				absPath:  absTarget,
				relSlash: relSlash,
			})
		}
		if len(resolvedSelected) == 0 {
			return 0, nil, errors.New("未选择任何有效的 .cfg/.vcfg/.txt 配置文件")
		}
	}

	// 通用 CFG 也走版本化：每次备份写进 cs2_cfg_versions/<时间戳>/，
	// 再把 cs2_cfg 镜像刷到最新。镜像路径不变，还原与局域网打包都还指着它。
	versionsRoot := filepath.Join(bp, "cs2_cfg_versions")
	versionID := time.Now().Format("20060102_150405")
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(versionsRoot, versionID)); os.IsNotExist(err) {
			break
		}
		versionID = fmt.Sprintf("%s_%d", time.Now().Format("20060102_150405"), i)
	}
	targetDir := filepath.Join(versionsRoot, versionID)
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return 0, nil, fmt.Errorf("failed to create target backup directory: %w", err)
	}

	cleanupTarget := true
	defer func() {
		if cleanupTarget {
			_ = os.RemoveAll(targetDir)
		}
	}()

	fileCount := 0
	var changes []logger.LogChange

	if mode == "selected" {
		for _, item := range resolvedSelected {
			fi, statErr := os.Lstat(item.absPath)
			if statErr != nil || !fi.Mode().IsRegular() {
				continue
			}
			dstFile := filepath.Join(targetDir, filepath.FromSlash(item.relSlash))
			if err := CopyFile(item.absPath, dstFile); err != nil {
				return fileCount, nil, fmt.Errorf("failed to copy %s: %w", item.relSlash, err)
			}
			fileCount++
			changes = append(changes, logger.LogChange{
				Kind:   "file",
				Action: "add",
				Key:    item.relSlash,
				Note:   "来源: " + ClassifyGameCFG(item.relSlash),
			})
		}
	} else {
		walkErr := walkGameCFGDir(cfgDir, MaxGameCFGScanDepth, func(relSlash, absPath string, _ os.FileInfo) error {
			shouldBackup := mode == "all" || (mode == "custom" && !IsDefaultGameCFG(relSlash))
			if !shouldBackup {
				return nil
			}
			dstFile := filepath.Join(targetDir, filepath.FromSlash(relSlash))
			if err := CopyFile(absPath, dstFile); err != nil {
				return fmt.Errorf("failed to copy %s: %w", relSlash, err)
			}
			fileCount++
			changes = append(changes, logger.LogChange{
				Kind:   "file",
				Action: "add",
				Key:    relSlash,
				Note:   "来源: " + ClassifyGameCFG(relSlash),
			})
			return nil
		})
		if walkErr != nil {
			return fileCount, nil, fmt.Errorf("failed to backup CS2 cfg directory %s: %w", cfgDir, walkErr)
		}
	}

	if fileCount == 0 {
		return 0, nil, fmt.Errorf("备份完成，但没有文件被复制 (模式: %s)", mode)
	}

	// Version snapshot is complete; keep it even if mirror rotation fails below.
	cleanupTarget = false

	// 镜像刷到最新版本。先写版本再原子刷镜像：镜像中途失败时保留旧镜像且不影响历史。
	mirrorDir := filepath.Join(bp, "cs2_cfg")
	if err := syncLegacyMirrorAtomic(targetDir, mirrorDir); err != nil {
		return fileCount, changes, fmt.Errorf("备份成功但刷新镜像失败: %w", err)
	}

	// 按同一个上限裁剪历史。失败不影响本次备份成功。
	s.mu.RLock()
	keep := s.retentionLimit
	s.mu.RUnlock()
	_, _ = pruneVersionDirs(versionsRoot, keep)

	return fileCount, changes, nil
}

// RestoreGameCFG saves a rollback snapshot to restore_originals/cs2_cfg_global,
// then restores all files and directories from backupPath/cs2_cfg to the CS2 game cfg directory.
func (s *Service) RestoreGameCFG() (int, error) {
	n, _, err := s.RestoreGameCFGWithReport()
	return n, err
}

// RestoreGameCFGWithReport restores game/csgo/cfg and returns detailed file and command changes.
func (s *Service) RestoreGameCFGWithReport() (int, []logger.LogChange, error) {
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return 0, nil, err
	}

	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	if bp == "" {
		return 0, nil, errors.New("backup path is not configured")
	}

	return s.restoreGameCFFromWithReport(cfgDir, bp, filepath.Join(bp, "cs2_cfg"))
}

// isValidSinglePathSegment ensures name is a safe single directory/file segment without path traversal.
func isValidSinglePathSegment(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsRune(name, 0) {
		return false
	}
	if strings.ContainsAny(name, `/\:`) {
		return false
	}
	if strings.Contains(name, "..") {
		return false
	}
	return filepath.Base(name) == name && filepath.Clean(name) == name
}

func isValidRemoteBackupID(id string) bool {
	return strings.HasPrefix(id, "remote_") && len(id) > len("remote_") && isValidSinglePathSegment(id)
}

// ListGameCFGVersions 返回通用 CFG 的历史版本 ID（本地版本最新的在前，其后附带包含 cfg/ 的远程备份）。
//
// 目录名是 `YYYYMMDD_HHMMSS` 或 `remote_YYYYMMDD_HHMMSS`，字典序即时间序，不用解析时间。
func (s *Service) ListGameCFGVersions() ([]string, error) {
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()
	if bp == "" {
		return []string{}, nil
	}

	localNames := make([]string, 0)
	root := filepath.Join(bp, "cs2_cfg_versions")
	entries, err := os.ReadDir(root)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
	} else {
		for _, e := range entries {
			if e.IsDir() {
				localNames = append(localNames, e.Name())
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(localNames)))
	}

	remoteNames := make([]string, 0)
	backupUserdata := filepath.Join(bp, "userdata_backup")
	remoteEntries, err := os.ReadDir(backupUserdata)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
	} else {
		for _, e := range remoteEntries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if !isValidRemoteBackupID(name) {
				continue
			}
			cfgSubdir := filepath.Join(backupUserdata, name, "cfg")
			if fi, statErr := os.Stat(cfgSubdir); statErr == nil && fi.IsDir() {
				remoteNames = append(remoteNames, name)
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(remoteNames)))
	}

	result := make([]string, 0, len(localNames)+len(remoteNames))
	result = append(result, localNames...)
	result = append(result, remoteNames...)
	return result, nil
}

// RestoreGameCFGVersion 把通用 CFG 还原到指定历史版本。
//
// 与 RestoreGameCFG 的区别：那个只认 `cs2_cfg` 镜像（最新一份），这个能回到
// 任意一个历史版本。还原前同样会把当前状态存进 restore_originals。
func (s *Service) RestoreGameCFGVersion(versionID string) (int, error) {
	n, _, err := s.RestoreGameCFGVersionWithReport(versionID)
	return n, err
}

// RestoreGameCFGVersionWithReport restores a game CFG version (local or remote_<ts>/cfg)
// and returns detailed file and command changes.
func (s *Service) RestoreGameCFGVersionWithReport(versionID string) (int, []logger.LogChange, error) {
	if versionID == "" {
		return 0, nil, errors.New("version ID cannot be empty")
	}
	if !isValidSinglePathSegment(versionID) {
		return 0, nil, fmt.Errorf("非法的通用 CFG 版本 ID: %s", versionID)
	}

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return 0, nil, err
	}

	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()
	if bp == "" {
		return 0, nil, errors.New("backup path is not configured")
	}

	var versionDir string
	if strings.HasPrefix(versionID, "remote_") {
		if !isValidRemoteBackupID(versionID) {
			return 0, nil, fmt.Errorf("非法的远程备份 ID: %s", versionID)
		}
		versionDir = filepath.Join(bp, "userdata_backup", versionID, "cfg")
		if fi, err := os.Stat(versionDir); err != nil || !fi.IsDir() {
			return 0, nil, fmt.Errorf("远程备份 [%s] 不包含通用 CFG 配置", versionID)
		}
	} else {
		versionDir = filepath.Join(bp, "cs2_cfg_versions", versionID)
		if fi, err := os.Stat(versionDir); err != nil || !fi.IsDir() {
			return 0, nil, fmt.Errorf("通用 CFG 版本不存在: %s", versionID)
		}
	}

	return s.restoreGameCFFromWithReport(cfgDir, bp, versionDir)
}

// restoreGameCFFromWithReport 把 srcDir 里的文件铺到 cfgDir，并在动之前留一份还原点与变更明细。
func (s *Service) restoreGameCFFromWithReport(cfgDir, bp, srcDir string) (int, []logger.LogChange, error) {
	entries, err := os.ReadDir(srcDir)
	if err != nil || len(entries) == 0 {
		return 0, nil, errors.New("找不到 CS2 配置备份或备份目录为空")
	}

	_, changes := collectRestoreChanges(srcDir, cfgDir, nil)

	// Create rollback point of current game cfg
	rollbackDir := filepath.Join(bp, "restore_originals", "cs2_cfg_global")
	if fi, err := os.Stat(cfgDir); err == nil && fi.IsDir() {
		if _, err := os.Stat(rollbackDir); err == nil {
			_ = os.RemoveAll(rollbackDir)
		}
		_ = CopyDir(cfgDir, rollbackDir)
	}

	fileCount := 0
	walkErr := filepath.WalkDir(srcDir, func(srcPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(srcDir, srcPath)
		if err != nil || rel == "." {
			return err
		}
		dst := filepath.Join(cfgDir, rel)
		if err := CopyFile(srcPath, dst); err != nil {
			return fmt.Errorf("failed to restore cfg file %s: %w", filepath.ToSlash(rel), err)
		}
		fileCount++
		return nil
	})
	if walkErr != nil {
		return fileCount, changes, walkErr
	}
	if fileCount == 0 {
		return 0, changes, errors.New("找不到 CS2 配置备份或备份目录为空")
	}

	return fileCount, changes, nil
}

// HasUserRollback checks if an automatic pre-restore rollback snapshot exists for the target account.
func (s *Service) HasUserRollback(accountID string) bool {
	info, err := s.GetUserRollbackInfo(accountID)
	return err == nil && info != nil && info.HasRollback
}

// RollbackUserRestore restores the pre-restore rollback snapshot back to the account's userdata/730 directory
// and restores pre-restore Launch Options when the prior restore modified them.
func (s *Service) RollbackUserRestore(accountID string) error {
	return s.rollbackUserRestoreInternal(accountID, true)
}

// RollbackUserRestoreSkipLaunchOptions restores only the pre-restore userdata/730 files,
// leaving localconfig.vdf Launch Options untouched (safe when Steam is running).
func (s *Service) RollbackUserRestoreSkipLaunchOptions(accountID string) error {
	return s.rollbackUserRestoreInternal(accountID, false)
}

func (s *Service) rollbackUserRestoreInternal(accountID string, restoreLaunchOptions bool) error {
	unlock := s.lockAccount(accountID)
	defer unlock()

	sp := s.effectiveSteamPath()
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	if sp == "" || bp == "" {
		return errors.New("steam path or backup path is not configured")
	}

	rollbackDir := filepath.Join(bp, "restore_originals", "user_730", accountID)
	fi, statErr := os.Stat(rollbackDir)
	hasFiles := statErr == nil && fi.IsDir()
	meta := loadUserRollbackMetadata(bp, accountID)
	hasLO := meta != nil && meta.LaunchOptionsModified

	if !hasFiles && (!restoreLaunchOptions || !hasLO) {
		return fmt.Errorf("未找到账号 [%s] 的恢复前回退备份", accountID)
	}

	if hasFiles {
		dst := filepath.Join(sp, "userdata", accountID, "730")
		if _, err := os.Stat(dst); err == nil {
			if err := clearUserdataDirPreservingCloud(dst); err != nil {
				return fmt.Errorf("failed to clear destination directory %s: %w", dst, err)
			}
		}
		if err := CopyDirExcludingCloud(rollbackDir, dst); err != nil {
			return err
		}
		legacyDst := filepath.Join(bp, "userdata_backup", accountID, "730")
		_ = syncLegacyMirrorAtomic(dst, legacyDst)
	}

	if restoreLaunchOptions && hasLO {
		mgr := steam.NewLaunchOptionsManager(sp)
		if err := mgr.SetLaunchOptions(accountID, meta.PreviousLaunchOptions); err != nil {
			return fmt.Errorf("回退启动项失败: %w", err)
		}
	}

	postLO, postCaptured := captureAccountLaunchOptions(sp, accountID)
	if postCaptured && mirror730Exists(bp, accountID) {
		_ = writeMirrorMetadata(bp, accountID, "", postLO, true)
	}
	return nil
}

// HasGameCFGRollback checks if an automatic pre-restore rollback snapshot exists for the global CS2 game CFG.
func (s *Service) HasGameCFGRollback() bool {
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()
	if bp == "" {
		return false
	}
	rollbackDir := filepath.Join(bp, "restore_originals", "cs2_cfg_global")
	fi, err := os.Stat(rollbackDir)
	return err == nil && fi.IsDir()
}

// RollbackGameCFG restores the pre-restore rollback snapshot back to the CS2 game cfg directory.
func (s *Service) RollbackGameCFG() (int, error) {
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return 0, err
	}

	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	if bp == "" {
		return 0, errors.New("backup path is not configured")
	}

	rollbackDir := filepath.Join(bp, "restore_originals", "cs2_cfg_global")
	entries, err := os.ReadDir(rollbackDir)
	if err != nil || len(entries) == 0 {
		return 0, errors.New("未找到游戏通用配置的回退备份")
	}

	fileCount := 0
	walkErr := filepath.WalkDir(rollbackDir, func(srcPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(rollbackDir, srcPath)
		if err != nil || rel == "." {
			return err
		}
		dst := filepath.Join(cfgDir, rel)
		if err := CopyFile(srcPath, dst); err != nil {
			return fmt.Errorf("failed to rollback cfg file %s: %w", filepath.ToSlash(rel), err)
		}
		fileCount++
		return nil
	})
	if walkErr != nil {
		return fileCount, walkErr
	}
	if fileCount == 0 {
		return 0, errors.New("未找到游戏通用配置的回退备份")
	}

	return fileCount, nil
}

// hasValidBackupSnapshot reports whether accountID has at least one valid on-disk backup
// snapshot in <backupPath>/snapshots/<accountID>/ (excluding pre-restore-only safety snapshots
// created with syncMirror=false on otherwise-unbacked accounts).
func hasValidBackupSnapshot(backupPath, accountID string) bool {
	acctDir, rel, err := atomicfile.ResolveSingleChild(filepath.Join(backupPath, "snapshots"), accountID)
	if err != nil || rel != accountID {
		return false
	}
	if fi, lstatErr := atomicfile.LstatNoSymlink(acctDir); lstatErr != nil || !fi.IsDir() {
		return false
	}
	m, err := loadManifest(backupPath, accountID)
	if err != nil || m == nil || len(m.Snapshots) == 0 {
		return false
	}
	for _, snap := range m.Snapshots {
		if strings.TrimSpace(snap.ID) == "" {
			continue
		}
		if strings.TrimSpace(snap.Note) == preRestoreAutoSnapshotNote {
			continue
		}
		snapDir, snapRel, resErr := atomicfile.ResolveSingleChild(acctDir, snap.ID)
		if resErr != nil || snapRel != snap.ID {
			continue
		}
		if sfi, sErr := atomicfile.LstatNoSymlink(snapDir); sErr == nil && sfi.IsDir() {
			return true
		}
	}
	return false
}

// GetBackedUpAccounts returns all account IDs that have userdata (730/) backups in backupPath/userdata_backup
// or valid backup snapshots in backupPath/snapshots/<accountID>/ (e.g. pulled via WebDAV on a fresh PC).
// Numeric IDs are sorted numerically ascending, and remote_ accounts (containing 730/) are sorted alphabetically at the end.
func (s *Service) GetBackedUpAccounts() ([]string, error) {
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	if bp == "" {
		return []string{}, nil
	}

	numericSeen := make(map[uint32]struct{})
	remoteSeen := make(map[string]struct{})

	backupUserdata := filepath.Join(bp, "userdata_backup")
	if entries, err := os.ReadDir(backupUserdata); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := entry.Name()

			if aid, err := strconv.ParseUint(name, 10, 32); err == nil {
				if fi, statErr := os.Stat(filepath.Join(backupUserdata, name, "730")); statErr == nil && fi.IsDir() {
					numericSeen[uint32(aid)] = struct{}{}
				}
			} else if isValidRemoteBackupID(name) {
				if fi, statErr := os.Stat(filepath.Join(backupUserdata, name, "730")); statErr == nil && fi.IsDir() {
					remoteSeen[name] = struct{}{}
				}
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	// Include numeric accounts that have valid snapshots on disk (e.g., pulled via WebDAV before
	// any local userdata_backup/<accountID>/730 mirror exists).
	snapshotsRoot := filepath.Join(bp, "snapshots")
	if snapEntries, err := os.ReadDir(snapshotsRoot); err == nil {
		for _, entry := range snapEntries {
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			name := entry.Name()
			aid, parseErr := strconv.ParseUint(name, 10, 32)
			if parseErr != nil {
				continue
			}
			if _, exists := numericSeen[uint32(aid)]; exists {
				continue
			}
			if hasValidBackupSnapshot(bp, name) {
				numericSeen[uint32(aid)] = struct{}{}
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	numericAccounts := make([]uint32, 0, len(numericSeen))
	for aid := range numericSeen {
		numericAccounts = append(numericAccounts, aid)
	}
	remoteAccounts := make([]string, 0, len(remoteSeen))
	for name := range remoteSeen {
		remoteAccounts = append(remoteAccounts, name)
	}

	sort.Slice(numericAccounts, func(i, j int) bool {
		return numericAccounts[i] < numericAccounts[j]
	})
	sort.Strings(remoteAccounts)

	result := make([]string, 0, len(numericAccounts)+len(remoteAccounts))
	for _, aid := range numericAccounts {
		result = append(result, strconv.FormatUint(uint64(aid), 10))
	}
	result = append(result, remoteAccounts...)

	return result, nil
}

// ListRemoteBackupDirs returns all remote_* backup directory names under backupPath/userdata_backup
// (including cfg-only remote backups without 730/), sorted newest first.
func (s *Service) ListRemoteBackupDirs() ([]string, error) {
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	if bp == "" {
		return []string{}, nil
	}

	backupUserdata := filepath.Join(bp, "userdata_backup")
	entries, err := os.ReadDir(backupUserdata)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}

	remotes := make([]string, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if isValidRemoteBackupID(name) {
			remotes = append(remotes, name)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(remotes)))
	return remotes, nil
}

// DeleteRemoteBackup deletes a downloaded/imported remote_* backup directory under backupPath/userdata_backup.
// Strictly rejects non-remote_ names and any path traversal attempts.
func (s *Service) DeleteRemoteBackup(remoteID string) error {
	if !isValidRemoteBackupID(remoteID) {
		return fmt.Errorf("非法的远程备份 ID: %s", remoteID)
	}

	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()
	if bp == "" {
		return errors.New("backup path is not configured")
	}

	baseDir := filepath.Join(bp, "userdata_backup")
	absTarget, rel, err := atomicfile.ResolveSingleChild(baseDir, remoteID)
	if err != nil || rel != remoteID {
		return fmt.Errorf("非法的远程备份路径: %s", remoteID)
	}

	unlock := s.lockAccount(remoteID)
	defer unlock()

	fi, err := atomicfile.LstatNoSymlink(absTarget)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("远程备份不存在: %s", remoteID)
		}
		if errors.Is(err, atomicfile.ErrSymlinkRejected) {
			return fmt.Errorf("拒绝删除符号链接远程备份: %s", remoteID)
		}
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("远程备份路径不是目录: %s", remoteID)
	}

	// Best-effort clear read-only attributes inside the archive so Windows RemoveAll succeeds
	// even if the remote backup contains locked files such as cs2_video.txt.
	atomicfile.ClearReadOnlyTree(absTarget)

	if err := os.RemoveAll(absTarget); err != nil {
		return fmt.Errorf("删除远程备份 [%s] 失败: %w", remoteID, err)
	}
	return nil
}

// GetSnapshots retrieves all snapshots for the specified account ID.
func (s *Service) GetSnapshots(accountID string) ([]SnapshotInfo, error) {
	unlock := s.lockAccount(accountID)
	defer unlock()

	s.mu.RLock()
	bp := s.backupPath
	cd := s.configDir
	s.mu.RUnlock()

	return GetSnapshotsWithConfig(bp, accountID, cd)
}

// CreateSnapshot creates a new immutable snapshot of the account's userdata/730.
func (s *Service) CreateSnapshot(accountID, note string) (*SnapshotInfo, error) {
	snap, _, err := s.CreateSnapshotWithChanges(accountID, note)
	return snap, err
}

// CreateSnapshotWithChanges creates an immutable snapshot and returns file-level diff against previous snapshot.
func (s *Service) CreateSnapshotWithChanges(accountID, note string) (*SnapshotInfo, []logger.LogChange, error) {
	snap, _, changes, err := s.CreateSnapshotWithDetailedReport(accountID, note)
	return snap, changes, err
}

// CreateSnapshotWithDetailedReport creates an immutable snapshot using the service's configured
// retentionLimit and returns the snapshot, any pruned version IDs, and file-level diff changes.
func (s *Service) CreateSnapshotWithDetailedReport(accountID, note string) (*SnapshotInfo, []string, []logger.LogChange, error) {
	unlock := s.lockAccount(accountID)
	defer unlock()

	sp := s.effectiveSteamPath()
	s.mu.RLock()
	bp := s.backupPath
	keep := s.retentionLimit
	s.mu.RUnlock()

	return CreateSnapshotWithDiff(sp, bp, accountID, note, keep)
}

// RestoreSnapshot restores the specified snapshot into the target account userdata.
func (s *Service) RestoreSnapshot(targetAccountID, snapshotID string) error {
	_, err := s.RestoreSnapshotWithReport(targetAccountID, snapshotID)
	return err
}

// RestoreSnapshotWithReport restores a snapshot using the unified RestoreVersionSelective path
// (per-account lock, pre-restore snapshot, rollback archive, atomic mirror sync, and retention).
func (s *Service) RestoreSnapshotWithReport(targetAccountID, snapshotID string) (*RestoreResult, error) {
	return s.RestoreVersionSelective(targetAccountID, snapshotID, nil)
}

// RegisterImportedSnapshot registers an externally imported snapshot (e.g. pulled via WebDAV)
// into snapshot_manifest.json while holding the per-account lock to prevent concurrent manifest races.
func (s *Service) RegisterImportedSnapshot(accountID string, snap SnapshotInfo) error {
	if s == nil {
		return errors.New("backup service not initialized")
	}
	unlock := s.lockAccount(accountID)
	defer unlock()

	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	return RegisterImportedSnapshot(bp, accountID, snap)
}

// DeleteSnapshot deletes the specified snapshot from disk and manifest.
func (s *Service) DeleteSnapshot(accountID, snapshotID string) error {
	unlock := s.lockAccount(accountID)
	defer unlock()

	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	return DeleteSnapshot(bp, accountID, snapshotID)
}

// UpdateSnapshotNote updates the note of an existing snapshot under per-account serialization.
func (s *Service) UpdateSnapshotNote(accountID, snapshotID, note string) (*SnapshotInfo, error) {
	unlock := s.lockAccount(accountID)
	defer unlock()

	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	return UpdateSnapshotNote(bp, accountID, snapshotID, note)
}

// ToggleSnapshotPin toggles the pinned status of an existing snapshot under per-account serialization.
func (s *Service) ToggleSnapshotPin(accountID, snapshotID string) (*SnapshotInfo, error) {
	unlock := s.lockAccount(accountID)
	defer unlock()

	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	return ToggleSnapshotPin(bp, accountID, snapshotID)
}

// CompareSnapshot compares a snapshot against live Steam userdata.
func (s *Service) CompareSnapshot(accountID, snapshotID string) ([]FileDiffItem, error) {
	sp := s.effectiveSteamPath()
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	return CompareSnapshotWithLive(sp, bp, accountID, snapshotID)
}

// CompareSnapshots compares two snapshots belonging to the same account.
func (s *Service) CompareSnapshots(accountID, baseSnapshotID, targetSnapshotID string) ([]FileDiffItem, error) {
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	return CompareSnapshots(bp, accountID, baseSnapshotID, targetSnapshotID)
}

// GetTextDiff compares two strings line-by-line.
func (s *Service) GetTextDiff(textA, textB string) (*DiffResult, error) {
	return GetTextDiff(textA, textB)
}
