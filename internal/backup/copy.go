package backup

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"cs2backup/internal/atomicfile"
)

const copyBufferSize = 64 * 1024 // 64KB per ADR 0002

var copyBufPool = sync.Pool{
	New: func() interface{} {
		buf := make([]byte, copyBufferSize)
		return &buf
	},
}

// CopyFile streams data from src to dst using a pooled 64KB buffer.
func CopyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open source file %s: %w", src, err)
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat source file %s: %w", src, err)
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return fmt.Errorf("failed to create destination dir for %s: %w", dst, err)
	}

	// Clear read-only attribute on an existing destination file (e.g. locked cs2_video.txt on Windows)
	// before opening for write, otherwise OpenFile fails with "Access is denied".
	if dstInfo, statErr := os.Stat(dst); statErr == nil && !dstInfo.IsDir() {
		if dstInfo.Mode().Perm()&0o200 == 0 {
			if chmodErr := os.Chmod(dst, dstInfo.Mode().Perm()|0o200); chmodErr != nil {
				return fmt.Errorf("failed to clear read-only attribute on %s: %w", dst, chmodErr)
			}
		}
	}

	// Ensure destination copies are always writable (at least 0644) so read-only source bits
	// are not propagated into backup snapshots or mirrors.
	dstPerm := srcInfo.Mode().Perm() | 0o644
	dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, dstPerm)
	if err != nil {
		return fmt.Errorf("failed to create destination file %s: %w", dst, err)
	}
	defer dstFile.Close()

	bufPtr := copyBufPool.Get().(*[]byte)
	defer copyBufPool.Put(bufPtr)

	if _, err := io.CopyBuffer(dstFile, srcFile, *bufPtr); err != nil {
		return fmt.Errorf("failed to copy buffer from %s to %s: %w", src, dst, err)
	}

	return dstFile.Sync()
}

// CopyDir recursively copies the directory tree from src to dst using pooled streaming buffers.
func CopyDir(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("source directory %s stat error: %w", src, err)
	}
	if !srcInfo.IsDir() {
		return fmt.Errorf("source %s is not a directory", src)
	}

	if err := os.MkdirAll(dst, 0755); err != nil {
		return fmt.Errorf("failed to create destination root dir %s: %w", dst, err)
	}

	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if relPath == "." {
			return nil
		}

		targetPath := filepath.Join(dst, relPath)

		if d.IsDir() {
			return os.MkdirAll(targetPath, 0755)
		}

		return CopyFile(path, targetPath)
	})
}

// isSteamCloudMetaFile reports whether a filename or relative path is a Steam Cloud
// tracking artifact (remotecache.vdf or *_lastclouded) that must never be deleted or mutated.
func isSteamCloudMetaFile(name string) bool {
	normalized := strings.ReplaceAll(name, "\\", "/")
	base := strings.ToLower(path.Base(normalized))
	return base == "remotecache.vdf" || strings.HasSuffix(base, "_lastclouded")
}

// clearUserdataDirPreservingCloud removes every file and subdirectory under dst
// (userdata/<AccountID>/730) EXCEPT remotecache.vdf and *_lastclouded files (at any depth),
// clearing read-only attributes on entries slated for removal so locked cs2_video.txt never fails cleanup.
func clearUserdataDirPreservingCloud(dst string) error {
	_, err := clearDirPreservingCloud(dst, true)
	return err
}

func clearDirPreservingCloud(dir string, isRoot bool) (bool, error) {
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
			if err := os.Remove(entryPath); err != nil {
				return preserved, err
			}
			continue
		}

		if entry.IsDir() {
			childPreserved, err := clearDirPreservingCloud(entryPath, false)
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

		atomicfile.ClearReadOnlyTree(entryPath)
		if err := os.Remove(entryPath); err != nil {
			return preserved, err
		}
	}

	if !isRoot && !preserved {
		atomicfile.ClearReadOnlyTree(dir)
	}
	return preserved, nil
}

// CopyDirExcludingCloud recursively copies src to dst while skipping symlinks and
// Steam Cloud metadata files (remotecache.vdf and *_lastclouded) so live cloud state is never overwritten.
func CopyDirExcludingCloud(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("source directory %s stat error: %w", src, err)
	}
	if !srcInfo.IsDir() {
		return fmt.Errorf("source %s is not a directory", src)
	}

	if err := os.MkdirAll(dst, 0755); err != nil {
		return fmt.Errorf("failed to create destination root dir %s: %w", dst, err)
	}

	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 || d.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if relPath == "." || isSteamCloudMetaFile(relPath) {
			return nil
		}

		targetPath := filepath.Join(dst, relPath)
		return CopyFile(p, targetPath)
	})
}
