package atomicfile

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestReadOnly_RoundTrip(t *testing.T) {
	dir := testutil.TempDir(t)
	path := filepath.Join(dir, "cs2_video.txt")
	if err := os.WriteFile(path, []byte("initial"), 0o644); err != nil {
		t.Fatal(err)
	}

	ro, err := IsReadOnly(path)
	if err != nil {
		t.Fatalf("IsReadOnly initial failed: %v", err)
	}
	if ro {
		t.Fatalf("expected newly created file to be writable")
	}

	if err := SetReadOnly(path, true); err != nil {
		t.Fatalf("SetReadOnly(true) failed: %v", err)
	}
	ro, err = IsReadOnly(path)
	if err != nil {
		t.Fatalf("IsReadOnly after lock failed: %v", err)
	}
	if !ro {
		t.Fatalf("expected file to be read-only after SetReadOnly(true)")
	}

	if err := SetReadOnly(path, false); err != nil {
		t.Fatalf("SetReadOnly(false) failed: %v", err)
	}
	ro, err = IsReadOnly(path)
	if err != nil {
		t.Fatalf("IsReadOnly after unlock failed: %v", err)
	}
	if ro {
		t.Fatalf("expected file to be writable after SetReadOnly(false)")
	}
}

func TestReadOnly_MissingFileReturnsError(t *testing.T) {
	missing := filepath.Join(testutil.TempDir(t), "does_not_exist.cfg")
	if _, err := IsReadOnly(missing); err == nil {
		t.Fatal("expected IsReadOnly to error on missing file")
	}
	if err := SetReadOnly(missing, true); err == nil {
		t.Fatal("expected SetReadOnly to error on missing file")
	}
}
