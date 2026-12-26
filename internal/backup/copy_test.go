package backup

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestCopyFile(t *testing.T) {
	tempDir := testutil.TempDir(t)

	// 1. Small file (< 64KB)
	smallData := []byte("hello world CS2 backup test")
	srcSmall := filepath.Join(tempDir, "small.txt")
	dstSmall := filepath.Join(tempDir, "dst_small.txt")
	if err := os.WriteFile(srcSmall, smallData, 0644); err != nil {
		t.Fatal(err)
	}

	if err := CopyFile(srcSmall, dstSmall); err != nil {
		t.Fatalf("CopyFile small failed: %v", err)
	}
	readSmall, err := os.ReadFile(dstSmall)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(smallData, readSmall) {
		t.Errorf("content mismatch in small file copy")
	}

	// 2. Large file (> 128KB) to exercise sync.Pool buffer looping
	largeData := make([]byte, 200*1024) // 200KB
	_, _ = rand.Read(largeData)

	srcLarge := filepath.Join(tempDir, "sub", "large.bin")
	dstLarge := filepath.Join(tempDir, "target_sub", "large.bin")
	if err := os.MkdirAll(filepath.Dir(srcLarge), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcLarge, largeData, 0644); err != nil {
		t.Fatal(err)
	}

	if err := CopyFile(srcLarge, dstLarge); err != nil {
		t.Fatalf("CopyFile large failed: %v", err)
	}
	readLarge, err := os.ReadFile(dstLarge)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(largeData, readLarge) {
		t.Errorf("content mismatch in large file copy")
	}
}

func TestCopyDir(t *testing.T) {
	tempDir := testutil.TempDir(t)

	srcDir := filepath.Join(tempDir, "src_tree")
	dstDir := filepath.Join(tempDir, "dst_tree")

	// Create nested directory structure
	_ = os.MkdirAll(filepath.Join(srcDir, "local", "cfg"), 0755)
	_ = os.WriteFile(filepath.Join(srcDir, "local", "cfg", "cs2_video.txt"), []byte("video settings"), 0644)
	_ = os.WriteFile(filepath.Join(srcDir, "local", "cfg", "cs2_user_keys.vcfg"), []byte("key binds"), 0644)
	_ = os.WriteFile(filepath.Join(srcDir, "root.txt"), []byte("root file"), 0644)

	if err := CopyDir(srcDir, dstDir); err != nil {
		t.Fatalf("CopyDir failed: %v", err)
	}

	// Verify all files exist in dst
	for _, rel := range []string{
		filepath.Join("local", "cfg", "cs2_video.txt"),
		filepath.Join("local", "cfg", "cs2_user_keys.vcfg"),
		"root.txt",
	} {
		dstFile := filepath.Join(dstDir, rel)
		if _, err := os.Stat(dstFile); err != nil {
			t.Errorf("expected copied file to exist: %s (%v)", dstFile, err)
		}
	}
}

func TestCopyFile_OverwritesReadOnlyDestinationAndWritesWritableCopy(t *testing.T) {
	tempDir := testutil.TempDir(t)

	src := filepath.Join(tempDir, "cs2_video_src.txt")
	dst := filepath.Join(tempDir, "cs2_video_dst.txt")
	freshDst := filepath.Join(tempDir, "backup_copy.txt")

	if err := os.WriteFile(src, []byte("new-video-config"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o444); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(src, 0o644) }()

	if err := os.WriteFile(dst, []byte("old-locked-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dst, 0o444); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dst, 0o644) }()

	// Overwriting an existing read-only destination must succeed.
	if err := CopyFile(src, dst); err != nil {
		t.Fatalf("CopyFile onto read-only dst failed: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new-video-config" {
		t.Fatalf("dst content = %q, want %q", string(got), "new-video-config")
	}

	// Copying a read-only source to a fresh backup path must not propagate read-only mode.
	if err := CopyFile(src, freshDst); err != nil {
		t.Fatalf("CopyFile from read-only src failed: %v", err)
	}
	fi, err := os.Stat(freshDst)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o200 == 0 {
		t.Fatalf("expected backup copy %s to be writable, got mode %v", freshDst, fi.Mode())
	}
}
