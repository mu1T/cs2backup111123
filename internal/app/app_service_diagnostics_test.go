package app

import (
	"archive/zip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestRedactSensitiveText(t *testing.T) {
	raw := `{"path":"C:\\Users\\Alice","dir":"C:\\Users\\Alice\\Desktop\\backup","msg":"已开启局域网 PIN 码保护: 654321 账号 76561198376490947 AutoLoginUser: secret_acct 正在切换 Steam 登录账号至 [secret_acct] Bearer secretToken12345"}`
	got := RedactSensitiveText(raw)
	for _, leak := range []string{"Alice", "76561198376490947", "654321", "secretToken12345", "secret_acct"} {
		if strings.Contains(got, leak) {
			t.Errorf("sensitive token %q leaked: %q", leak, got)
		}
	}
	// Redacted JSON must remain valid JSON (trailing quote after username must not be eaten)
	var parsed map[string]string
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("redaction corrupted JSON: %v\nredacted=%s", err, got)
	}
}

func TestAppServiceExportDiagnosticBundle(t *testing.T) {
	tmp := testutil.TempDir(t)
	steamDir := filepath.Join(tmp, "Steam")
	cfgDir := filepath.Join(tmp, "CS2", "game", "csgo", "cfg")
	backupDir := filepath.Join(tmp, "Backups")
	if err := os.MkdirAll(filepath.Join(steamDir, "userdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		t.Fatal(err)
	}

	svc := NewAppServiceWithConfigDir(filepath.Join(tmp, "appconfig"))
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath: %v", err)
	}
	if err := svc.SetCS2Path(cfgDir); err != nil {
		t.Fatalf("SetCS2Path: %v", err)
	}
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}

	svc.LogInfo(`测试路径 C:\Users\BobPlayer\Steam 已开启局域网 PIN 码保护: 889900 正在切换 Steam 登录账号至 [bob_login] 76561198000012345`)

	outZip := filepath.Join(tmp, "diag.zip")
	svc.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		return outZip, nil
	})

	saved, err := svc.ExportDiagnosticBundle()
	if err != nil {
		t.Fatalf("ExportDiagnosticBundle failed: %v", err)
	}
	if saved != outZip {
		t.Fatalf("expected %q, got %q", outZip, saved)
	}

	zr, err := zip.OpenReader(saved)
	if err != nil {
		t.Fatalf("open diagnostic zip: %v", err)
	}
	defer zr.Close()

	seen := make(map[string]string)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		seen[f.Name] = string(b)
	}

	for _, required := range []string{"summary.json", "settings_sanitized.json", "game_cfg_inventory.json", "logs/memory_logs.json", "logs/app.log"} {
		if _, ok := seen[required]; !ok {
			t.Errorf("missing expected file %q in diagnostic bundle", required)
		}
	}

	// Verify all JSON files remain parseable after redaction and contain zero leaked secrets
	for _, jf := range []string{"summary.json", "settings_sanitized.json", "game_cfg_inventory.json", "logs/memory_logs.json"} {
		var tmpObj interface{}
		if err := json.Unmarshal([]byte(seen[jf]), &tmpObj); err != nil {
			t.Errorf("diagnostic JSON %s invalid after redaction: %v", jf, err)
		}
	}
	for name, content := range seen {
		for _, secret := range []string{"BobPlayer", "76561198000012345", "889900", "bob_login"} {
			if strings.Contains(content, secret) {
				t.Errorf("sensitive data %q leaked in %s: %s", secret, name, content)
			}
		}
	}
}

func TestAppServiceCheckForUpdatesAndOpenReleasePage(t *testing.T) {
	tmp := testutil.TempDir(t)
	svc := NewAppServiceWithConfigDir(filepath.Join(tmp, "appconfig"))
	svc.info.Version = "2.3.0"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"tag_name": "v2.4.0",
			"name":     "v2.4.0",
			"html_url": "https://github.com/mu1T/cs2backup111123/releases/tag/v2.4.0",
			"body":     "更新说明",
		})
	}))
	defer srv.Close()

	svc.SetUpdateCheckConfigForTesting(srv.Client(), srv.URL)
	res, err := svc.CheckForUpdates()
	if err != nil {
		t.Fatalf("CheckForUpdates failed: %v", err)
	}
	if !res.HasUpdate || res.LatestVersion != "v2.4.0" {
		t.Fatalf("unexpected update result: %+v", res)
	}

	var opened string
	svc.SetURLOpener(func(u string) error {
		opened = u
		return nil
	})
	if err := svc.OpenReleasePage(res.ReleaseURL); err != nil {
		t.Fatalf("OpenReleasePage failed: %v", err)
	}
	if opened != res.ReleaseURL {
		t.Fatalf("expected opened=%q, got %q", res.ReleaseURL, opened)
	}

	if err := svc.OpenReleasePage("https://evil.example.com/payload.exe"); err == nil {
		t.Fatalf("expected error for untrusted release URL")
	}

	if _, err := os.Stat(filepath.Join(tmp, "appconfig", "logs", "app.log")); err != nil {
		t.Fatalf("expected rotating log file on disk: %v", err)
	}
}
