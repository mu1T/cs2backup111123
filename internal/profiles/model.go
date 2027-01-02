// Package profiles implements Wave 2 multi-scene configuration profiles,
// one-click smurf account config cloning, and leave-no-trace netcafe temporary sessions.
package profiles

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/backup"
	"cs2backup/internal/steam"
)

const (
	sceneProfilesDirName = "scene_profiles"
	sceneProfileMetaFile = "profile.json"

	netcafeSessionDirName   = "netcafe_session"
	netcafeSessionMetaFile  = "session.json"
	netcafeBaseline730Dir   = "baseline_730"
	netcafeBaselineCFGDir   = "baseline_cfg"

	// NetcafeSourceZip imports a validated portable/LAN ZIP archive via lan.UnpackValidatedPackage.
	NetcafeSourceZip = "zip"
	// NetcafeSourceBackup applies an existing local account mirror or remote_* backup.
	NetcafeSourceBackup = "backup"
)

var (
	// ErrSteamRunning is returned when an operation would mutate localconfig.vdf while Steam is running.
	ErrSteamRunning = errors.New("steam is currently running")
	// ErrSceneProfileNotFound is returned when a requested scene profile does not exist.
	ErrSceneProfileNotFound = errors.New("scene profile not found")
	// ErrInvalidProfileID is returned when a scene profile ID fails strict path validation.
	ErrInvalidProfileID = errors.New("invalid scene profile id")
	// ErrSelfCloneNotAllowed is returned when the source account is included in smurf clone targets.
	ErrSelfCloneNotAllowed = errors.New("cannot clone account onto itself")
	// ErrNetcafeSessionActive is returned when entering a netcafe session while one is already active.
	ErrNetcafeSessionActive = errors.New("netcafe session is already active")
	// ErrNoActiveNetcafeSession is returned when exiting without an active netcafe session.
	ErrNoActiveNetcafeSession = errors.New("no active netcafe session")
)

// ScenePresetSuggestion recommends a common named scene profile template for the UI.
type ScenePresetSuggestion struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

// DefaultScenePresets returns the recommended built-in scene profile naming templates.
func DefaultScenePresets() []ScenePresetSuggestion {
	return []ScenePresetSuggestion{
		{
			Key:         "competitive",
			Name:        "天梯实战",
			Description: "高帧率实战画面与常规竞技 autoexec 配置",
			Icon:        "trophy",
		},
		{
			Key:         "practice",
			Name:        "练枪跑图",
			Description: "跑图/练枪专用指令与独立练习配置",
			Icon:        "target",
		},
		{
			Key:         "recording",
			Name:        "录集锦",
			Description: "高画质录制参数与观战演示配置",
			Icon:        "video",
		},
	}
}

// SceneProfile represents a persisted multi-scene configuration profile under
// <backupPath>/scene_profiles/<profileID>/.
type SceneProfile struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	Icon               string   `json:"icon"`
	SourceAccountID    string   `json:"source_account_id,omitempty"`
	CreatedAt          string   `json:"created_at"`
	UpdatedAt          string   `json:"updated_at"`
	HasAutoexec        bool     `json:"has_autoexec"`
	HasVideo           bool     `json:"has_video"`
	VideoReadOnly      bool     `json:"video_read_only"`
	HasLaunchOptions   bool     `json:"has_launch_options"`
	LaunchOptions      string   `json:"launch_options,omitempty"`
	HasUserdata730     bool     `json:"has_userdata_730"`
	Userdata730Files   []string `json:"userdata_730_files"`
	AutoexecBytes      int64    `json:"autoexec_bytes,omitempty"`
	VideoBytes         int64    `json:"video_bytes,omitempty"`
	IncludedComponents []string `json:"included_components"`
}

// SaveSceneRequest configures which live configuration artifacts are captured into a scene profile.
type SaveSceneRequest struct {
	ID                   string `json:"id,omitempty"`
	Name                 string `json:"name"`
	Description          string `json:"description,omitempty"`
	Icon                 string `json:"icon,omitempty"`
	AccountID            string `json:"account_id,omitempty"`
	IncludeAutoexec      bool   `json:"include_autoexec"`
	IncludeVideo         bool   `json:"include_video"`
	IncludeLaunchOptions bool   `json:"include_launch_options"`
	IncludeUserdata730   bool   `json:"include_userdata_730"`
}

// ApplySceneRequest selects a scene profile, target account, and optional component overrides to apply.
// When all four Apply* booleans are false, the profile's captured file components (autoexec, video,
// userdata_730) are applied while launch_options remains opt-in for Steam-closed safety.
type ApplySceneRequest struct {
	ProfileID          string `json:"profile_id"`
	AccountID          string `json:"account_id,omitempty"`
	ApplyAutoexec      bool   `json:"apply_autoexec"`
	ApplyVideo         bool   `json:"apply_video"`
	ApplyLaunchOptions bool   `json:"apply_launch_options"`
	ApplyUserdata730   bool   `json:"apply_userdata_730"`
}

// ApplySceneResult summarizes what a scene switch applied and the rollback artifacts captured beforehand.
type ApplySceneResult struct {
	ProfileID            string   `json:"profile_id"`
	ProfileName          string   `json:"profile_name"`
	AccountID            string   `json:"account_id,omitempty"`
	RollbackSnapshotID   string   `json:"rollback_snapshot_id,omitempty"`
	AutoexecBackupPath   string   `json:"autoexec_backup_path,omitempty"`
	AutoexecApplied      bool     `json:"autoexec_applied"`
	VideoApplied         bool     `json:"video_applied"`
	VideoReadOnlyKept    bool     `json:"video_read_only_kept"`
	LaunchOptionsApplied bool     `json:"launch_options_applied"`
	LaunchOptionsValue   string   `json:"launch_options_value,omitempty"`
	Userdata730Applied   bool     `json:"userdata_730_applied"`
	Userdata730Files     []string `json:"userdata_730_files"`
	AppliedComponents    []string `json:"applied_components"`
}

// SmurfCloneRequest describes a one-click clone from one source account to one or more target accounts.
type SmurfCloneRequest struct {
	SourceAccountID     string   `json:"source_account_id"`
	TargetAccountIDs    []string `json:"target_account_ids"`
	Categories          []string `json:"categories"`
	PreserveTargetVideo bool     `json:"preserve_target_video"`
}

// SmurfCloneTargetResult reports the clone outcome for an individual target account.
type SmurfCloneTargetResult struct {
	TargetAccountID       string   `json:"target_account_id"`
	Success               bool     `json:"success"`
	RollbackSnapshotID    string   `json:"rollback_snapshot_id,omitempty"`
	CopiedCount           int      `json:"copied_count"`
	RestoredFiles         []string `json:"restored_files"`
	LaunchOptionsRestored bool     `json:"launch_options_restored"`
	LaunchOptionsSkipped  bool     `json:"launch_options_skipped"`
	Error                 string   `json:"error,omitempty"`
}

// SmurfCloneResult aggregates outcomes across all target accounts in a smurf clone run.
type SmurfCloneResult struct {
	SourceAccountID     string                   `json:"source_account_id"`
	SourceSnapshotID    string                   `json:"source_snapshot_id,omitempty"`
	Categories          []string                 `json:"categories"`
	PreserveTargetVideo bool                     `json:"preserve_target_video"`
	TotalTargets        int                      `json:"total_targets"`
	SuccessCount        int                      `json:"success_count"`
	FailedCount         int                      `json:"failed_count"`
	Results             []SmurfCloneTargetResult `json:"results"`
}

// NetcafeSessionStatus persists and reports the active netcafe temporary session state.
type NetcafeSessionStatus struct {
	Active                bool     `json:"active"`
	SessionID             string   `json:"session_id,omitempty"`
	TargetAccountID       string   `json:"target_account_id,omitempty"`
	SourceType            string   `json:"source_type,omitempty"`
	SourceLabel           string   `json:"source_label,omitempty"`
	SourceID              string   `json:"source_id,omitempty"`
	TempImportedSourceID  string   `json:"temp_imported_source_id,omitempty"`
	StartedAt             string   `json:"started_at,omitempty"`
	BaselineHad730        bool     `json:"baseline_had_730"`
	BaselineHadCFG        bool     `json:"baseline_had_cfg"`
	BaselineVideoReadOnly bool     `json:"baseline_video_read_only"`
	BaselineCFGInventory  []string `json:"baseline_cfg_inventory"`
	AddedCFGFiles         []string `json:"added_cfg_files"`
	AppliedUserdata730    bool     `json:"applied_userdata_730"`
	AppliedCFGCount       int      `json:"applied_cfg_count"`
	LaunchOptionsModified bool     `json:"launch_options_modified"`
	BaselineLaunchOptions string   `json:"baseline_launch_options,omitempty"`
	AppliedLaunchOptions  string   `json:"applied_launch_options,omitempty"`
}

// EnterNetcafeRequest starts a temporary leave-no-trace netcafe session from a portable ZIP
// or an existing local/remote backup source.
type EnterNetcafeRequest struct {
	TargetAccountID    string `json:"target_account_id"`
	SourceType         string `json:"source_type,omitempty"`
	ZipPath            string `json:"zip_path,omitempty"`
	SourceBackupID     string `json:"source_backup_id,omitempty"`
	ApplyUserdata730   bool   `json:"apply_userdata_730"`
	ApplyGameCFG       bool   `json:"apply_game_cfg"`
	ApplyLaunchOptions bool   `json:"apply_launch_options"`
}

// ExitNetcafeRequest controls cleanup behavior when leaving an active netcafe session.
type ExitNetcafeRequest struct {
	DeleteTempImport  bool `json:"delete_temp_import"`
	SkipLaunchOptions bool `json:"skip_launch_options,omitempty"`
}

// ExitNetcafeResult summarizes every machine restoration and trace-removal step taken on exit.
type ExitNetcafeResult struct {
	SessionID                  string   `json:"session_id"`
	TargetAccountID            string   `json:"target_account_id"`
	RestoredUserdata730        bool     `json:"restored_userdata_730"`
	RestoredCFGFiles           []string `json:"restored_cfg_files"`
	DeletedCFGFiles            []string `json:"deleted_cfg_files"`
	RestoredLaunchOptions      bool     `json:"restored_launch_options"`
	RestoredLaunchOptionsValue string   `json:"restored_launch_options_value,omitempty"`
	DeletedTempImportID        string   `json:"deleted_temp_import_id,omitempty"`
	Warnings                   []string `json:"warnings"`
}

// Options configures a profiles.Service instance.
type Options struct {
	BackupService       *backup.Service
	SteamService        *steam.Service
	SteamRunningChecker func() (bool, error)
	Now                 func() time.Time
}

// Service coordinates multi-scene profiles, smurf cloning, and netcafe temporary sessions.
type Service struct {
	backupSvc           *backup.Service
	steamSvc            *steam.Service
	steamRunningChecker func() (bool, error)
	nowFn               func() time.Time
}

// pathLocks serializes state-mutating profile/netcafe operations per backupPath even across
// short-lived Service instances built by AppService.
var pathLocks sync.Map // clean backupPath -> *sync.Mutex

// NewService constructs a profiles.Service wired to the provided backup and Steam services.
func NewService(opts Options) *Service {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Service{
		backupSvc:           opts.BackupService,
		steamSvc:            opts.SteamService,
		steamRunningChecker: opts.SteamRunningChecker,
		nowFn:               nowFn,
	}
}

func lockBackupPath(bp string) func() {
	key := filepath.Clean(bp)
	actual, _ := pathLocks.LoadOrStore(key, &sync.Mutex{})
	mu := actual.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *Service) now() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *Service) backupPath() (string, error) {
	if s == nil || s.backupSvc == nil {
		return "", errors.New("backup service not initialized")
	}
	bp := strings.TrimSpace(s.backupSvc.GetBackupPath())
	if bp == "" {
		return "", errors.New("backup path is not configured")
	}
	return filepath.Clean(bp), nil
}

func (s *Service) steamPath() (string, error) {
	var sp string
	if s != nil && s.backupSvc != nil {
		sp = strings.TrimSpace(s.backupSvc.GetSteamPath())
	}
	if sp == "" && s != nil && s.steamSvc != nil {
		sp = strings.TrimSpace(s.steamSvc.GetSteamPath())
	}
	if sp == "" {
		return "", errors.New("steam installation path is not configured")
	}
	return filepath.Clean(sp), nil
}

func (s *Service) cfgDir() (string, error) {
	if s == nil || s.backupSvc == nil {
		return "", errors.New("backup service not initialized")
	}
	dir, err := s.backupSvc.GetCS2CFGPath()
	if err != nil {
		return "", err
	}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", errors.New("cs2 game/csgo/cfg path is not configured")
	}
	return filepath.Clean(dir), nil
}

func (s *Service) isSteamRunning() (bool, error) {
	if s != nil && s.steamRunningChecker != nil {
		return s.steamRunningChecker()
	}
	if s != nil && s.steamSvc != nil {
		return s.steamSvc.IsSteamRunning()
	}
	return steam.IsSteamRunning()
}

// requireSteamClosed enforces fail-closed protection before any localconfig.vdf mutation.
func (s *Service) requireSteamClosed(action string) error {
	running, err := s.isSteamRunning()
	if err != nil {
		return fmt.Errorf("无法检测 Steam 运行状态，为保护 localconfig.vdf 已中止%s: %w", action, err)
	}
	if running {
		return fmt.Errorf("%w: 检测到 Steam 正在运行，修改启动项会与 Steam 冲突并被覆盖，请先关闭 Steam 后再%s", ErrSteamRunning, action)
	}
	return nil
}

func isValidSingleSegment(name string) bool {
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

func validateAccountID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" || id == "game_cfg" || !isValidSingleSegment(id) {
		return "", fmt.Errorf("非法的账号 ID: %q", raw)
	}
	return id, nil
}

// isSteamCloudMetaFile reports whether a filename or relative path is a Steam Cloud
// tracking artifact (remotecache.vdf or *_lastclouded) that must never be deleted or overwritten.
func isSteamCloudMetaFile(name string) bool {
	normalized := strings.ReplaceAll(name, "\\", "/")
	base := strings.ToLower(path.Base(normalized))
	return base == "remotecache.vdf" || strings.HasSuffix(base, "_lastclouded")
}

// isTransientRemoveError reports whether an os.RemoveAll error looks like a transient
// Windows directory-handle / antivirus / sharing race (e.g. ERROR_DIR_NOT_EMPTY,
// ERROR_SHARING_VIOLATION, ERROR_LOCK_VIOLATION, ERROR_ACCESS_DENIED).
func isTransientRemoveError(err error) bool {
	if err == nil {
		return false
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && runtime.GOOS == "windows" {
		switch errno {
		case 5, // ERROR_ACCESS_DENIED
			32,  // ERROR_SHARING_VIOLATION
			33,  // ERROR_LOCK_VIOLATION
			145: // ERROR_DIR_NOT_EMPTY
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "directory is not empty") ||
		strings.Contains(msg, "being used by another process")
}

// retryTransientRemoveAll invokes removeFn(target) with bounded exponential backoff on
// transient directory removal errors (such as Windows ERROR_DIR_NOT_EMPTY).
func retryTransientRemoveAll(target string, removeFn func(string) error) error {
	const maxAttempts = 5
	delay := 25 * time.Millisecond
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		atomicfile.ClearReadOnlyTree(target)
		err := removeFn(target)
		if err == nil || os.IsNotExist(err) {
			return nil
		}
		lastErr = err
		if !isTransientRemoveError(err) || attempt == maxAttempts-1 {
			return lastErr
		}
		time.Sleep(delay)
		delay *= 2
	}
	return lastErr
}

// clearDirPreservingCloud deletes files and subdirectories inside dir EXCEPT remotecache.vdf
// and *_lastclouded (at any depth), clearing read-only bits before deletion and never following symlinks.
func clearDirPreservingCloud(dir string) error {
	if fi, err := atomicfile.LstatNoSymlink(dir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	} else if !fi.IsDir() {
		return fmt.Errorf("目标路径不是目录: %s", dir)
	}
	_, err := clearDirPreservingCloudRec(dir, true)
	return err
}

func clearDirPreservingCloudRec(dir string, isRoot bool) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}

	preserved := false
	for _, entry := range entries {
		entryPath := filepath.Join(dir, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			// Remove symlink entry itself without following its target.
			if err := os.Remove(entryPath); err != nil {
				return preserved, err
			}
			continue
		}

		if entry.IsDir() {
			childPreserved, err := clearDirPreservingCloudRec(entryPath, false)
			if err != nil {
				return preserved, err
			}
			if childPreserved {
				preserved = true
				continue
			}
			atomicfile.ClearReadOnlyTree(entryPath)
			if err := os.RemoveAll(entryPath); err != nil {
				return preserved, err
			}
			continue
		}

		if isSteamCloudMetaFile(entry.Name()) {
			preserved = true
			continue
		}

		_ = atomicfile.SetReadOnly(entryPath, false)
		if err := os.Remove(entryPath); err != nil {
			return preserved, err
		}
	}

	if !isRoot && !preserved {
		atomicfile.ClearReadOnlyTree(dir)
	}
	return preserved, nil
}
