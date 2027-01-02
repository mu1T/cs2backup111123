package webdav

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/backup"
	"cs2backup/internal/steam"
)

const (
	// RemoteIndexPath is the manifest path under <remote_path>/index.json.
	RemoteIndexPath = "index.json"
	// RemoteSnapshotsDir is the snapshot ZIP folder under <remote_path>/snapshots/.
	RemoteSnapshotsDir = "snapshots"

	remoteIndexSchemaVersion      = 1
	snapshotManifestSchemaVersion = 1
	maxRemoteIndexBytes           = 10 * 1024 * 1024
	maxSnapshotFiles              = 2000
	maxSnapshotUncompressedBytes  = 128 * 1024 * 1024
)

// RemoteIndex is stored at <remote_path>/index.json on the WebDAV server.
type RemoteIndex struct {
	SchemaVersion int                   `json:"schema_version"`
	UpdatedAt     string                `json:"updated_at"`
	Snapshots     []RemoteSnapshotEntry `json:"snapshots"`
}

// RemoteSnapshotEntry records metadata for one immutable snapshot ZIP stored on WebDAV.
type RemoteSnapshotEntry struct {
	AccountID      string `json:"account_id"`
	SnapshotID     string `json:"snapshot_id"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
	ManifestSHA256 string `json:"manifest_sha256"`
	ZipSHA256      string `json:"zip_sha256"`
	ZipSize        int64  `json:"zip_size"`
	Note           string `json:"note,omitempty"`
	DeviceName     string `json:"device_name,omitempty"`
	RemoteFile     string `json:"remote_file"`
}

// SnapshotZipManifest is embedded as manifest.json inside each snapshot ZIP archive.
type SnapshotZipManifest struct {
	SchemaVersion         int               `json:"schema_version"`
	AccountID             string            `json:"account_id"`
	SnapshotID            string            `json:"snapshot_id"`
	CreatedAt             string            `json:"created_at"`
	Note                  string            `json:"note,omitempty"`
	LaunchOptions         string            `json:"launch_options,omitempty"`
	LaunchOptionsCaptured bool              `json:"launch_options_captured,omitempty"`
	TotalFiles            int               `json:"total_files"`
	TotalBytes            int64             `json:"total_bytes"`
	FileHashes            map[string]string `json:"file_hashes"`
}

// SyncItem describes a single snapshot planned or processed during sync.
type SyncItem struct {
	AccountID      string `json:"account_id"`
	SnapshotID     string `json:"snapshot_id"`
	CreatedAt      string `json:"created_at,omitempty"`
	Note           string `json:"note,omitempty"`
	ManifestSHA256 string `json:"manifest_sha256,omitempty"`
	ZipSize        int64  `json:"zip_size,omitempty"`
	TotalFiles     int    `json:"total_files,omitempty"`
	RemoteFile     string `json:"remote_file,omitempty"`
	DeviceName     string `json:"device_name,omitempty"`
}

// SyncConflict describes a divergent snapshot where neither local nor remote data is overwritten.
type SyncConflict struct {
	AccountID            string `json:"account_id"`
	SnapshotID           string `json:"snapshot_id"`
	LocalCreatedAt       string `json:"local_created_at,omitempty"`
	RemoteCreatedAt      string `json:"remote_created_at,omitempty"`
	LocalManifestSHA256  string `json:"local_manifest_sha256"`
	RemoteManifestSHA256 string `json:"remote_manifest_sha256"`
	Action               string `json:"action"`
	PreservedID          string `json:"preserved_id,omitempty"`
	RemoteFile           string `json:"remote_file,omitempty"`
	Reason               string `json:"reason"`
}

// SyncPreview summarizes the dry-run comparison between local snapshots and remote index.json.
type SyncPreview struct {
	LocalTotal   int            `json:"local_total"`
	RemoteTotal  int            `json:"remote_total"`
	ToUpload     []SyncItem     `json:"to_upload"`
	ToDownload   []SyncItem     `json:"to_download"`
	SkippedCount int            `json:"skipped_count"`
	Conflicts    []SyncConflict `json:"conflicts"`
	CheckedAt    string         `json:"checked_at"`
}

// SyncResult summarizes an executed push, pull, or bidirectional WebDAV sync.
type SyncResult struct {
	Direction       string         `json:"direction"`
	StartedAt       string         `json:"started_at"`
	CompletedAt     string         `json:"completed_at"`
	Uploaded        []SyncItem     `json:"uploaded"`
	Downloaded      []SyncItem     `json:"downloaded"`
	SkippedCount    int            `json:"skipped_count"`
	Conflicts       []SyncConflict `json:"conflicts"`
	UploadedBytes   int64          `json:"uploaded_bytes"`
	DownloadedBytes int64          `json:"downloaded_bytes"`
	Summary         string         `json:"summary"`
}

// SyncOptions configures a PreviewSync or Sync operation.
type SyncOptions struct {
	BackupPath string
	ConfigDir  string
	DeviceName string
	Now        func() time.Time
}

type snapshotKey struct {
	accountID  string
	snapshotID string
}

type localSnapshotRecord struct {
	info           backup.SnapshotInfo
	dirPath        string
	fileHashes     map[string]string
	totalFiles     int
	totalBytes     int64
	manifestSHA256 string
}

// ComputeManifestSHA256 produces a deterministic digest over sorted payload file hashes and launch options.
func ComputeManifestSHA256(fileHashes map[string]string, launchOptions string, launchOptionsCaptured bool) string {
	keys := make([]string, 0, len(fileHashes))
	for k := range fileHashes {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	h := sha256.New()
	for _, k := range keys {
		norm := strings.ReplaceAll(strings.TrimSpace(k), `\`, "/")
		digest := strings.ToLower(strings.TrimSpace(fileHashes[k]))
		_, _ = io.WriteString(h, "file:")
		_, _ = io.WriteString(h, norm)
		_, _ = io.WriteString(h, "=")
		_, _ = io.WriteString(h, digest)
		_, _ = io.WriteString(h, "\n")
	}
	if launchOptionsCaptured {
		_, _ = io.WriteString(h, "launch_options:")
		_, _ = io.WriteString(h, steam.SanitizeLaunchOptions(launchOptions))
		_, _ = io.WriteString(h, "\n")
	}
	return hex.EncodeToString(h.Sum(nil))
}

func nowFunc(opts SyncOptions) time.Time {
	if opts.Now != nil {
		return opts.Now()
	}
	return time.Now()
}

func resolveDeviceName(opts SyncOptions) string {
	if name := strings.TrimSpace(opts.DeviceName); name != "" {
		return name
	}
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		return strings.TrimSpace(host)
	}
	return "CS2Backup"
}

func isSafeSingleSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." || len(seg) > 128 {
		return false
	}
	if strings.ContainsRune(seg, 0) || strings.ContainsAny(seg, `/\:`) || strings.Contains(seg, "..") {
		return false
	}
	for _, r := range seg {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return filepath.Base(seg) == seg && filepath.Clean(seg) == seg
}

func isUnsafeRelPath(rel string) bool {
	if strings.TrimSpace(rel) == "" || strings.ContainsRune(rel, 0) {
		return true
	}
	if strings.ContainsRune(rel, '\\') {
		return true
	}
	if strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) {
		return true
	}
	if len(rel) >= 2 && rel[1] == ':' {
		return true
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return true
		}
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return true
	}
	return false
}

func normalizeRemoteFilePath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("empty remote_file path")
	}
	if strings.Contains(trimmed, "://") || isUnsafeRelPath(trimmed) {
		return "", fmt.Errorf("unsafe remote_file path: %q", raw)
	}
	return path.Clean(trimmed), nil
}

// loadRemoteIndex fetches <remote_path>/index.json. Returns an empty index on HTTP 404.
func loadRemoteIndex(ctx context.Context, client *Client) (*RemoteIndex, error) {
	data, err := client.Get(ctx, RemoteIndexPath, maxRemoteIndexBytes)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return &RemoteIndex{
				SchemaVersion: remoteIndexSchemaVersion,
				Snapshots:     []RemoteSnapshotEntry{},
			}, nil
		}
		return nil, fmt.Errorf("获取远程同步索引 index.json 失败: %w", err)
	}

	var idx RemoteIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("解析远程同步索引 index.json 失败（为防止数据丢失已中止覆盖）: %w", err)
	}
	if idx.SchemaVersion == 0 {
		idx.SchemaVersion = remoteIndexSchemaVersion
	}
	if idx.Snapshots == nil {
		idx.Snapshots = []RemoteSnapshotEntry{}
	}
	return &idx, nil
}

func saveRemoteIndex(ctx context.Context, client *Client, idx *RemoteIndex, now time.Time) error {
	if idx == nil {
		return errors.New("remote index is nil")
	}
	idx.SchemaVersion = remoteIndexSchemaVersion
	idx.UpdatedAt = now.Format(time.RFC3339)

	sort.Slice(idx.Snapshots, func(i, j int) bool {
		if idx.Snapshots[i].AccountID != idx.Snapshots[j].AccountID {
			return idx.Snapshots[i].AccountID < idx.Snapshots[j].AccountID
		}
		if idx.Snapshots[i].CreatedAt != idx.Snapshots[j].CreatedAt {
			return idx.Snapshots[i].CreatedAt > idx.Snapshots[j].CreatedAt
		}
		return idx.Snapshots[i].SnapshotID > idx.Snapshots[j].SnapshotID
	})

	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化远程索引失败: %w", err)
	}
	if err := client.Put(ctx, RemoteIndexPath, data, "application/json; charset=utf-8"); err != nil {
		return fmt.Errorf("上传远程索引 index.json 失败: %w", err)
	}
	return nil
}

// scanLocalSnapshots enumerates all local account snapshots under <backupPath>/snapshots/.
func scanLocalSnapshots(backupPath, configDir string) ([]localSnapshotRecord, error) {
	if strings.TrimSpace(backupPath) == "" {
		return nil, errors.New("backup path cannot be empty")
	}
	snapshotsRoot := filepath.Join(filepath.Clean(backupPath), "snapshots")
	entries, err := os.ReadDir(snapshotsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return []localSnapshotRecord{}, nil
		}
		return nil, fmt.Errorf("读取本地快照根目录失败: %w", err)
	}

	accountIDs := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") || !isSafeSingleSegment(name) {
			continue
		}
		accountIDs = append(accountIDs, name)
	}
	sort.Strings(accountIDs)

	records := make([]localSnapshotRecord, 0)
	for _, accountID := range accountIDs {
		snaps, err := backup.GetSnapshotsWithConfig(backupPath, accountID, configDir)
		if err != nil {
			continue
		}
		acctDir := filepath.Join(snapshotsRoot, accountID)
		for _, snap := range snaps {
			if !isSafeSingleSegment(snap.ID) {
				continue
			}
			snapDir, _, resErr := atomicfile.ResolveSingleChild(acctDir, snap.ID)
			if resErr != nil {
				continue
			}
			fi, lstatErr := atomicfile.LstatNoSymlink(snapDir)
			if lstatErr != nil || !fi.IsDir() {
				continue
			}
			fileHashes, totalFiles, totalBytes, hashErr := hashSnapshotDirectory(snapDir)
			if hashErr != nil || totalFiles == 0 {
				continue
			}
			manifestDigest := ComputeManifestSHA256(fileHashes, snap.LaunchOptions, snap.LaunchOptionsCaptured)
			infoCopy := snap
			infoCopy.AccountID = accountID
			infoCopy.FileHashes = fileHashes
			infoCopy.TotalFiles = totalFiles
			infoCopy.TotalBytes = totalBytes
			records = append(records, localSnapshotRecord{
				info:           infoCopy,
				dirPath:        snapDir,
				fileHashes:     fileHashes,
				totalFiles:     totalFiles,
				totalBytes:     totalBytes,
				manifestSHA256: manifestDigest,
			})
		}
	}

	sort.Slice(records, func(i, j int) bool {
		if records[i].info.AccountID != records[j].info.AccountID {
			return records[i].info.AccountID < records[j].info.AccountID
		}
		if records[i].info.CreatedAt != records[j].info.CreatedAt {
			return records[i].info.CreatedAt > records[j].info.CreatedAt
		}
		return records[i].info.ID > records[j].info.ID
	})
	return records, nil
}

func hashSnapshotDirectory(snapDir string) (map[string]string, int, int64, error) {
	fileHashes := make(map[string]string)
	var totalFiles int
	var totalBytes int64

	err := filepath.WalkDir(snapDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		fi, err := os.Lstat(p)
		if err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(snapDir, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if isUnsafeRelPath(relSlash) {
			return fmt.Errorf("unsafe local snapshot file path: %q", relSlash)
		}
		digest, sz, err := backup.ComputeFileSHA256(p)
		if err != nil {
			return err
		}
		fileHashes[relSlash] = strings.ToLower(digest)
		totalFiles++
		totalBytes += sz
		return nil
	})
	return fileHashes, totalFiles, totalBytes, err
}

// buildSnapshotZip packs one local snapshot directory + manifest.json into an immutable ZIP archive.
func buildSnapshotZip(rec localSnapshotRecord, manifestSnapshotID string) ([]byte, string, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	snapID := strings.TrimSpace(manifestSnapshotID)
	if snapID == "" {
		snapID = rec.info.ID
	}

	manifest := SnapshotZipManifest{
		SchemaVersion:         snapshotManifestSchemaVersion,
		AccountID:             rec.info.AccountID,
		SnapshotID:            snapID,
		CreatedAt:             rec.info.CreatedAt,
		Note:                  rec.info.Note,
		LaunchOptions:         steam.SanitizeLaunchOptions(rec.info.LaunchOptions),
		LaunchOptionsCaptured: rec.info.LaunchOptionsCaptured,
		TotalFiles:            rec.totalFiles,
		TotalBytes:            rec.totalBytes,
		FileHashes:            rec.fileHashes,
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, "", fmt.Errorf("序列化快照 manifest.json 失败: %w", err)
	}
	mw, err := zw.Create("manifest.json")
	if err != nil {
		return nil, "", err
	}
	if _, err := mw.Write(manifestBytes); err != nil {
		return nil, "", err
	}

	relPaths := make([]string, 0, len(rec.fileHashes))
	for rel := range rec.fileHashes {
		relPaths = append(relPaths, rel)
	}
	sort.Strings(relPaths)

	for _, relSlash := range relPaths {
		srcPath := filepath.Join(rec.dirPath, filepath.FromSlash(relSlash))
		fi, err := atomicfile.LstatNoSymlink(srcPath)
		if err != nil {
			return nil, "", fmt.Errorf("读取快照文件 %s 失败: %w", relSlash, err)
		}
		if !fi.Mode().IsRegular() {
			continue
		}
		hdr, err := zip.FileInfoHeader(fi)
		if err != nil {
			return nil, "", err
		}
		hdr.Name = "files/" + relSlash
		hdr.Method = zip.Deflate

		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, "", err
		}
		srcFile, err := os.Open(srcPath)
		if err != nil {
			return nil, "", err
		}
		_, copyErr := io.Copy(w, srcFile)
		_ = srcFile.Close()
		if copyErr != nil {
			return nil, "", fmt.Errorf("写入快照文件 %s 到 ZIP 失败: %w", relSlash, copyErr)
		}
	}

	if err := zw.Close(); err != nil {
		return nil, "", fmt.Errorf("关闭快照 ZIP 失败: %w", err)
	}

	zipBytes := buf.Bytes()
	sum := sha256.Sum256(zipBytes)
	return zipBytes, hex.EncodeToString(sum[:]), nil
}

// validateSnapshotZip verifies ZIP integrity, Zip-Slip protection, non-empty manifest,
// manifest digest match, and per-file SHA-256 BEFORE any target directory is created on disk.
func validateSnapshotZip(zipPath string, expectedEntry RemoteSnapshotEntry, actualZipSHA256 string) (*SnapshotZipManifest, map[string]*zip.File, error) {
	expectedZipHash := strings.ToLower(strings.TrimSpace(expectedEntry.ZipSHA256))
	if expectedZipHash == "" {
		return nil, nil, errors.New("远程索引缺少 zip_sha256 校验值，拒绝解压")
	}
	if strings.ToLower(actualZipSHA256) != expectedZipHash {
		return nil, nil, fmt.Errorf("快照 ZIP 校验和不匹配 (期望 %s, 实际 %s)", expectedZipHash, actualZipSHA256)
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, nil, fmt.Errorf("打开快照 ZIP 失败: %w", err)
	}
	defer zr.Close()

	if len(zr.File) > maxSnapshotFiles+1 {
		return nil, nil, fmt.Errorf("快照 ZIP 文件数量超过安全限制 (%d)", maxSnapshotFiles)
	}

	var manifestFile *zip.File
	payloadEntries := make(map[string]*zip.File, len(zr.File))
	seenNames := make(map[string]bool, len(zr.File))
	var totalUncompressed uint64

	for _, f := range zr.File {
		rawName := f.Name
		if strings.ContainsRune(rawName, 0) || strings.ContainsRune(rawName, '\\') {
			return nil, nil, fmt.Errorf("检测到非法 ZIP 路径字符 (Zip-Slip 防护): %q", rawName)
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, nil, fmt.Errorf("拒绝包含符号链接的快照 ZIP 条目: %q", rawName)
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(rawName, "/") {
			dirTrimmed := strings.TrimRight(rawName, "/")
			if dirTrimmed != "" && isUnsafeRelPath(dirTrimmed) {
				return nil, nil, fmt.Errorf("检测到 Zip-Slip 目录穿越条目: %q", rawName)
			}
			continue
		}
		if isUnsafeRelPath(rawName) {
			return nil, nil, fmt.Errorf("检测到 Zip-Slip 路径穿越条目: %q", rawName)
		}
		normName := path.Clean(rawName)
		if seenNames[normName] {
			return nil, nil, fmt.Errorf("检测到重复的 ZIP 条目: %q", normName)
		}
		seenNames[normName] = true

		totalUncompressed += f.UncompressedSize64
		if totalUncompressed > maxSnapshotUncompressedBytes {
			return nil, nil, errors.New("快照 ZIP 解压后体积超过安全限制")
		}

		if normName == "manifest.json" {
			manifestFile = f
			continue
		}
		payloadEntries[normName] = f
	}

	if manifestFile == nil {
		return nil, nil, errors.New("快照 ZIP 缺少 manifest.json")
	}

	mrc, err := manifestFile.Open()
	if err != nil {
		return nil, nil, fmt.Errorf("读取快照 manifest.json 失败: %w", err)
	}
	manifestData, readErr := io.ReadAll(io.LimitReader(mrc, maxRemoteIndexBytes+1))
	_ = mrc.Close()
	if readErr != nil {
		return nil, nil, fmt.Errorf("读取快照 manifest.json 内容失败: %w", readErr)
	}
	if int64(len(manifestData)) > maxRemoteIndexBytes {
		return nil, nil, errors.New("快照 manifest.json 体积超过限制")
	}

	var manifest SnapshotZipManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return nil, nil, fmt.Errorf("解析快照 manifest.json 失败: %w", err)
	}
	if len(manifest.FileHashes) == 0 {
		return nil, nil, errors.New("快照 manifest.json 为空（不包含任何文件校验项）")
	}
	if !isSafeSingleSegment(manifest.AccountID) || !isSafeSingleSegment(manifest.SnapshotID) {
		return nil, nil, errors.New("快照 manifest.json 包含非法账号或快照 ID")
	}
	if expectedEntry.AccountID != "" && manifest.AccountID != expectedEntry.AccountID {
		return nil, nil, fmt.Errorf("快照账号不匹配 (索引 %s, manifest %s)", expectedEntry.AccountID, manifest.AccountID)
	}

	computedManifestSHA := ComputeManifestSHA256(manifest.FileHashes, manifest.LaunchOptions, manifest.LaunchOptionsCaptured)
	expectedManifestSHA := strings.ToLower(strings.TrimSpace(expectedEntry.ManifestSHA256))
	if expectedManifestSHA == "" {
		return nil, nil, errors.New("远程索引缺少 manifest_sha256 校验值")
	}
	if computedManifestSHA != expectedManifestSHA {
		return nil, nil, fmt.Errorf("快照 manifest_sha256 不匹配 (期望 %s, 实际 %s)", expectedManifestSHA, computedManifestSHA)
	}

	// Verify every manifest file exists in the ZIP and its streaming SHA-256 matches.
	covered := make(map[string]bool, len(manifest.FileHashes))
	validatedFiles := make(map[string]*zip.File, len(manifest.FileHashes))
	var actualUncompressed int64

	for relPath, expectedFileHash := range manifest.FileHashes {
		if isUnsafeRelPath(relPath) {
			return nil, nil, fmt.Errorf("manifest.json 包含非法相对路径 (Zip-Slip 防护): %q", relPath)
		}
		cleanRel := path.Clean(relPath)
		expectedFileHash = strings.ToLower(strings.TrimSpace(expectedFileHash))
		if expectedFileHash == "" {
			return nil, nil, fmt.Errorf("manifest.json 中文件 %q 缺少 SHA-256", cleanRel)
		}

		zipKey := "files/" + cleanRel
		zf, ok := payloadEntries[zipKey]
		if !ok {
			zipKey = cleanRel
			zf, ok = payloadEntries[zipKey]
		}
		if !ok {
			return nil, nil, fmt.Errorf("快照 ZIP 缺少 manifest 声明的文件: %s", cleanRel)
		}
		covered[zipKey] = true

		rc, err := zf.Open()
		if err != nil {
			return nil, nil, fmt.Errorf("打开 ZIP 文件条目 %s 失败: %w", cleanRel, err)
		}
		hasher := sha256.New()
		n, copyErr := io.Copy(hasher, io.LimitReader(rc, maxSnapshotUncompressedBytes-actualUncompressed+1))
		_ = rc.Close()
		if copyErr != nil {
			return nil, nil, fmt.Errorf("读取 ZIP 文件条目 %s 失败: %w", cleanRel, copyErr)
		}
		actualUncompressed += n
		if actualUncompressed > maxSnapshotUncompressedBytes {
			return nil, nil, errors.New("快照 ZIP 实际解压字节数超过安全限制")
		}
		actualFileHash := hex.EncodeToString(hasher.Sum(nil))
		if actualFileHash != expectedFileHash {
			return nil, nil, fmt.Errorf("文件 %s SHA-256 校验失败 (期望 %s, 实际 %s)", cleanRel, expectedFileHash, actualFileHash)
		}
		validatedFiles[cleanRel] = zf
	}

	// Reject any unlisted payload files inside the ZIP.
	for name := range payloadEntries {
		if !covered[name] {
			return nil, nil, fmt.Errorf("快照 ZIP 包含未在 manifest.json 中声明的文件: %s", name)
		}
	}

	return &manifest, validatedFiles, nil
}

// extractValidatedSnapshotZip atomically extracts a pre-validated snapshot ZIP into
// <backupPath>/snapshots/<accountID>/<targetSnapshotID> and registers it in snapshot_manifest.json.
func extractValidatedSnapshotZip(zipPath, backupPath, accountID, targetSnapshotID string, manifest *SnapshotZipManifest, noteOverride string) (*backup.SnapshotInfo, error) {
	if !isSafeSingleSegment(accountID) || !isSafeSingleSegment(targetSnapshotID) {
		return nil, errors.New("非法的账号或快照目标 ID")
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	byName := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			continue
		}
		byName[path.Clean(f.Name)] = f
	}

	snapshotsRoot := filepath.Join(filepath.Clean(backupPath), "snapshots")
	acctDir := filepath.Join(snapshotsRoot, accountID)
	if err := os.MkdirAll(acctDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建快照账号目录失败: %w", err)
	}
	if _, err := atomicfile.LstatNoSymlink(acctDir); err != nil {
		return nil, fmt.Errorf("拒绝写入符号链接快照账号目录: %w", err)
	}

	finalDir, _, err := atomicfile.ResolveSingleChild(acctDir, targetSnapshotID)
	if err != nil {
		return nil, fmt.Errorf("非法的目标快照路径: %w", err)
	}
	if _, statErr := os.Lstat(finalDir); statErr == nil {
		return nil, fmt.Errorf("目标快照目录已存在，拒绝覆盖: %s", targetSnapshotID)
	}

	stageDir, err := os.MkdirTemp(acctDir, ".webdav-stage-*")
	if err != nil {
		return nil, fmt.Errorf("创建快照暂存目录失败: %w", err)
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	cleanStage := filepath.Clean(stageDir)
	normalizedHashes := make(map[string]string, len(manifest.FileHashes))
	var totalFiles int
	var totalBytes int64

	relPaths := make([]string, 0, len(manifest.FileHashes))
	for rel := range manifest.FileHashes {
		relPaths = append(relPaths, rel)
	}
	sort.Strings(relPaths)

	for _, rel := range relPaths {
		cleanRel := path.Clean(rel)
		if isUnsafeRelPath(cleanRel) {
			return nil, fmt.Errorf("非法文件路径: %q", rel)
		}
		zf := byName["files/"+cleanRel]
		if zf == nil {
			zf = byName[cleanRel]
		}
		if zf == nil {
			return nil, fmt.Errorf("ZIP 中缺少文件 %s", cleanRel)
		}

		dstPath := filepath.Join(cleanStage, filepath.FromSlash(cleanRel))
		relCheck, relErr := filepath.Rel(cleanStage, dstPath)
		if relErr != nil || strings.HasPrefix(relCheck, "..") || filepath.IsAbs(relCheck) {
			return nil, fmt.Errorf("路径逃逸暂存目录: %s", cleanRel)
		}

		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return nil, err
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		outFile, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return nil, err
		}
		written, copyErr := io.Copy(outFile, io.LimitReader(rc, maxSnapshotUncompressedBytes))
		closeErr := outFile.Close()
		_ = rc.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if closeErr != nil {
			return nil, closeErr
		}

		normalizedHashes[cleanRel] = strings.ToLower(strings.TrimSpace(manifest.FileHashes[rel]))
		totalFiles++
		totalBytes += written
	}

	if err := os.Rename(stageDir, finalDir); err != nil {
		return nil, fmt.Errorf("原子落盘快照目录失败: %w", err)
	}
	cleanupStage = false

	note := manifest.Note
	if strings.TrimSpace(noteOverride) != "" {
		note = noteOverride
	}
	createdAt := strings.TrimSpace(manifest.CreatedAt)
	if createdAt == "" {
		createdAt = time.Now().Format(time.RFC3339)
	}

	newInfo := backup.SnapshotInfo{
		ID:                    targetSnapshotID,
		AccountID:             accountID,
		CreatedAt:             createdAt,
		Note:                  note,
		Pinned:                false,
		TotalFiles:            totalFiles,
		TotalBytes:            totalBytes,
		FileHashes:            normalizedHashes,
		LaunchOptions:         steam.SanitizeLaunchOptions(manifest.LaunchOptions),
		LaunchOptionsCaptured: manifest.LaunchOptionsCaptured,
	}

	if err := appendLocalSnapshotManifest(backupPath, accountID, newInfo); err != nil {
		_ = os.RemoveAll(finalDir)
		return nil, err
	}
	return &newInfo, nil
}

func appendLocalSnapshotManifest(backupPath, accountID string, info backup.SnapshotInfo) error {
	manifestPath := filepath.Join(filepath.Clean(backupPath), "snapshots", accountID, "snapshot_manifest.json")
	var m backup.SnapshotManifest
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			legacyPath := filepath.Join(filepath.Clean(backupPath), "snapshots", accountID, "manifest.json")
			if legacyData, lerr := os.ReadFile(legacyPath); lerr == nil {
				_ = json.Unmarshal(legacyData, &m)
			}
			m.AccountID = accountID
		} else {
			return fmt.Errorf("读取本地快照清单失败: %w", err)
		}
	} else {
		if err := json.Unmarshal(data, &m); err != nil {
			return fmt.Errorf("解析本地快照清单失败: %w", err)
		}
	}
	if m.AccountID == "" {
		m.AccountID = accountID
	}
	for _, existing := range m.Snapshots {
		if existing.ID == info.ID {
			return fmt.Errorf("本地清单已存在快照 ID %s，拒绝覆盖", info.ID)
		}
	}
	m.Snapshots = append([]backup.SnapshotInfo{info}, m.Snapshots...)
	sort.Slice(m.Snapshots, func(i, j int) bool {
		return m.Snapshots[i].CreatedAt > m.Snapshots[j].CreatedAt
	})

	encoded, err := json.MarshalIndent(&m, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化本地快照清单失败: %w", err)
	}
	if _, err := atomicfile.Write(manifestPath, encoded, atomicfile.Options{Mode: 0o644}); err != nil {
		return fmt.Errorf("写入本地快照清单失败: %w", err)
	}
	return nil
}

func allocateLocalConflictID(backupPath, accountID, baseSnapshotID string, now time.Time) string {
	ts := now.Format("20060102_150405")
	acctDir := filepath.Join(filepath.Clean(backupPath), "snapshots", accountID)
	cand := fmt.Sprintf("%s_remote_%s", baseSnapshotID, ts)
	for i := 2; ; i++ {
		if _, err := os.Lstat(filepath.Join(acctDir, cand)); os.IsNotExist(err) {
			return cand
		}
		cand = fmt.Sprintf("%s_remote_%s_%d", baseSnapshotID, ts, i)
	}
}

func allocateRemoteConflictID(existing map[snapshotKey]RemoteSnapshotEntry, accountID, baseSnapshotID string, now time.Time) string {
	ts := now.Format("20060102_150405")
	cand := fmt.Sprintf("%s_conflict_%s", baseSnapshotID, ts)
	for i := 2; ; i++ {
		if _, exists := existing[snapshotKey{accountID: accountID, snapshotID: cand}]; !exists {
			return cand
		}
		cand = fmt.Sprintf("%s_conflict_%s_%d", baseSnapshotID, ts, i)
	}
}

func hasLocalDigestForAccount(locals []localSnapshotRecord, accountID, manifestSHA string) bool {
	want := strings.ToLower(strings.TrimSpace(manifestSHA))
	for _, rec := range locals {
		if rec.info.AccountID == accountID && strings.ToLower(rec.manifestSHA256) == want {
			return true
		}
	}
	return false
}

func hasRemoteDigestForAccount(remotes []RemoteSnapshotEntry, accountID, manifestSHA string) bool {
	want := strings.ToLower(strings.TrimSpace(manifestSHA))
	for _, r := range remotes {
		if r.AccountID == accountID && strings.ToLower(strings.TrimSpace(r.ManifestSHA256)) == want {
			return true
		}
	}
	return false
}

// PreviewSync computes a dry-run sync plan comparing local snapshots against remote index.json.
func PreviewSync(ctx context.Context, client *Client, opts SyncOptions) (*SyncPreview, error) {
	if client == nil {
		return nil, errors.New("webdav client is nil")
	}
	locals, err := scanLocalSnapshots(opts.BackupPath, opts.ConfigDir)
	if err != nil {
		return nil, err
	}
	remoteIdx, err := loadRemoteIndex(ctx, client)
	if err != nil {
		return nil, err
	}

	localMap := make(map[snapshotKey]localSnapshotRecord, len(locals))
	for _, rec := range locals {
		localMap[snapshotKey{accountID: rec.info.AccountID, snapshotID: rec.info.ID}] = rec
	}

	remoteMap := make(map[snapshotKey]RemoteSnapshotEntry, len(remoteIdx.Snapshots))
	for _, r := range remoteIdx.Snapshots {
		if !isSafeSingleSegment(r.AccountID) || !isSafeSingleSegment(r.SnapshotID) {
			continue
		}
		remoteMap[snapshotKey{accountID: r.AccountID, snapshotID: r.SnapshotID}] = r
	}

	preview := &SyncPreview{
		LocalTotal:  len(locals),
		RemoteTotal: len(remoteMap),
		ToUpload:    make([]SyncItem, 0),
		ToDownload:  make([]SyncItem, 0),
		Conflicts:   make([]SyncConflict, 0),
		CheckedAt:   nowFunc(opts).Format(time.RFC3339),
	}

	conflictKeys := make(map[snapshotKey]bool)

	for _, rec := range locals {
		key := snapshotKey{accountID: rec.info.AccountID, snapshotID: rec.info.ID}
		rem, exists := remoteMap[key]
		if !exists {
			// Skip conflict-preserved local remote copies whose exact digest already exists on remote.
			if strings.Contains(rec.info.ID, "_remote_") && hasRemoteDigestForAccount(remoteIdx.Snapshots, rec.info.AccountID, rec.manifestSHA256) {
				preview.SkippedCount++
				continue
			}
			preview.ToUpload = append(preview.ToUpload, SyncItem{
				AccountID:      rec.info.AccountID,
				SnapshotID:     rec.info.ID,
				CreatedAt:      rec.info.CreatedAt,
				Note:           rec.info.Note,
				ManifestSHA256: rec.manifestSHA256,
				TotalFiles:     rec.totalFiles,
				RemoteFile:     fmt.Sprintf("%s/%s/%s.zip", RemoteSnapshotsDir, rec.info.AccountID, rec.info.ID),
			})
			continue
		}

		if strings.EqualFold(strings.TrimSpace(rem.ManifestSHA256), rec.manifestSHA256) {
			preview.SkippedCount++
			continue
		}

		// If both sides already preserve each other's divergent content as conflict copies,
		// treat the pair as already reconciled rather than reporting infinite conflicts.
		if hasRemoteDigestForAccount(remoteIdx.Snapshots, rec.info.AccountID, rec.manifestSHA256) &&
			hasLocalDigestForAccount(locals, rec.info.AccountID, rem.ManifestSHA256) {
			conflictKeys[key] = true
			preview.SkippedCount++
			continue
		}

		conflictKeys[key] = true
		preview.Conflicts = append(preview.Conflicts, SyncConflict{
			AccountID:            rec.info.AccountID,
			SnapshotID:           rec.info.ID,
			LocalCreatedAt:       rec.info.CreatedAt,
			RemoteCreatedAt:      rem.CreatedAt,
			LocalManifestSHA256:  rec.manifestSHA256,
			RemoteManifestSHA256: strings.ToLower(strings.TrimSpace(rem.ManifestSHA256)),
			Action:               "conflict_detected",
			RemoteFile:           rem.RemoteFile,
			Reason:               "同 ID 快照内容不一致，同步时将保留双方版本并分别另存冲突副本",
		})
	}

	for _, rem := range remoteIdx.Snapshots {
		if !isSafeSingleSegment(rem.AccountID) || !isSafeSingleSegment(rem.SnapshotID) {
			continue
		}
		key := snapshotKey{accountID: rem.AccountID, snapshotID: rem.SnapshotID}
		if conflictKeys[key] {
			continue
		}
		if _, exists := localMap[key]; exists {
			continue
		}
		// Skip remote conflict copies whose exact content already exists locally under the same account.
		if strings.Contains(rem.SnapshotID, "_conflict_") && hasLocalDigestForAccount(locals, rem.AccountID, rem.ManifestSHA256) {
			preview.SkippedCount++
			continue
		}
		preview.ToDownload = append(preview.ToDownload, SyncItem{
			AccountID:      rem.AccountID,
			SnapshotID:     rem.SnapshotID,
			CreatedAt:      rem.CreatedAt,
			Note:           rem.Note,
			ManifestSHA256: strings.ToLower(strings.TrimSpace(rem.ManifestSHA256)),
			ZipSize:        rem.ZipSize,
			RemoteFile:     rem.RemoteFile,
			DeviceName:     rem.DeviceName,
		})
	}

	return preview, nil
}

// Sync executes an incremental WebDAV sync in the requested direction ("push", "pull", or "both").
// It preserves conflicting versions on both sides and NEVER overwrites live Steam userdata.
func Sync(ctx context.Context, client *Client, direction string, opts SyncOptions) (*SyncResult, error) {
	if client == nil {
		return nil, errors.New("webdav client is nil")
	}
	dir := strings.ToLower(strings.TrimSpace(direction))
	switch dir {
	case "push", "pull", "both":
	default:
		return nil, fmt.Errorf("无效的同步方向 %q（仅支持 push、pull 或 both）", direction)
	}

	started := nowFunc(opts)
	res := &SyncResult{
		Direction:  dir,
		StartedAt:  started.Format(time.RFC3339),
		Uploaded:   make([]SyncItem, 0),
		Downloaded: make([]SyncItem, 0),
		Conflicts:  make([]SyncConflict, 0),
	}

	locals, err := scanLocalSnapshots(opts.BackupPath, opts.ConfigDir)
	if err != nil {
		return nil, err
	}
	remoteIdx, err := loadRemoteIndex(ctx, client)
	if err != nil {
		return nil, err
	}

	localMap := make(map[snapshotKey]localSnapshotRecord, len(locals))
	for _, rec := range locals {
		localMap[snapshotKey{accountID: rec.info.AccountID, snapshotID: rec.info.ID}] = rec
	}
	remoteMap := make(map[snapshotKey]RemoteSnapshotEntry, len(remoteIdx.Snapshots))
	for _, r := range remoteIdx.Snapshots {
		if !isSafeSingleSegment(r.AccountID) || !isSafeSingleSegment(r.SnapshotID) {
			continue
		}
		remoteMap[snapshotKey{accountID: r.AccountID, snapshotID: r.SnapshotID}] = r
	}

	deviceName := resolveDeviceName(opts)

	// Phase 1: Pull (for "pull" or "both") — verified incremental download with conflict preservation.
	if dir == "pull" || dir == "both" {
		for _, rem := range remoteIdx.Snapshots {
			if !isSafeSingleSegment(rem.AccountID) || !isSafeSingleSegment(rem.SnapshotID) {
				return nil, fmt.Errorf("远程索引包含非法账号或快照 ID: %s/%s", rem.AccountID, rem.SnapshotID)
			}
			remoteFile, pathErr := normalizeRemoteFilePath(rem.RemoteFile)
			if pathErr != nil {
				return nil, fmt.Errorf("远程索引包含非法文件路径 (%s/%s): %w", rem.AccountID, rem.SnapshotID, pathErr)
			}

			key := snapshotKey{accountID: rem.AccountID, snapshotID: rem.SnapshotID}
			localRec, existsLocally := localMap[key]

			if existsLocally && strings.EqualFold(strings.TrimSpace(rem.ManifestSHA256), localRec.manifestSHA256) {
				res.SkippedCount++
				continue
			}

			// Avoid creating duplicate conflict copies if this exact remote content was already preserved locally.
			if existsLocally && hasLocalDigestForAccount(locals, rem.AccountID, rem.ManifestSHA256) {
				res.SkippedCount++
				continue
			}
			if !existsLocally && strings.Contains(rem.SnapshotID, "_conflict_") && hasLocalDigestForAccount(locals, rem.AccountID, rem.ManifestSHA256) {
				res.SkippedCount++
				continue
			}

			// Download to an isolated temp file OUTSIDE backupPath/snapshots so invalid archives
			// never create target directories on disk.
			tmpFile, err := os.CreateTemp("", "cs2backup-webdav-pull-*.zip")
			if err != nil {
				return nil, fmt.Errorf("创建临时下载文件失败: %w", err)
			}
			tmpPath := tmpFile.Name()
			_ = tmpFile.Close()

			actualZipSHA, zipBytes, dlErr := client.GetToFile(ctx, remoteFile, tmpPath, maxSnapshotZipBytes)
			if dlErr != nil {
				_ = os.Remove(tmpPath)
				return nil, fmt.Errorf("下载远程快照 %s/%s 失败: %w", rem.AccountID, rem.SnapshotID, dlErr)
			}

			manifest, _, valErr := validateSnapshotZip(tmpPath, rem, actualZipSHA)
			if valErr != nil {
				_ = os.Remove(tmpPath)
				return nil, fmt.Errorf("校验远程快照 %s/%s 失败: %w", rem.AccountID, rem.SnapshotID, valErr)
			}

			// Determine destination snapshot ID; NEVER overwrite an existing local snapshot!
			targetID := rem.SnapshotID
			noteOverride := manifest.Note
			isConflict := false
			existingDir := filepath.Join(filepath.Clean(opts.BackupPath), "snapshots", rem.AccountID, targetID)
			if existsLocally {
				isConflict = true
			} else if _, statErr := os.Lstat(existingDir); statErr == nil {
				isConflict = true
			}

			if isConflict {
				targetID = allocateLocalConflictID(opts.BackupPath, rem.AccountID, rem.SnapshotID, nowFunc(opts))
				if strings.TrimSpace(noteOverride) != "" {
					noteOverride = "[云端冲突保留] " + noteOverride
				} else {
					noteOverride = "[云端冲突保留] 来自 WebDAV"
				}
			}

			imported, extErr := extractValidatedSnapshotZip(tmpPath, opts.BackupPath, rem.AccountID, targetID, manifest, noteOverride)
			_ = os.Remove(tmpPath)
			if extErr != nil {
				return nil, fmt.Errorf("落盘远程快照 %s/%s 失败: %w", rem.AccountID, rem.SnapshotID, extErr)
			}

			res.DownloadedBytes += zipBytes
			res.Downloaded = append(res.Downloaded, SyncItem{
				AccountID:      imported.AccountID,
				SnapshotID:     imported.ID,
				CreatedAt:      imported.CreatedAt,
				Note:           imported.Note,
				ManifestSHA256: strings.ToLower(strings.TrimSpace(rem.ManifestSHA256)),
				ZipSize:        zipBytes,
				TotalFiles:     imported.TotalFiles,
				RemoteFile:     remoteFile,
				DeviceName:     rem.DeviceName,
			})

			if isConflict {
				conflict := SyncConflict{
					AccountID:            rem.AccountID,
					SnapshotID:           rem.SnapshotID,
					RemoteCreatedAt:      rem.CreatedAt,
					RemoteManifestSHA256: strings.ToLower(strings.TrimSpace(rem.ManifestSHA256)),
					Action:               "preserved_local_saved_remote_copy",
					PreservedID:          imported.ID,
					RemoteFile:           remoteFile,
					Reason:               "本地已存在同 ID 快照，已保留本地原版本并将云端快照另存为冲突副本",
				}
				if existsLocally {
					conflict.LocalCreatedAt = localRec.info.CreatedAt
					conflict.LocalManifestSHA256 = localRec.manifestSHA256
				}
				res.Conflicts = append(res.Conflicts, conflict)
			}
		}
	}

	// Phase 2: Push (for "push" or "both") — incremental upload with conflict preservation.
	if dir == "push" || dir == "both" {
		indexDirty := false

		for _, rec := range locals {
			key := snapshotKey{accountID: rec.info.AccountID, snapshotID: rec.info.ID}
			rem, existsOnRemote := remoteMap[key]

			if existsOnRemote && strings.EqualFold(strings.TrimSpace(rem.ManifestSHA256), rec.manifestSHA256) {
				// Avoid double-counting skips in "both" mode (pull already counted exact match).
				if dir == "push" {
					res.SkippedCount++
				}
				continue
			}

			// Skip local conflict-preserved remote copies whose exact content already exists on remote.
			if !existsOnRemote && strings.Contains(rec.info.ID, "_remote_") && hasRemoteDigestForAccount(remoteIdx.Snapshots, rec.info.AccountID, rec.manifestSHA256) {
				if dir == "push" {
					res.SkippedCount++
				}
				continue
			}

			// If remote already has a conflict-preserved copy of this exact local digest, skip duplicate re-upload.
			if existsOnRemote && hasRemoteDigestForAccount(remoteIdx.Snapshots, rec.info.AccountID, rec.manifestSHA256) {
				if dir == "push" {
					res.SkippedCount++
				}
				continue
			}

			uploadSnapshotID := rec.info.ID
			remoteFile := fmt.Sprintf("%s/%s/%s.zip", RemoteSnapshotsDir, rec.info.AccountID, rec.info.ID)
			isConflict := existsOnRemote

			// Defensive check: even if index.json didn't list it, verify remote file isn't already present on server.
			if !isConflict {
				existsFile, _, headErr := client.Head(ctx, remoteFile)
				if headErr == nil && existsFile {
					isConflict = true
				}
			}

			if isConflict {
				uploadSnapshotID = allocateRemoteConflictID(remoteMap, rec.info.AccountID, rec.info.ID, nowFunc(opts))
				remoteFile = fmt.Sprintf("%s/%s/%s.zip", RemoteSnapshotsDir, rec.info.AccountID, uploadSnapshotID)
			}

			zipBytes, zipSHA, zipErr := buildSnapshotZip(rec, uploadSnapshotID)
			if zipErr != nil {
				if indexDirty {
					_ = saveRemoteIndex(ctx, client, remoteIdx, nowFunc(opts))
				}
				return nil, fmt.Errorf("打包本地快照 %s/%s 失败: %w", rec.info.AccountID, rec.info.ID, zipErr)
			}

			if err := client.Put(ctx, remoteFile, zipBytes, "application/zip"); err != nil {
				if indexDirty {
					_ = saveRemoteIndex(ctx, client, remoteIdx, nowFunc(opts))
				}
				return nil, fmt.Errorf("上传快照 %s/%s 失败: %w", rec.info.AccountID, uploadSnapshotID, err)
			}

			entryNow := nowFunc(opts).Format(time.RFC3339)
			newEntry := RemoteSnapshotEntry{
				AccountID:      rec.info.AccountID,
				SnapshotID:     uploadSnapshotID,
				CreatedAt:      rec.info.CreatedAt,
				UpdatedAt:      entryNow,
				ManifestSHA256: rec.manifestSHA256,
				ZipSHA256:      zipSHA,
				ZipSize:        int64(len(zipBytes)),
				Note:           rec.info.Note,
				DeviceName:     deviceName,
				RemoteFile:     remoteFile,
			}

			remoteIdx.Snapshots = append(remoteIdx.Snapshots, newEntry)
			remoteMap[snapshotKey{accountID: newEntry.AccountID, snapshotID: newEntry.SnapshotID}] = newEntry
			indexDirty = true

			res.UploadedBytes += int64(len(zipBytes))
			res.Uploaded = append(res.Uploaded, SyncItem{
				AccountID:      rec.info.AccountID,
				SnapshotID:     uploadSnapshotID,
				CreatedAt:      rec.info.CreatedAt,
				Note:           rec.info.Note,
				ManifestSHA256: rec.manifestSHA256,
				ZipSize:        int64(len(zipBytes)),
				TotalFiles:     rec.totalFiles,
				RemoteFile:     remoteFile,
				DeviceName:     deviceName,
			})

			if isConflict {
				conflict := SyncConflict{
					AccountID:           rec.info.AccountID,
					SnapshotID:          rec.info.ID,
					LocalCreatedAt:      rec.info.CreatedAt,
					LocalManifestSHA256: rec.manifestSHA256,
					Action:              "preserved_remote_uploaded_copy",
					PreservedID:         uploadSnapshotID,
					RemoteFile:          remoteFile,
					Reason:              "云端已存在同 ID 快照，已保留云端原版本并将本地快照另存为冲突副本上传",
				}
				if existsOnRemote {
					conflict.RemoteCreatedAt = rem.CreatedAt
					conflict.RemoteManifestSHA256 = strings.ToLower(strings.TrimSpace(rem.ManifestSHA256))
				}
				res.Conflicts = append(res.Conflicts, conflict)
			}
		}

		if indexDirty {
			if err := saveRemoteIndex(ctx, client, remoteIdx, nowFunc(opts)); err != nil {
				return nil, err
			}
		}
	}

	completed := nowFunc(opts)
	res.CompletedAt = completed.Format(time.RFC3339)
	res.Summary = fmt.Sprintf("上传 %d 个，下载 %d 个，跳过 %d 个，冲突保留 %d 个",
		len(res.Uploaded), len(res.Downloaded), res.SkippedCount, len(res.Conflicts))
	return res, nil
}
