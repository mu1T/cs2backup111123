package atomicfile

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"cs2backup/internal/testutil"
)

func TestResolveSingleChild(t *testing.T) {
	base := testutil.TempDir(t)

	// Bare single-segment name
	absTarget, rel, err := ResolveSingleChild(base, "remote_20261227_010000")
	if err != nil {
		t.Fatalf("expected valid bare child, got %v", err)
	}
	if rel != "remote_20261227_010000" || absTarget != filepath.Join(base, "remote_20261227_010000") {
		t.Fatalf("unexpected resolved result: abs=%q rel=%q", absTarget, rel)
	}

	// Full path directly inside base
	fullChild := filepath.Join(base, "pkg.zip")
	absTarget, rel, err = ResolveSingleChild(base, fullChild)
	if err != nil {
		t.Fatalf("expected valid full child path, got %v", err)
	}
	if rel != "pkg.zip" || absTarget != fullChild {
		t.Fatalf("unexpected resolved result: abs=%q rel=%q", absTarget, rel)
	}

	// Reject traversal, nested paths, empty, NUL, and base itself
	invalid := []string{
		"",
		"   ",
		".",
		"..",
		"../escape",
		"sub/child",
		`sub\child`,
		"bad\x00name",
		base,
		filepath.Join(base, "sub", "nested.zip"),
		filepath.Join(filepath.Dir(base), "outside.zip"),
	}
	for _, tc := range invalid {
		if _, _, err := ResolveSingleChild(base, tc); err == nil {
			t.Errorf("expected ResolveSingleChild(%q) to fail, but succeeded", tc)
		}
	}
}

func TestLstatNoSymlink_RejectsLinkAndAllowsRegular(t *testing.T) {
	root := testutil.TempDir(t)
	realDir := filepath.Join(root, "real")
	if err := os.MkdirAll(realDir, 0755); err != nil {
		t.Fatal(err)
	}

	fi, err := LstatNoSymlink(realDir)
	if err != nil || !fi.IsDir() {
		t.Fatalf("expected regular dir to pass, fi=%v err=%v", fi, err)
	}

	linkPath := filepath.Join(root, "link")
	if err := os.Symlink(realDir, linkPath); err != nil {
		if runtime.GOOS == "windows" {
			cmd := exec.Command("cmd", "/c", "mklink", "/J", linkPath, realDir)
			if out, jErr := cmd.CombinedOutput(); jErr != nil {
				t.Skipf("symlink/junction unavailable: %v (%s)", jErr, string(out))
			}
		} else {
			t.Skipf("symlink unavailable: %v", err)
		}
	}

	_, err = LstatNoSymlink(linkPath)
	if !errors.Is(err, ErrSymlinkRejected) {
		t.Fatalf("expected ErrSymlinkRejected for link, got %v", err)
	}
}
