package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
)

// AutoExitSnapshotNote is the canonical note tagged on snapshots created automatically on CS2 exit.
const AutoExitSnapshotNote = "CS2 退出自动备份"

// AutoExitSnapshotResult reports the outcome of a conditional Auto Exit Snapshot check and creation.
type AutoExitSnapshotResult struct {
	Created         bool               `json:"created"`
	Reason          string             `json:"reason"`
	Snapshot        *SnapshotInfo      `json:"snapshot,omitempty"`
	DroppedVersions []string           `json:"dropped_versions,omitempty"`
	Changes         []logger.LogChange `json:"changes,omitempty"`
}

// CreateAutoExitSnapshotIfChanged atomically inspects the account's live Userdata and Launch Options
// under the per-account lock and creates a deduplicated Snapshot (also refreshing the account mirror
// and backup_meta.json, obeying retentionLimit with Pinned Snapshot exemptions) if and only if:
//   - the account has no prior backup yet (and has live backupable files), OR
//   - Userdata file hashes differ from the latest backup, OR
//   - current Launch Options differ from the latest backup's captured Launch Options.
//
// It never touches Game CFG (game/csgo/cfg, cs2_cfg, or cs2_cfg_versions).
func (s *Service) CreateAutoExitSnapshotIfChanged(accountID, note string) (*AutoExitSnapshotResult, error) {
	trimmedID := strings.TrimSpace(accountID)
	if trimmedID == "" {
		return nil, errors.New("account ID cannot be empty")
	}
	if strings.TrimSpace(note) == "" {
		note = AutoExitSnapshotNote
	}

	unlock := s.lockAccount(trimmedID)
	defer unlock()

	sp := s.effectiveSteamPath()
	s.mu.RLock()
	bp := s.backupPath
	keep := s.retentionLimit
	s.mu.RUnlock()

	if sp == "" || bp == "" {
		return nil, errors.New("steam path or backup path is not configured")
	}

	accDir, relID, err := atomicfile.ResolveSingleChild(filepath.Join(sp, "userdata"), trimmedID)
	if err != nil || relID != trimmedID {
		return nil, fmt.Errorf("invalid account ID %q: path escapes userdata directory", accountID)
	}
	if _, snapRel, snapErr := atomicfile.ResolveSingleChild(filepath.Join(bp, "snapshots"), trimmedID); snapErr != nil || snapRel != trimmedID {
		return nil, fmt.Errorf("invalid account ID %q: path escapes snapshots directory", accountID)
	}

	liveDir := filepath.Join(accDir, "730")
	if fi, err := os.Stat(liveDir); err != nil || !fi.IsDir() {
		return &AutoExitSnapshotResult{Created: false, Reason: "no_live_data"}, nil
	}

	summary, err := DetectAccountChanges(sp, bp, relID)
	if err != nil {
		return nil, err
	}

	reason := ""
	launchOptionsChanged := false
	prevLO := ""
	currentLO := ""
	legacyCaptureUpgrade := false

	if !summary.HasBackup {
		if !summary.HasChanges {
			return &AutoExitSnapshotResult{Created: false, Reason: "no_live_data"}, nil
		}
		reason = "baseline"
	} else {
		userdataChanged := summary.HasChanges
		launchOptionsChanged, prevLO, currentLO, legacyCaptureUpgrade = detectLaunchOptionsChanged(sp, bp, relID)
		switch {
		case userdataChanged && launchOptionsChanged:
			reason = "userdata_and_launch_options_changed"
		case userdataChanged:
			reason = "userdata_changed"
		case launchOptionsChanged:
			reason = "launch_options_changed"
		default:
			return &AutoExitSnapshotResult{Created: false, Reason: "unchanged"}, nil
		}
	}

	snap, dropped, changes, err := CreateSnapshotWithDiff(sp, bp, relID, note, keep)
	if err != nil {
		return nil, err
	}
	if launchOptionsChanged && legacyCaptureUpgrade && !hasLaunchOptionsChange(changes) {
		changes = append(changes, steam.DiffLaunchOptions(prevLO, currentLO)...)
	}

	return &AutoExitSnapshotResult{
		Created:         true,
		Reason:          reason,
		Snapshot:        snap,
		DroppedVersions: dropped,
		Changes:         changes,
	}, nil
}

func hasLaunchOptionsChange(changes []logger.LogChange) bool {
	for _, ch := range changes {
		if ch.Key == "Apps/730/LaunchOptions" {
			return true
		}
	}
	return false
}

func detectLaunchOptionsChanged(steamPath, backupPath, accountID string) (changed bool, prevVal string, currVal string, legacyUpgrade bool) {
	currLO, currCaptured := captureAccountLaunchOptions(steamPath, accountID)
	if !currCaptured {
		return false, "", "", false
	}

	prevLO, prevCaptured := loadLatestBackupLaunchOptions(backupPath, accountID)
	if prevCaptured {
		if prevLO != currLO {
			return true, prevLO, currLO, false
		}
		return false, prevLO, currLO, false
	}

	// Previous backup predates Launch Options capture (legacy v2.3): only trigger if live Launch Options are non-empty.
	if currLO != "" {
		return true, "", currLO, true
	}
	return false, "", currLO, false
}

func loadLatestBackupLaunchOptions(backupPath, accountID string) (string, bool) {
	m, err := loadManifest(backupPath, accountID)
	hasManifestHead := err == nil && m != nil && len(m.Snapshots) > 0
	// Mirror the pre-restore logic in loadLatestBackupHashes: immediately after a restore,
	// Snapshots[0] is "还原前自动留底", whereas userdata_backup/<accountID>/backup_meta.json
	// reflects the restored Launch Options.
	if hasManifestHead && m.Snapshots[0].Note != preRestoreSnapshotNote {
		if m.Snapshots[0].LaunchOptionsCaptured {
			return steam.SanitizeLaunchOptions(m.Snapshots[0].LaunchOptions), true
		}
		if opts, captured := LoadMirrorLaunchOptions(backupPath, accountID); captured {
			return opts, true
		}
		return "", false
	}

	if opts, captured := LoadMirrorLaunchOptions(backupPath, accountID); captured {
		return opts, true
	}
	if hasManifestHead && m.Snapshots[0].LaunchOptionsCaptured {
		return steam.SanitizeLaunchOptions(m.Snapshots[0].LaunchOptions), true
	}
	return "", false
}
