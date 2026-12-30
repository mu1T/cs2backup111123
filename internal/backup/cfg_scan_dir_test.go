package backup

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"cs2backup/internal/testutil"
)

func createDirSymlinkOrJunction(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return
	}
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/C", "mklink", "/J", link, target).CombinedOutput(); err == nil {
			return
		} else {
			t.Skipf("neither symlink nor junction available: %v (%s)", err, string(out))
		}
	}
	t.Skip("os.Symlink unavailable on this environment")
}

func TestListGameCFGFilesWithTempDir(t *testing.T) {
	root := testutil.TempDir(t)
	cfgDir := filepath.Join(root, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{
		"autoexec.cfg", "surf.cfg",
		"pwa.cfg", "pwa_userconfig76561198083722517.cfg",
		"f5eautoexec.cfg",
		"gamemode_competitive.cfg", "boot.vcfg",
		"readme.md", // 非 cfg 扩展名，应被忽略
	} {
		if err := os.WriteFile(filepath.Join(cfgDir, n), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(cfgDir, "devonly"), 0755); err != nil {
		t.Fatal(err)
	}

	svc := &Service{}
	svc.SetSteamPath(root)

	files, err := svc.ListGameCFGFiles()
	if err != nil {
		t.Fatalf("ListGameCFGFiles: %v", err)
	}
	if len(files) != 7 {
		t.Fatalf("expected 7 files (excluding empty dir and .md), got %d", len(files))
	}
	if files[0].Source != CFGSourcePlayer || files[0].Name != "autoexec.cfg" {
		t.Errorf("first file should be player/autoexec.cfg, got %s/%s", files[0].Source, files[0].Name)
	}
	last := files[len(files)-1]
	if last.Source != CFGSourceValve {
		t.Errorf("last file should be valve, got %s", last.Source)
	}
}

func TestListGameCFGFiles_RecursiveDepthHiddenAndClassification(t *testing.T) {
	root := testutil.TempDir(t)
	cfgDir := filepath.Join(root, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")

	writeFile := func(rel string) {
		t.Helper()
		full := filepath.Join(cfgDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("echo "+rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Included: depths 0..3 with allowed extensions (.cfg, .vcfg, .txt)
	writeFile("autoexec.cfg")                        // depth 0 -> player
	writeFile("mycfg/nades.cfg")                     // depth 1 -> player
	writeFile("mycfg/pwa_userconfig123.cfg")         // depth 1 -> pwa
	writeFile("a/b/smoke.vcfg")                      // depth 2 -> player
	writeFile("a/b/f5eautoexec.cfg")                 // depth 2 -> fivee
	writeFile("a/b/c/deep.txt")                      // depth 3 -> player
	writeFile("a/b/c/gamemode_competitive.cfg")      // depth 3 -> valve

	// Excluded: depth 4, disallowed extension, hidden dot-directories at root and nested levels
	writeFile("a/b/c/d/too_deep.cfg")
	writeFile("mycfg/readme.md")
	writeFile(".git/config.cfg")
	writeFile(".hidden/sub/secret.cfg")
	writeFile("mycfg/.cache/ignored.cfg")

	svc := &Service{}
	svc.SetSteamPath(root)

	files, err := svc.ListGameCFGFiles()
	if err != nil {
		t.Fatalf("ListGameCFGFiles: %v", err)
	}

	wantSources := map[string]string{
		"autoexec.cfg":                   CFGSourcePlayer,
		"mycfg/nades.cfg":                CFGSourcePlayer,
		"a/b/smoke.vcfg":                 CFGSourcePlayer,
		"a/b/c/deep.txt":                 CFGSourcePlayer,
		"mycfg/pwa_userconfig123.cfg":    CFGSourcePWA,
		"a/b/f5eautoexec.cfg":            CFGSource5E,
		"a/b/c/gamemode_competitive.cfg": CFGSourceValve,
	}

	if len(files) != len(wantSources) {
		var names []string
		for _, f := range files {
			names = append(names, f.Name+"("+f.Source+")")
		}
		t.Fatalf("got %d files %v, want %d", len(files), names, len(wantSources))
	}

	for _, f := range files {
		wantSrc, ok := wantSources[f.Name]
		if !ok {
			t.Errorf("unexpected file returned: %q (source=%q)", f.Name, f.Source)
			continue
		}
		if f.Source != wantSrc {
			t.Errorf("file %q source = %q, want %q", f.Name, f.Source, wantSrc)
		}
	}

	// Verify deterministic ordering: player before pwa before fivee before valve
	wantOrder := []string{
		"a/b/c/deep.txt",
		"a/b/smoke.vcfg",
		"autoexec.cfg",
		"mycfg/nades.cfg",
		"mycfg/pwa_userconfig123.cfg",
		"a/b/f5eautoexec.cfg",
		"a/b/c/gamemode_competitive.cfg",
	}
	for i, wantName := range wantOrder {
		if files[i].Name != wantName {
			t.Errorf("files[%d].Name = %q, want %q", i, files[i].Name, wantName)
		}
	}
}

func TestListGameCFGFiles_SkipsSymlinksAndJunctions(t *testing.T) {
	root := testutil.TempDir(t)
	cfgDir := filepath.Join(root, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	if err := os.MkdirAll(filepath.Join(cfgDir, "mycfg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "mycfg", "nades.cfg"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Outside directory & file that should never be discovered via symlinks or junctions
	outsideDir := filepath.Join(testutil.TempDir(t), "outside_cfg")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "escaped.cfg")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Directory symlink/junction at depth 1 and nested depth 2
	createDirSymlinkOrJunction(t, outsideDir, filepath.Join(cfgDir, "linked_dir"))
	createDirSymlinkOrJunction(t, outsideDir, filepath.Join(cfgDir, "mycfg", "nested_link"))

	// File symlink (best-effort; may require dev mode/admin on Windows)
	_ = os.Symlink(outsideFile, filepath.Join(cfgDir, "linked_file.cfg"))

	svc := &Service{}
	svc.SetSteamPath(root)

	files, err := svc.ListGameCFGFiles()
	if err != nil {
		t.Fatalf("ListGameCFGFiles: %v", err)
	}

	if len(files) != 2 {
		var names []string
		for _, f := range files {
			names = append(names, f.Name)
		}
		t.Fatalf("expected only 2 real files (skipping symlinks/junctions), got %d: %v", len(files), names)
	}
	if files[0].Name != "autoexec.cfg" || files[1].Name != "mycfg/nades.cfg" {
		t.Errorf("unexpected files: %+v", files)
	}
}
