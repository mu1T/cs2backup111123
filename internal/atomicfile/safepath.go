package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrSymlinkRejected is returned by LstatNoSymlink when the target path is a
// symbolic link or NTFS reparse point.
var ErrSymlinkRejected = errors.New("symlink target rejected")

// ResolveSingleChild verifies that target resolves to an immediate, single-segment
// child directly inside baseDir (no NUL bytes, no "..", no nested subdirectories).
// target may be either a bare single-segment name or an absolute/relative path
// pointing directly to a child of baseDir.
func ResolveSingleChild(baseDir, target string) (absTarget string, relName string, err error) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return "", "", fmt.Errorf("invalid target path")
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve base dir: %w", err)
	}

	candidate := trimmed
	if !filepath.IsAbs(trimmed) && !strings.ContainsAny(trimmed, `/\`) {
		candidate = filepath.Join(absBase, trimmed)
	}

	absTarget, err = filepath.Abs(candidate)
	if err != nil {
		return "", "", fmt.Errorf("resolve target path: %w", err)
	}

	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil ||
		rel == "" ||
		rel == "." ||
		rel == ".." ||
		strings.HasPrefix(rel, "..") ||
		filepath.Base(rel) != rel ||
		strings.ContainsAny(rel, `/\`) {
		return "", "", fmt.Errorf("target escapes base dir: %s", target)
	}

	return absTarget, rel, nil
}

// LstatNoSymlink inspects path without following symbolic links and rejects
// symlinks / junctions with ErrSymlinkRejected.
func LstatNoSymlink(path string) (os.FileInfo, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: %s", ErrSymlinkRejected, path)
	}
	return fi, nil
}

// ClearReadOnlyTree best-effort clears the read-only attribute on regular files
// and directories under root while skipping any symlink entries.
func ClearReadOnlyTree(root string) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		_ = SetReadOnly(p, false)
		return nil
	})
}
