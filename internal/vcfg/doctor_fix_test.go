package vcfg

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestFixDoubleExtensionCFG(t *testing.T) {
	cfgDir := filepath.Join(testutil.TempDir(t), "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(cfgDir, "autoexec.cfg.txt")
	body := []byte("sensitivity 1.25\n")
	if err := os.WriteFile(src, body, 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := FixDoubleExtensionCFG(cfgDir, []string{"autoexec.cfg.txt"})
	if err != nil {
		t.Fatalf("FixDoubleExtensionCFG: %v", err)
	}
	if len(rep.FixedItems) != 1 || len(rep.BackupPaths) != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("expected source .cfg.txt to be removed")
	}
	got, err := os.ReadFile(filepath.Join(cfgDir, "autoexec.cfg"))
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("target autoexec.cfg mismatch: err=%v got=%q", err, string(got))
	}
	if _, err := os.Stat(rep.BackupPaths[0]); err != nil {
		t.Fatalf("expected backup file to exist: %v", err)
	}
}

func TestFixDoubleExtensionCFG_RefusesOverwrite(t *testing.T) {
	cfgDir := filepath.Join(testutil.TempDir(t), "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte("old"), 0o644)
	_ = os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg.txt"), []byte("new"), 0o644)

	if _, err := FixDoubleExtensionCFG(cfgDir, []string{"autoexec.cfg.txt"}); err == nil {
		t.Fatalf("expected error when target autoexec.cfg already exists")
	}
	got, _ := os.ReadFile(filepath.Join(cfgDir, "autoexec.cfg"))
	if string(got) != "old" {
		t.Fatalf("existing autoexec.cfg must not be clobbered")
	}
}

func TestFixStripUTF8BOM(t *testing.T) {
	cfgDir := filepath.Join(testutil.TempDir(t), "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(cfgDir, "autoexec.cfg")
	withBOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte("fps_max 0\r\n")...)
	if err := os.WriteFile(target, withBOM, 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := FixStripUTF8BOM(cfgDir, []string{"autoexec.cfg"})
	if err != nil {
		t.Fatalf("FixStripUTF8BOM: %v", err)
	}
	if len(rep.FixedItems) != 1 || len(rep.BackupPaths) != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	got, _ := os.ReadFile(target)
	if HasUTF8BOM(got) || string(got) != "fps_max 0\r\n" {
		t.Fatalf("expected BOM stripped and CRLF preserved, got %q", string(got))
	}
}

func TestEnsureAutoexecInLaunchOptions(t *testing.T) {
	updated, changed := EnsureAutoexecInLaunchOptions("-freq 240 -perfectworld")
	if !changed || updated != "-freq 240 -perfectworld +exec autoexec.cfg" {
		t.Fatalf("got (%q, %v)", updated, changed)
	}
	same, changed2 := EnsureAutoexecInLaunchOptions("-freq 240 +exec autoexec")
	if changed2 || same != "-freq 240 +exec autoexec" {
		t.Fatalf("expected no change when +exec autoexec already present, got (%q, %v)", same, changed2)
	}
}

func TestStripDeprecatedLaunchFlags(t *testing.T) {
	in := `-novid -tickrate 128 -freq 240 -threads 8 -high +exec autoexec.cfg -perfectworld`
	out, removed := StripDeprecatedLaunchFlags(in)
	if out != "-freq 240 +exec autoexec.cfg -perfectworld" {
		t.Fatalf("unexpected stripped output: %q", out)
	}
	joined := strings.Join(removed, ",")
	for _, want := range []string{"-novid", "-tickrate 128", "-threads 8", "-high"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in removed list %v", want, removed)
		}
	}
}
