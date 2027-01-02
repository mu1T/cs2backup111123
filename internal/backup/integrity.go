package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cs2backup/internal/atomicfile"
)

// Snapshot integrity check statuses.
const (
	IntegrityStatusOK       = "ok"
	IntegrityStatusMissing  = "missing"
	IntegrityStatusTampered = "tampered"
	IntegrityStatusExtra    = "extra"
)

// SnapshotIntegrityFile reports the SHA-256 verification status for a single file inside a snapshot.
type SnapshotIntegrityFile struct {
	RelPath        string `json:"rel_path"`
	Status         string `json:"status"`
	ExpectedPrefix string `json:"expected_prefix,omitempty"`
	ActualPrefix   string `json:"actual_prefix,omitempty"`
	Size           int64  `json:"size,omitempty"`
}

// SnapshotIntegrityReport summarizes SHA-256 verification across all manifest and on-disk files in a snapshot.
type SnapshotIntegrityReport struct {
	AccountID     string                  `json:"account_id"`
	SnapshotID    string                  `json:"snapshot_id"`
	Healthy       bool                    `json:"healthy"`
	TotalChecked  int                     `json:"total_checked"`
	OKCount       int                     `json:"ok_count"`
	MissingCount  int                     `json:"missing_count"`
	TamperedCount int                     `json:"tampered_count"`
	ExtraCount    int                     `json:"extra_count"`
	SkippedCount  int                     `json:"skipped_count"`
	Files         []SnapshotIntegrityFile `json:"files"`
}

func hashPrefix(h string) string {
	trimmed := strings.ToLower(strings.TrimSpace(h))
	if len(trimmed) > 12 {
		return trimmed[:12]
	}
	return trimmed
}

// resolveSnapshotChildPath verifies relSlash stays strictly inside snapDir (guarding against
// Zip-Slip `..`, absolute paths, NUL bytes, and intermediate or leaf symlinks).
func resolveSnapshotChildPath(snapDir, relSlash string) (string, string, error) {
	if strings.TrimSpace(relSlash) == "" || strings.ContainsRune(relSlash, 0) {
		return "", "", fmt.Errorf("invalid relative path: %q", relSlash)
	}
	norm := strings.ReplaceAll(strings.TrimSpace(relSlash), `\`, "/")
	if strings.HasPrefix(norm, "/") || filepath.IsAbs(norm) || (len(norm) >= 2 && norm[1] == ':') {
		return "", "", fmt.Errorf("absolute path rejected: %q", relSlash)
	}
	parts := strings.Split(norm, "/")
	cur := snapDir
	cleanParts := make([]string, 0, len(parts))
	for _, seg := range parts {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", "", fmt.Errorf("path traversal rejected: %q", relSlash)
		}
		next, relName, err := atomicfile.ResolveSingleChild(cur, seg)
		if err != nil {
			return "", "", fmt.Errorf("path escapes snapshot dir: %q", relSlash)
		}
		if fi, lstatErr := atomicfile.LstatNoSymlink(next); lstatErr != nil {
			if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
				return "", "", lstatErr
			}
			// Return the remaining validated path so caller can distinguish missing from symlink.
			if !os.IsNotExist(lstatErr) {
				return "", "", lstatErr
			}
			full := filepath.Join(snapDir, filepath.FromSlash(strings.Join(append(cleanParts, parts[len(cleanParts):]...), "/")))
			return full, strings.Join(append(cleanParts, seg), "/"), os.ErrNotExist
		} else if fi.IsDir() {
			cur = next
			cleanParts = append(cleanParts, relName)
			continue
		} else {
			cur = next
			cleanParts = append(cleanParts, relName)
		}
	}
	if len(cleanParts) == 0 {
		return "", "", fmt.Errorf("empty relative path: %q", relSlash)
	}
	return cur, strings.Join(cleanParts, "/"), nil
}

// VerifySnapshotIntegrity re-hashes every file inside a snapshot against its manifest file_hashes
// and reports ok, missing, tampered, and extra files. Guards against Zip-Slip and symlink traversal.
func VerifySnapshotIntegrity(backupPath, accountID, snapshotID string) (*SnapshotIntegrityReport, error) {
	if strings.TrimSpace(backupPath) == "" || strings.TrimSpace(accountID) == "" || strings.TrimSpace(snapshotID) == "" {
		return nil, errors.New("backup path, account ID, and snapshot ID cannot be empty")
	}

	snapshotsRoot := filepath.Join(filepath.Clean(backupPath), "snapshots")
	acctDir, _, err := atomicfile.ResolveSingleChild(snapshotsRoot, accountID)
	if err != nil {
		return nil, fmt.Errorf("非法的账号 ID: %s", accountID)
	}
	if _, err := atomicfile.LstatNoSymlink(acctDir); err != nil {
		if errors.Is(err, atomicfile.ErrSymlinkRejected) {
			return nil, fmt.Errorf("拒绝读取符号链接账号目录: %s", accountID)
		}
		return nil, err
	}

	snapDir, _, err := atomicfile.ResolveSingleChild(acctDir, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("非法的快照 ID: %s", snapshotID)
	}
	snapFI, err := atomicfile.LstatNoSymlink(snapDir)
	if err != nil {
		if errors.Is(err, atomicfile.ErrSymlinkRejected) {
			return nil, fmt.Errorf("拒绝校验符号链接快照目录: %s", snapshotID)
		}
		return nil, fmt.Errorf("快照目录不存在: %s", snapshotID)
	}
	if !snapFI.IsDir() {
		return nil, fmt.Errorf("快照路径不是目录: %s", snapshotID)
	}

	m, err := loadManifest(backupPath, accountID)
	if err != nil {
		return nil, err
	}

	var targetSnap *SnapshotInfo
	for i := range m.Snapshots {
		if m.Snapshots[i].ID == snapshotID {
			targetSnap = &m.Snapshots[i]
			break
		}
	}
	if targetSnap == nil {
		return nil, fmt.Errorf("快照 %s 不存在", snapshotID)
	}

	report := &SnapshotIntegrityReport{
		AccountID:  accountID,
		SnapshotID: snapshotID,
		Files:      make([]SnapshotIntegrityFile, 0, len(targetSnap.FileHashes)),
	}

	seenExpected := make(map[string]bool, len(targetSnap.FileHashes))

	relKeys := make([]string, 0, len(targetSnap.FileHashes))
	for rel := range targetSnap.FileHashes {
		relKeys = append(relKeys, rel)
	}
	sort.Strings(relKeys)

	for _, rel := range relKeys {
		expected := strings.ToLower(strings.TrimSpace(targetSnap.FileHashes[rel]))
		normKey := strings.ReplaceAll(rel, `\`, "/")
		seenExpected[normKey] = true

		absFile, cleanRel, resErr := resolveSnapshotChildPath(snapDir, rel)
		if resErr != nil {
			if errors.Is(resErr, os.ErrNotExist) {
				report.MissingCount++
				report.Files = append(report.Files, SnapshotIntegrityFile{
					RelPath:        normKey,
					Status:         IntegrityStatusMissing,
					ExpectedPrefix: hashPrefix(expected),
				})
				continue
			}
			// Symlink or traversal attempt: fail closed as tampered and record skipped count.
			report.TamperedCount++
			report.SkippedCount++
			report.Files = append(report.Files, SnapshotIntegrityFile{
				RelPath:        normKey,
				Status:         IntegrityStatusTampered,
				ExpectedPrefix: hashPrefix(expected),
			})
			continue
		}

		fi, lstatErr := atomicfile.LstatNoSymlink(absFile)
		if lstatErr != nil {
			if errors.Is(lstatErr, atomicfile.ErrSymlinkRejected) {
				report.TamperedCount++
				report.SkippedCount++
				report.Files = append(report.Files, SnapshotIntegrityFile{
					RelPath:        cleanRel,
					Status:         IntegrityStatusTampered,
					ExpectedPrefix: hashPrefix(expected),
				})
				continue
			}
			report.MissingCount++
			report.Files = append(report.Files, SnapshotIntegrityFile{
				RelPath:        cleanRel,
				Status:         IntegrityStatusMissing,
				ExpectedPrefix: hashPrefix(expected),
			})
			continue
		}
		if fi.IsDir() || !fi.Mode().IsRegular() {
			report.MissingCount++
			report.Files = append(report.Files, SnapshotIntegrityFile{
				RelPath:        cleanRel,
				Status:         IntegrityStatusMissing,
				ExpectedPrefix: hashPrefix(expected),
			})
			continue
		}

		actualHash, sz, hashErr := ComputeFileSHA256(absFile)
		if hashErr != nil {
			report.TamperedCount++
			report.Files = append(report.Files, SnapshotIntegrityFile{
				RelPath:        cleanRel,
				Status:         IntegrityStatusTampered,
				ExpectedPrefix: hashPrefix(expected),
			})
			continue
		}
		actualLower := strings.ToLower(actualHash)
		if actualLower == expected {
			report.OKCount++
			report.Files = append(report.Files, SnapshotIntegrityFile{
				RelPath:        cleanRel,
				Status:         IntegrityStatusOK,
				ExpectedPrefix: hashPrefix(expected),
				ActualPrefix:   hashPrefix(actualLower),
				Size:           sz,
			})
		} else {
			report.TamperedCount++
			report.Files = append(report.Files, SnapshotIntegrityFile{
				RelPath:        cleanRel,
				Status:         IntegrityStatusTampered,
				ExpectedPrefix: hashPrefix(expected),
				ActualPrefix:   hashPrefix(actualLower),
				Size:           sz,
			})
		}
	}

	// Scan snapshot dir for extra files not listed in manifest (never follow symlinks).
	_ = filepath.WalkDir(snapDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if d.Type()&os.ModeSymlink != 0 {
				report.SkippedCount++
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(snapDir, path)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 {
			if !seenExpected[relSlash] {
				report.ExtraCount++
				report.SkippedCount++
				report.Files = append(report.Files, SnapshotIntegrityFile{
					RelPath: relSlash,
					Status:  IntegrityStatusExtra,
				})
			}
			return nil
		}
		if seenExpected[relSlash] {
			return nil
		}
		actualHash, sz, hashErr := ComputeFileSHA256(path)
		entry := SnapshotIntegrityFile{
			RelPath: relSlash,
			Status:  IntegrityStatusExtra,
			Size:    sz,
		}
		if hashErr == nil {
			entry.ActualPrefix = hashPrefix(actualHash)
		}
		report.ExtraCount++
		report.Files = append(report.Files, entry)
		return nil
	})

	statusOrder := map[string]int{
		IntegrityStatusTampered: 0,
		IntegrityStatusMissing:  1,
		IntegrityStatusExtra:    2,
		IntegrityStatusOK:       3,
	}
	sort.Slice(report.Files, func(i, j int) bool {
		oi := statusOrder[report.Files[i].Status]
		oj := statusOrder[report.Files[j].Status]
		if oi != oj {
			return oi < oj
		}
		return report.Files[i].RelPath < report.Files[j].RelPath
	})

	report.TotalChecked = report.OKCount + report.MissingCount + report.TamperedCount + report.ExtraCount
	report.Healthy = report.MissingCount == 0 && report.TamperedCount == 0 && report.ExtraCount == 0
	return report, nil
}

// VerifySnapshotIntegrity re-hashes all files in the specified account snapshot against its manifest.
func (s *Service) VerifySnapshotIntegrity(accountID, snapshotID string) (*SnapshotIntegrityReport, error) {
	return VerifySnapshotIntegrity(s.GetBackupPath(), accountID, snapshotID)
}
