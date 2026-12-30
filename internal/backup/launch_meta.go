package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
)

// MirrorMetadata stores lightweight metadata alongside userdata_backup/<accountID>/730
// (never inside 730/ and never copying raw localconfig.vdf, per ADR-0017).
type MirrorMetadata struct {
	AccountID             string `json:"account_id"`
	SnapshotID            string `json:"snapshot_id,omitempty"`
	UpdatedAt             string `json:"updated_at"`
	LaunchOptions         string `json:"launch_options"`
	LaunchOptionsCaptured bool   `json:"launch_options_captured"`
}

// BackupLaunchOptionsMeta reports whether a backed-up mirror or remote backup captured Launch Options.
type BackupLaunchOptionsMeta struct {
	AccountID             string `json:"account_id"`
	LaunchOptions         string `json:"launch_options"`
	LaunchOptionsCaptured bool   `json:"launch_options_captured"`
}

// UserRollbackMetadata stores pre-restore Launch Options state outside restore_originals/user_730/<accountID>
// so RollbackUserRestore can revert AppID 730 Launch Options cleanly without polluting 730/.
type UserRollbackMetadata struct {
	AccountID             string `json:"account_id"`
	CreatedAt             string `json:"created_at"`
	FilesModified         bool   `json:"files_modified"`
	LaunchOptionsModified bool   `json:"launch_options_modified"`
	PreviousLaunchOptions string `json:"previous_launch_options"`
}

// UserRollbackInfo describes the available rollback state for an account so UI guards
// know whether rolling back will mutate localconfig.vdf (requiring Steam to be closed).
type UserRollbackInfo struct {
	HasRollback           bool   `json:"has_rollback"`
	HasFilesRollback      bool   `json:"has_files_rollback"`
	HasLaunchOptions      bool   `json:"has_launch_options"`
	PreviousLaunchOptions string `json:"previous_launch_options"`
}

func resolveMirrorAccountDir(backupPath, accountID string) (string, error) {
	trimmed := strings.TrimSpace(accountID)
	if backupPath == "" || trimmed == "" {
		return "", errors.New("backup path and account ID cannot be empty")
	}
	absDir, rel, err := atomicfile.ResolveSingleChild(filepath.Join(backupPath, "userdata_backup"), trimmed)
	if err != nil || rel != trimmed {
		return "", fmt.Errorf("invalid account ID %q: path escapes userdata_backup", accountID)
	}
	return absDir, nil
}

func mirror730Exists(backupPath, accountID string) bool {
	accDir, err := resolveMirrorAccountDir(backupPath, accountID)
	if err != nil {
		return false
	}
	fi, statErr := os.Stat(filepath.Join(accDir, "730"))
	return statErr == nil && fi.IsDir()
}

func mirrorMetaPath(backupPath, accountID string) (string, error) {
	accDir, err := resolveMirrorAccountDir(backupPath, accountID)
	if err != nil {
		return "", err
	}
	return filepath.Join(accDir, "backup_meta.json"), nil
}

func userRollbackMetaPath(backupPath, accountID string) (string, error) {
	trimmed := strings.TrimSpace(accountID)
	if backupPath == "" || trimmed == "" {
		return "", errors.New("backup path and account ID cannot be empty")
	}
	metaRoot := filepath.Join(backupPath, "restore_originals", "user_730_meta")
	_, rel, err := atomicfile.ResolveSingleChild(metaRoot, trimmed)
	if err != nil || rel != trimmed {
		return "", fmt.Errorf("invalid account ID %q: path escapes rollback metadata dir", accountID)
	}
	metaPath, _, err := atomicfile.ResolveSingleChild(metaRoot, rel+".json")
	if err != nil {
		return "", fmt.Errorf("invalid rollback metadata path for %q: %w", accountID, err)
	}
	return metaPath, nil
}

// captureAccountLaunchOptions reads AppID 730 LaunchOptions from localconfig.vdf (read-only).
// Returns (sanitizedValue, true) on successful read (including empty string), or ("", false)
// when Steam path is unavailable or reading/parsing fails.
func captureAccountLaunchOptions(steamPath, accountID string) (string, bool) {
	if steamPath == "" || accountID == "" {
		return "", false
	}
	mgr := steam.NewLaunchOptionsManager(steamPath)
	raw, err := mgr.GetLaunchOptions(accountID)
	if err != nil {
		return "", false
	}
	return steam.SanitizeLaunchOptions(raw), true
}

func writeMirrorMetadata(backupPath, accountID, snapshotID, launchOptions string, captured bool) error {
	if backupPath == "" || accountID == "" {
		return nil
	}
	metaPath, err := mirrorMetaPath(backupPath, accountID)
	if err != nil {
		return err
	}
	meta := MirrorMetadata{
		AccountID:             accountID,
		SnapshotID:            snapshotID,
		UpdatedAt:             time.Now().Format(time.RFC3339),
		LaunchOptions:         steam.SanitizeLaunchOptions(launchOptions),
		LaunchOptionsCaptured: captured,
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(metaPath, data, atomicfile.Options{})
	return err
}

func saveUserRollbackMetadata(backupPath, accountID string, meta UserRollbackMetadata) error {
	if backupPath == "" || accountID == "" {
		return nil
	}
	metaPath, err := userRollbackMetaPath(backupPath, accountID)
	if err != nil {
		return err
	}
	meta.AccountID = accountID
	if meta.CreatedAt == "" {
		meta.CreatedAt = time.Now().Format(time.RFC3339)
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(metaPath, data, atomicfile.Options{})
	return err
}

func loadUserRollbackMetadata(backupPath, accountID string) *UserRollbackMetadata {
	if backupPath == "" || accountID == "" {
		return nil
	}
	metaPath, err := userRollbackMetaPath(backupPath, accountID)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return nil
	}
	var meta UserRollbackMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil
	}
	return &meta
}

// applyRestoredLaunchOptions applies captured Launch Options via the VDF token replacer when enabled.
// Never copies raw localconfig.vdf and leaves legacy/unselected launch options untouched.
func applyRestoredLaunchOptions(
	steamPath, targetAccountID, sourceOpts string,
	sourceCaptured, includeLaunchOptions bool,
) (restored bool, modified bool, skipped bool, prevOpts string, changes []logger.LogChange, err error) {
	if !sourceCaptured {
		return false, false, false, "", nil, nil
	}
	if !includeLaunchOptions {
		return false, false, true, "", []logger.LogChange{
			{
				Kind:   "kv",
				Action: "skip",
				Key:    "Apps/730/LaunchOptions",
				Note:   "未勾选分类 (launch_options)，保留目标现值",
			},
		}, nil
	}

	mgr := steam.NewLaunchOptionsManager(steamPath)
	rawPrev, _ := mgr.GetLaunchOptions(targetAccountID)
	prevClean := steam.SanitizeLaunchOptions(rawPrev)
	targetClean := steam.SanitizeLaunchOptions(sourceOpts)

	if prevClean == targetClean {
		return true, false, false, prevClean, nil, nil
	}

	diffChanges, setErr := mgr.SetLaunchOptionsWithReport(targetAccountID, targetClean)
	if setErr != nil {
		return false, false, false, prevClean, nil, fmt.Errorf("还原启动项失败: %w", setErr)
	}
	return true, true, false, prevClean, diffChanges, nil
}

// LoadMirrorLaunchOptions inspects mirror or imported remote backup metadata for captured Launch Options.
// Legacy mirrors and packages without launch_options_captured return ("", false).
func LoadMirrorLaunchOptions(backupPath, sourceID string) (string, bool) {
	sourceDir, err := resolveMirrorAccountDir(backupPath, sourceID)
	if err != nil {
		return "", false
	}

	type launchMetaPayload struct {
		LaunchOptions         string `json:"launch_options"`
		LaunchOptionsCaptured bool   `json:"launch_options_captured"`
	}

	candidates := []string{
		filepath.Join(sourceDir, "backup_meta.json"),
		filepath.Join(sourceDir, "remote_info.json"),
		filepath.Join(sourceDir, "metadata.json"),
	}

	for _, candidate := range candidates {
		data, err := os.ReadFile(candidate)
		if err != nil {
			continue
		}
		var payload launchMetaPayload
		if err := json.Unmarshal(data, &payload); err != nil {
			continue
		}
		if payload.LaunchOptionsCaptured {
			return steam.SanitizeLaunchOptions(payload.LaunchOptions), true
		}
	}

	return "", false
}

// LoadSnapshotLaunchOptions reads Launch Options metadata for a specific snapshot from its manifest.
func LoadSnapshotLaunchOptions(backupPath, accountID, snapshotID string) (string, bool) {
	trimmed := strings.TrimSpace(accountID)
	if backupPath == "" || trimmed == "" || snapshotID == "" {
		return "", false
	}
	if _, rel, err := atomicfile.ResolveSingleChild(filepath.Join(backupPath, "snapshots"), trimmed); err != nil || rel != trimmed {
		return "", false
	}
	m, err := loadManifest(backupPath, trimmed)
	if err != nil || m == nil {
		return "", false
	}
	for _, snap := range m.Snapshots {
		if snap.ID == snapshotID {
			if !snap.LaunchOptionsCaptured {
				return "", false
			}
			return steam.SanitizeLaunchOptions(snap.LaunchOptions), true
		}
	}
	return "", false
}

// GetBackedUpLaunchOptions returns Launch Options capture metadata for every backed-up account and remote backup.
func (s *Service) GetBackedUpLaunchOptions() ([]BackupLaunchOptionsMeta, error) {
	accounts, err := s.GetBackedUpAccounts()
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	result := make([]BackupLaunchOptionsMeta, 0, len(accounts))
	for _, acc := range accounts {
		opts, captured := LoadMirrorLaunchOptions(bp, acc)
		result = append(result, BackupLaunchOptionsMeta{
			AccountID:             acc,
			LaunchOptions:         opts,
			LaunchOptionsCaptured: captured,
		})
	}
	return result, nil
}

// GetUserRollbackInfo inspects whether a pre-restore rollback point exists for accountID
// and whether rolling back will also restore previous Launch Options.
func (s *Service) GetUserRollbackInfo(accountID string) (*UserRollbackInfo, error) {
	info := &UserRollbackInfo{}
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()
	if bp == "" || accountID == "" {
		return info, nil
	}

	trimmed := strings.TrimSpace(accountID)
	rollbackDir, rel, err := atomicfile.ResolveSingleChild(filepath.Join(bp, "restore_originals", "user_730"), trimmed)
	if err != nil || rel != trimmed {
		return nil, fmt.Errorf("invalid account ID %q: path escapes rollback directory", accountID)
	}
	if fi, err := os.Stat(rollbackDir); err == nil && fi.IsDir() {
		info.HasFilesRollback = true
	}

	if meta := loadUserRollbackMetadata(bp, trimmed); meta != nil {
		if meta.LaunchOptionsModified {
			info.HasLaunchOptions = true
			info.PreviousLaunchOptions = meta.PreviousLaunchOptions
		}
	}

	info.HasRollback = info.HasFilesRollback || info.HasLaunchOptions
	return info, nil
}
