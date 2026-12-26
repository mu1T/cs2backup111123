package lan

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cs2backup/internal/testutil"
)

func TestResolveBroadcastTarget_DirectedSubnetBroadcast(t *testing.T) {
	mockIfaces := func() ([]net.Addr, error) {
		return []net.Addr{
			&net.IPNet{IP: net.ParseIP("192.168.10.42"), Mask: net.CIDRMask(24, 32)},
			&net.IPNet{IP: net.ParseIP("10.8.0.5"), Mask: net.CIDRMask(16, 32)},
		}, nil
	}

	if got := ResolveBroadcastTarget("", mockIfaces); got != "255.255.255.255" {
		t.Fatalf("empty bindAddr -> %q, want 255.255.255.255", got)
	}
	if got := ResolveBroadcastTarget("192.168.10.42", mockIfaces); got != "192.168.10.255" {
		t.Fatalf("192.168.10.42/24 -> %q, want 192.168.10.255", got)
	}
	if got := ResolveBroadcastTarget("10.8.0.5", mockIfaces); got != "10.8.255.255" {
		t.Fatalf("10.8.0.5/16 -> %q, want 10.8.255.255", got)
	}
}

func TestServer_HandleBackups_LocalContainsCfgAndEmptyArray(t *testing.T) {
	srv := NewServer()

	// 1. Empty server must return JSON {"backups":[]} instead of {"backups":null}
	reqEmpty := httptest.NewRequest(http.MethodGet, "/api/lan/backups", nil)
	recEmpty := httptest.NewRecorder()
	srv.handleBackups(recEmpty, reqEmpty)
	if body := strings.TrimSpace(recEmpty.Body.String()); body != `{"backups":[]}` {
		t.Fatalf("empty /api/lan/backups = %q, want {\"backups\":[]}", body)
	}

	// 2. Local backup with only 730/local/cfg/ must NOT report contains_cfg=true
	root := testutil.TempDir(t)
	localDir := filepath.Join(root, "userdata_backup", "12345")
	cfgFile := filepath.Join(localDir, "730", "local", "cfg", "cs2_video.txt")
	if err := os.MkdirAll(filepath.Dir(cfgFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgFile, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv.AddLocalBackup("12345", "Player12345", localDir)

	req := httptest.NewRequest(http.MethodGet, "/api/lan/backups", nil)
	rec := httptest.NewRecorder()
	srv.handleBackups(rec, req)

	var payload struct {
		Backups []SharedBackupItem `json:"backups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal backups failed: %v", err)
	}
	if len(payload.Backups) != 1 {
		t.Fatalf("expected 1 item, got %d", len(payload.Backups))
	}
	if payload.Backups[0].ContainsCfg {
		t.Fatalf("local backup with only 730/local/cfg should have ContainsCfg=false, got true")
	}
}

func TestServer_LocalBackupDownload_StableLastModifiedAndLengthForResume(t *testing.T) {
	root := testutil.TempDir(t)
	localDir := filepath.Join(root, "userdata_backup", "54321")
	cfgFile := filepath.Join(localDir, "730", "local", "cfg", "cs2_video.txt")
	if err := os.MkdirAll(filepath.Dir(cfgFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgFile, bytes.Repeat([]byte("A"), 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	fixedTime := time.Date(2026, 6, 15, 10, 30, 0, 0, time.UTC)
	if err := os.Chtimes(cfgFile, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}

	srv := NewServer()
	srv.AddLocalBackup("54321", "ResumeUser", localDir)
	id := makeItemID("local_54321")

	// Request 1
	r1 := httptest.NewRequest(http.MethodGet, "/api/lan/download/"+id, nil)
	w1 := httptest.NewRecorder()
	srv.handleDownload(w1, r1)
	if w1.Code != http.StatusOK {
		t.Fatalf("download 1 status = %d, want 200", w1.Code)
	}
	lm1 := w1.Header().Get("Last-Modified")
	fullBody := w1.Body.Bytes()

	// Wait >1s so time.Now() advances across HTTP-date second boundary
	time.Sleep(1100 * time.Millisecond)

	// Request 2 with Range header (simulating resume)
	r2 := httptest.NewRequest(http.MethodGet, "/api/lan/download/"+id, nil)
	r2.Header.Set("Range", "bytes=64-")
	w2 := httptest.NewRecorder()
	srv.handleDownload(w2, r2)
	if w2.Code != http.StatusPartialContent {
		t.Fatalf("download 2 status = %d, want 206", w2.Code)
	}
	lm2 := w2.Header().Get("Last-Modified")
	if lm1 == "" || lm1 != lm2 {
		t.Fatalf("Last-Modified drifted across requests: %q vs %q (breaks resume)", lm1, lm2)
	}
	if !bytes.Equal(fullBody[64:], w2.Body.Bytes()) {
		t.Fatalf("resumed byte slice mismatch: got %d bytes, want %d bytes", w2.Body.Len(), len(fullBody)-64)
	}
}

func TestStreamLANPackage_RejectsEmptySelection(t *testing.T) {
	var buf bytes.Buffer
	_, err := StreamLANPackage(&buf, PackageOptions{
		AccountID:       "12345",
		Name:            "EmptyPkg",
		IncludeUserdata: false,
		IncludeCfg:      false,
	})
	if err == nil {
		t.Fatalf("expected StreamLANPackage to reject package with neither userdata nor cfg selected")
	}
}

func TestGenerateRestoreBat_RegistrySpacesReadOnlyAndCS2Check(t *testing.T) {
	bat := GenerateRestoreBat(true, true, "12345")

	checks := []struct {
		desc   string
		substr string
	}{
		{"Steam registry lookup", `HKCU\Software\Valve\Steam`},
		{"tab/space-safe libraryfolders.vdf parsing", "tokens=1,* delims=\t "},
		{"double-backslash VDF path unescape", `!LIB_PATH:\\=\!`},
		{"xcopy /r overwrite read-only", `/r`},
		{"cs2.exe running check", `cs2.exe`},
	}
	lowerBat := strings.ToLower(bat)
	for _, c := range checks {
		if !strings.Contains(lowerBat, strings.ToLower(c.substr)) {
			t.Errorf("restore.bat missing %s (expected substring %q)", c.desc, c.substr)
		}
	}
}
