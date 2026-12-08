package backup

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MaxDiffFileSize caps single-file size for line-by-line Myers diff to prevent excessive memory allocation.
const MaxDiffFileSize = 2 * 1024 * 1024

const binarySniffBytes = 8 * 1024

// DiffType represents the status of a line in a diff.
type DiffType string

const (
	DiffSame DiffType = "same"
	DiffAdd  DiffType = "add"
	DiffDel  DiffType = "del"
	DiffMod  DiffType = "mod"
)

// DiffLine represents a single line in a diff comparison.
type DiffLine struct {
	Type       DiffType `json:"type"`
	OldLineNum int      `json:"old_line_num"`
	NewLineNum int      `json:"new_line_num"`
	Content    string   `json:"content"`
	OldContent string   `json:"old_content,omitempty"`
}

// DiffResult holds all diff lines along with change counters.
type DiffResult struct {
	Lines    []DiffLine `json:"lines"`
	AddCount int        `json:"add_count"`
	DelCount int        `json:"del_count"`
	ModCount int        `json:"mod_count"`
}

// FileDiffItem represents diff comparison for a specific file between snapshot and live config.
type FileDiffItem struct {
	RelPath      string      `json:"rel_path"`
	Status       string      `json:"status"` // "modified", "added", "deleted", "identical"
	SnapshotHash string      `json:"snapshot_hash,omitempty"`
	LiveHash     string      `json:"live_hash,omitempty"`
	Diff         *DiffResult `json:"diff,omitempty"`
}

// splitLines breaks a text into lines with CRLF normalization.
func splitLines(text string) []string {
	if text == "" {
		return []string{}
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	// If the file ends with a trailing newline, drop the trailing empty line
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

type rawDiffOp struct {
	opType     DiffType
	oldLineNum int
	newLineNum int
	content    string
}

// ComputeTextDiff computes line-by-line differences using Myers' SES algorithm with modification pairing.
func ComputeTextDiff(a, b []string) *DiffResult {
	n := len(a)
	m := len(b)

	if n == 0 && m == 0 {
		return &DiffResult{
			Lines: []DiffLine{},
		}
	}

	if n == 0 {
		lines := make([]DiffLine, 0, m)
		for j, line := range b {
			lines = append(lines, DiffLine{
				Type:       DiffAdd,
				OldLineNum: 0,
				NewLineNum: j + 1,
				Content:    line,
			})
		}
		return &DiffResult{
			Lines:    lines,
			AddCount: m,
		}
	}

	if m == 0 {
		lines := make([]DiffLine, 0, n)
		for i, line := range a {
			lines = append(lines, DiffLine{
				Type:       DiffDel,
				OldLineNum: i + 1,
				NewLineNum: 0,
				Content:    line,
			})
		}
		return &DiffResult{
			Lines:    lines,
			DelCount: n,
		}
	}

	max := n + m
	offset := max
	v := make([]int, 2*max+1)
	v[offset+1] = 0

	history := make([][]int, 0, max+1)
	var finalD int
	found := false

	for d := 0; d <= max; d++ {
		vCopy := make([]int, len(v))
		copy(vCopy, v)
		history = append(history, vCopy)

		for k := -d; k <= d; k += 2 {
			kIdx := offset + k
			var x int
			if k == -d || (k != d && v[kIdx-1] < v[kIdx+1]) {
				x = v[kIdx+1] // vertical move (add)
			} else {
				x = v[kIdx-1] + 1 // horizontal move (delete)
			}
			y := x - k

			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[kIdx] = x

			if x >= n && y >= m {
				finalD = d
				found = true
				break
			}
		}
		if found {
			break
		}
	}

	// Backtrack Myers graph
	x := n
	y := m
	rawOps := make([]rawDiffOp, 0, n+m)

	for d := finalD; d > 0; d-- {
		k := x - y
		prevV := history[d]
		kIdx := offset + k

		var prevK int
		if k == -d || (k != d && prevV[kIdx-1] < prevV[kIdx+1]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := prevV[offset+prevK]
		prevY := prevX - prevK

		for x > prevX && y > prevY {
			rawOps = append(rawOps, rawDiffOp{
				opType:     DiffSame,
				oldLineNum: x,
				newLineNum: y,
				content:    a[x-1],
			})
			x--
			y--
		}

		if prevX == x {
			// Add
			rawOps = append(rawOps, rawDiffOp{
				opType:     DiffAdd,
				oldLineNum: 0,
				newLineNum: y,
				content:    b[prevY],
			})
		} else {
			// Delete
			rawOps = append(rawOps, rawDiffOp{
				opType:     DiffDel,
				oldLineNum: x,
				newLineNum: 0,
				content:    a[prevX],
			})
		}
		x = prevX
		y = prevY
	}

	for x > 0 && y > 0 {
		rawOps = append(rawOps, rawDiffOp{
			opType:     DiffSame,
			oldLineNum: x,
			newLineNum: y,
			content:    a[x-1],
		})
		x--
		y--
	}

	// Reverse to restore forward sequential order
	for i, j := 0, len(rawOps)-1; i < j; i, j = i+1, j-1 {
		rawOps[i], rawOps[j] = rawOps[j], rawOps[i]
	}

	// Pair consecutive dels and adds into DiffMod
	var finalLines []DiffLine
	var addCount, delCount, modCount int

	idx := 0
	for idx < len(rawOps) {
		if rawOps[idx].opType == DiffSame {
			finalLines = append(finalLines, DiffLine{
				Type:       DiffSame,
				OldLineNum: rawOps[idx].oldLineNum,
				NewLineNum: rawOps[idx].newLineNum,
				Content:    rawOps[idx].content,
			})
			idx++
			continue
		}

		// Gather contiguous block of deletes and adds
		var chunkDels []rawDiffOp
		var chunkAdds []rawDiffOp
		for idx < len(rawOps) && rawOps[idx].opType != DiffSame {
			if rawOps[idx].opType == DiffDel {
				chunkDels = append(chunkDels, rawOps[idx])
			} else if rawOps[idx].opType == DiffAdd {
				chunkAdds = append(chunkAdds, rawOps[idx])
			}
			idx++
		}

		minLen := len(chunkDels)
		if len(chunkAdds) < minLen {
			minLen = len(chunkAdds)
		}

		// Pair into DiffMod
		for k := 0; k < minLen; k++ {
			finalLines = append(finalLines, DiffLine{
				Type:       DiffMod,
				OldLineNum: chunkDels[k].oldLineNum,
				NewLineNum: chunkAdds[k].newLineNum,
				Content:    chunkAdds[k].content,
				OldContent: chunkDels[k].content,
			})
			modCount++
		}

		// Remaining dels
		for k := minLen; k < len(chunkDels); k++ {
			finalLines = append(finalLines, DiffLine{
				Type:       DiffDel,
				OldLineNum: chunkDels[k].oldLineNum,
				NewLineNum: 0,
				Content:    chunkDels[k].content,
			})
			delCount++
		}

		// Remaining adds
		for k := minLen; k < len(chunkAdds); k++ {
			finalLines = append(finalLines, DiffLine{
				Type:       DiffAdd,
				OldLineNum: 0,
				NewLineNum: chunkAdds[k].newLineNum,
				Content:    chunkAdds[k].content,
			})
			addCount++
		}
	}

	return &DiffResult{
		Lines:    finalLines,
		AddCount: addCount,
		DelCount: delCount,
		ModCount: modCount,
	}
}

// GetTextDiff compares two strings and returns a DiffResult.
func GetTextDiff(textA, textB string) (*DiffResult, error) {
	linesA := splitLines(textA)
	linesB := splitLines(textB)
	return ComputeTextDiff(linesA, linesB), nil
}

// checkDiffGuardrail inspects a file before reading it into memory for line-level diffing.
// It rejects files exceeding MaxDiffFileSize or containing a NUL byte in the first 8 KB.
func checkDiffGuardrail(path string) (skipReason string, exists bool, err error) {
	if path == "" {
		return "", false, nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if fi.Size() > MaxDiffFileSize {
		return "文件超过 2 MB，已跳过行级对比", true, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()

	var buf [binarySniffBytes]byte
	n, readErr := f.Read(buf[:])
	if readErr != nil && readErr != io.EOF {
		return "", false, readErr
	}
	if bytes.IndexByte(buf[:n], 0) >= 0 {
		return "二进制文件，已跳过文本对比", true, nil
	}
	return "", true, nil
}

func skippedDiffResult(reason string) *DiffResult {
	return &DiffResult{
		Lines: []DiffLine{
			{
				Type:    DiffSame,
				Content: reason,
			},
		},
	}
}

// CompareConfigFiles reads and compares two files line-by-line.
func CompareConfigFiles(pathA, pathB string) (*DiffResult, error) {
	reasonA, existsA, err := checkDiffGuardrail(pathA)
	if err != nil {
		return nil, fmt.Errorf("failed to inspect file A %s: %w", pathA, err)
	}
	if reasonA != "" {
		return skippedDiffResult(reasonA), nil
	}

	reasonB, existsB, err := checkDiffGuardrail(pathB)
	if err != nil {
		return nil, fmt.Errorf("failed to inspect file B %s: %w", pathB, err)
	}
	if reasonB != "" {
		return skippedDiffResult(reasonB), nil
	}

	var linesA, linesB []string

	if existsA {
		data, err := os.ReadFile(pathA)
		if err != nil {
			return nil, fmt.Errorf("failed to read file A %s: %w", pathA, err)
		}
		linesA = splitLines(string(data))
	}

	if existsB {
		data, err := os.ReadFile(pathB)
		if err != nil {
			return nil, fmt.Errorf("failed to read file B %s: %w", pathB, err)
		}
		linesB = splitLines(string(data))
	}

	return ComputeTextDiff(linesA, linesB), nil
}

// compareDirectories compares all files in baseDir against targetDir, reusing CompareConfigFiles
// and its oversized/binary guardrails. Always returns a non-nil slice.
func compareDirectories(baseDir, targetDir string) []FileDiffItem {
	allRelPaths := make(map[string]bool)

	if bfi, err := os.Stat(baseDir); err == nil && bfi.IsDir() {
		_ = filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				rel, _ := filepath.Rel(baseDir, path)
				allRelPaths[filepath.ToSlash(rel)] = true
			}
			return nil
		})
	}

	if tfi, err := os.Stat(targetDir); err == nil && tfi.IsDir() {
		_ = filepath.WalkDir(targetDir, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				rel, _ := filepath.Rel(targetDir, path)
				allRelPaths[filepath.ToSlash(rel)] = true
			}
			return nil
		})
	}

	sortedPaths := make([]string, 0, len(allRelPaths))
	for rel := range allRelPaths {
		sortedPaths = append(sortedPaths, rel)
	}
	sort.Strings(sortedPaths)

	items := make([]FileDiffItem, 0, len(sortedPaths))

	for _, rel := range sortedPaths {
		baseFile := filepath.Join(baseDir, filepath.FromSlash(rel))
		targetFile := filepath.Join(targetDir, filepath.FromSlash(rel))

		hasBase := false
		if bfi, err := os.Stat(baseFile); err == nil && !bfi.IsDir() {
			hasBase = true
		}

		hasTarget := false
		if tfi, err := os.Stat(targetFile); err == nil && !tfi.IsDir() {
			hasTarget = true
		}

		item := FileDiffItem{
			RelPath: rel,
		}

		if hasBase && hasTarget {
			baseHash, _, _ := computeFileSHA256(baseFile)
			targetHash, _, _ := computeFileSHA256(targetFile)
			item.SnapshotHash = baseHash
			item.LiveHash = targetHash

			diff, _ := CompareConfigFiles(baseFile, targetFile)
			item.Diff = diff

			if baseHash == targetHash {
				item.Status = "identical"
			} else {
				item.Status = "modified"
			}
		} else if hasBase && !hasTarget {
			item.Status = "deleted"
			baseHash, _, _ := computeFileSHA256(baseFile)
			item.SnapshotHash = baseHash
			diff, _ := CompareConfigFiles(baseFile, "")
			item.Diff = diff
		} else if !hasBase && hasTarget {
			item.Status = "added"
			targetHash, _, _ := computeFileSHA256(targetFile)
			item.LiveHash = targetHash
			diff, _ := CompareConfigFiles("", targetFile)
			item.Diff = diff
		}

		items = append(items, item)
	}

	return items
}

// CompareSnapshotWithLive compares all files in a snapshot against live Steam userdata.
func CompareSnapshotWithLive(steamPath, backupPath, accountID, snapshotID string) ([]FileDiffItem, error) {
	snapshotDir := filepath.Join(backupPath, "snapshots", accountID, snapshotID)
	fi, err := os.Stat(snapshotDir)
	if err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("快照目录不存在: %s", snapshotDir)
	}

	liveDir := filepath.Join(steamPath, "userdata", accountID, "730")
	return compareDirectories(snapshotDir, liveDir), nil
}

// CompareSnapshots compares all files between two snapshots belonging to the same account.
func CompareSnapshots(backupPath, accountID, baseSnapshotID, targetSnapshotID string) ([]FileDiffItem, error) {
	if backupPath == "" || accountID == "" || baseSnapshotID == "" || targetSnapshotID == "" {
		return nil, fmt.Errorf("backup path, account ID, base snapshot ID, and target snapshot ID cannot be empty")
	}

	baseDir := filepath.Join(backupPath, "snapshots", accountID, baseSnapshotID)
	if fi, err := os.Stat(baseDir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("基准快照目录不存在: %s", baseDir)
	}

	targetDir := filepath.Join(backupPath, "snapshots", accountID, targetSnapshotID)
	if fi, err := os.Stat(targetDir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("目标快照目录不存在: %s", targetDir)
	}

	return compareDirectories(baseDir, targetDir), nil
}
