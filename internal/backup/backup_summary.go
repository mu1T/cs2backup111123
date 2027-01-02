package backup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
)

func parseTimestampRFC3339(raw string) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func isNewerTimestamp(candidate, current string) bool {
	cand := strings.TrimSpace(candidate)
	curr := strings.TrimSpace(current)
	if cand == "" {
		return false
	}
	if curr == "" {
		return true
	}
	tCand, okCand := parseTimestampRFC3339(cand)
	tCurr, okCurr := parseTimestampRFC3339(curr)
	if okCand && okCurr {
		return tCand.After(tCurr)
	}
	return cand > curr
}

// GetAccountBackupSummary reads the latest backup timestamp (RFC3339) and snapshot count
// for accountID without mutating disk state.
//
// Priority:
//  1. Snapshot index (snapshots/<accountID>/snapshot_manifest.json or legacy manifest.json):
//     returns latest CreatedAt and total snapshot count.
//  2. Mirror metadata fallback (userdata_backup/<accountID>/backup_meta.json):
//     returns UpdatedAt when snapshot index has no timestamp.
func GetAccountBackupSummary(backupPath, accountID string) (lastBackupAt string, snapshotCount int) {
	trimmed := strings.TrimSpace(accountID)
	if strings.TrimSpace(backupPath) == "" || trimmed == "" {
		return "", 0
	}

	// Guard against path traversal before reading snapshot index.
	if _, rel, err := atomicfile.ResolveSingleChild(filepath.Join(backupPath, "snapshots"), trimmed); err == nil && rel == trimmed {
		if m, loadErr := loadManifest(backupPath, trimmed); loadErr == nil && m != nil && len(m.Snapshots) > 0 {
			snapshotCount = len(m.Snapshots)
			latest := ""
			for _, snap := range m.Snapshots {
				if isNewerTimestamp(snap.CreatedAt, latest) {
					latest = strings.TrimSpace(snap.CreatedAt)
				}
			}
			if latest != "" {
				return latest, snapshotCount
			}
		}
	}

	// Fallback to mirror backup_meta.json UpdatedAt.
	metaPath, err := mirrorMetaPath(backupPath, trimmed)
	if err != nil {
		return "", snapshotCount
	}
	if _, lstatErr := atomicfile.LstatNoSymlink(metaPath); lstatErr != nil {
		return "", snapshotCount
	}
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return "", snapshotCount
	}
	var meta MirrorMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return "", snapshotCount
	}
	return strings.TrimSpace(meta.UpdatedAt), snapshotCount
}

// GetAccountBackupSummary returns the latest backup timestamp and snapshot count for accountID.
func (s *Service) GetAccountBackupSummary(accountID string) (lastBackupAt string, snapshotCount int) {
	if s == nil {
		return "", 0
	}
	return GetAccountBackupSummary(s.GetBackupPath(), accountID)
}
