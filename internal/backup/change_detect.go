package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const maxReportedChangedFiles = 10

// AccountChangeSummary describes pending live config changes for a single Steam account
// compared against its latest backup (snapshot manifest or legacy mirror).
type AccountChangeSummary struct {
	AccountID     string   `json:"accountId"`
	HasBackup     bool     `json:"hasBackup"`
	HasChanges    bool     `json:"hasChanges"`
	ChangedCount  int      `json:"changedCount"`
	AddedCount    int      `json:"addedCount"`
	ModifiedCount int      `json:"modifiedCount"`
	DeletedCount  int      `json:"deletedCount"`
	ChangedFiles  []string `json:"changedFiles"`
	Fingerprint   string   `json:"fingerprint"`
}

// DetectAccountChanges compares live userdata/<accountID>/730 files against the latest backup.
func (s *Service) DetectAccountChanges(accountID string) (*AccountChangeSummary, error) {
	sp := s.effectiveSteamPath()
	s.mu.RLock()
	bp := s.backupPath
	s.mu.RUnlock()

	return DetectAccountChanges(sp, bp, accountID)
}

// DetectAccountChanges compares live Steam CS2 config files for accountID against its latest
// snapshot manifest (fast, no backup disk reads) or legacy userdata_backup mirror.
func DetectAccountChanges(steamPath, backupPath, accountID string) (*AccountChangeSummary, error) {
	summary := &AccountChangeSummary{
		AccountID:    accountID,
		ChangedFiles: []string{},
	}
	if steamPath == "" || backupPath == "" || accountID == "" {
		return summary, nil
	}

	liveDir := filepath.Join(steamPath, "userdata", accountID, "730")
	fi, err := os.Stat(liveDir)
	if err != nil || !fi.IsDir() {
		return summary, nil
	}

	liveHashes, unreadableLive, err := hashDirectoryFiles(liveDir)
	if err != nil {
		return nil, err
	}

	baseHashes, hasBackup, err := loadLatestBackupHashes(backupPath, accountID)
	if err != nil {
		return nil, err
	}
	summary.HasBackup = hasBackup

	if !hasBackup {
		if len(liveHashes) == 0 {
			return summary, nil
		}
		rels := make([]string, 0, len(liveHashes))
		for rel := range liveHashes {
			rels = append(rels, rel)
		}
		sort.Strings(rels)

		fp := sha256.New()
		for _, rel := range rels {
			fp.Write([]byte("A:"))
			fp.Write([]byte(rel))
			fp.Write([]byte(":"))
			fp.Write([]byte(liveHashes[rel]))
			fp.Write([]byte("\n"))
		}

		summary.HasChanges = true
		summary.AddedCount = len(rels)
		summary.ChangedCount = len(rels)
		if len(rels) > maxReportedChangedFiles {
			summary.ChangedFiles = rels[:maxReportedChangedFiles]
		} else {
			summary.ChangedFiles = rels
		}
		summary.Fingerprint = hex.EncodeToString(fp.Sum(nil))
		return summary, nil
	}

	type diffEntry struct {
		status string
		rel    string
		liveH  string
		baseH  string
	}
	var diffs []diffEntry

	for rel, liveH := range liveHashes {
		baseH, exists := baseHashes[rel]
		if !exists {
			summary.AddedCount++
			diffs = append(diffs, diffEntry{status: "A", rel: rel, liveH: liveH})
		} else if liveH != baseH {
			summary.ModifiedCount++
			diffs = append(diffs, diffEntry{status: "M", rel: rel, liveH: liveH, baseH: baseH})
		}
	}
	for rel, baseH := range baseHashes {
		if _, locked := unreadableLive[rel]; locked {
			// File exists on disk but could not be hashed (e.g., transient lock by CS2); do not flag as deleted.
			continue
		}
		if _, exists := liveHashes[rel]; !exists {
			summary.DeletedCount++
			diffs = append(diffs, diffEntry{status: "D", rel: rel, baseH: baseH})
		}
	}

	summary.ChangedCount = len(diffs)
	if len(diffs) == 0 {
		return summary, nil
	}

	sort.Slice(diffs, func(i, j int) bool {
		if diffs[i].rel != diffs[j].rel {
			return diffs[i].rel < diffs[j].rel
		}
		return diffs[i].status < diffs[j].status
	})

	fp := sha256.New()
	limit := len(diffs)
	if limit > maxReportedChangedFiles {
		limit = maxReportedChangedFiles
	}
	summary.ChangedFiles = make([]string, 0, limit)
	for i, d := range diffs {
		fp.Write([]byte(d.status))
		fp.Write([]byte(":"))
		fp.Write([]byte(d.rel))
		fp.Write([]byte(":"))
		fp.Write([]byte(d.liveH))
		fp.Write([]byte(":"))
		fp.Write([]byte(d.baseH))
		fp.Write([]byte("\n"))
		if i < limit {
			summary.ChangedFiles = append(summary.ChangedFiles, d.rel)
		}
	}

	summary.HasChanges = true
	summary.Fingerprint = hex.EncodeToString(fp.Sum(nil))
	return summary, nil
}

const preRestoreSnapshotNote = "还原前自动留底"

func isIgnoredChangeDetectFile(relPath string) bool {
	normalized := strings.ReplaceAll(relPath, "\\", "/")
	base := strings.ToLower(path.Base(normalized))
	return base == "remotecache.vdf" || strings.HasSuffix(base, "_lastclouded")
}

func filterIgnoredFileHashes(hashes map[string]string) map[string]string {
	filtered := make(map[string]string, len(hashes))
	for rel, h := range hashes {
		if isIgnoredChangeDetectFile(rel) {
			continue
		}
		filtered[rel] = h
	}
	return filtered
}

func loadLatestBackupHashes(backupPath, accountID string) (map[string]string, bool, error) {
	m, err := loadManifest(backupPath, accountID)
	hasManifestHead := err == nil && m != nil && len(m.Snapshots) > 0 && len(m.Snapshots[0].FileHashes) > 0
	// Immediately after a restore, Snapshots[0] is the pre-restore archive ("还原前自动留底")
	// rather than the restored state. Compare against the synced userdata_backup mirror instead
	// so the change sniffer does not emit a false positive right after restoring.
	if hasManifestHead && m.Snapshots[0].Note != preRestoreSnapshotNote {
		return filterIgnoredFileHashes(m.Snapshots[0].FileHashes), true, nil
	}

	legacyDir := filepath.Join(backupPath, "userdata_backup", accountID, "730")
	fi, statErr := os.Stat(legacyDir)
	if statErr == nil && fi.IsDir() {
		hashes, _, hashErr := hashDirectoryFiles(legacyDir)
		if hashErr != nil {
			return nil, false, hashErr
		}
		if len(hashes) > 0 {
			return hashes, true, nil
		}
	}

	if hasManifestHead {
		return filterIgnoredFileHashes(m.Snapshots[0].FileHashes), true, nil
	}
	return nil, false, nil
}

func hashDirectoryFiles(rootDir string) (map[string]string, map[string]struct{}, error) {
	result := make(map[string]string)
	unreadable := make(map[string]struct{})
	err := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(rootDir, path)
		if relErr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if strings.HasPrefix(relSlash, "..") || isIgnoredChangeDetectFile(relSlash) {
			return nil
		}
		hash, _, hashErr := ComputeFileSHA256(path)
		if hashErr != nil {
			unreadable[relSlash] = struct{}{}
			return nil
		}
		result[relSlash] = hash
		return nil
	})
	return result, unreadable, err
}
