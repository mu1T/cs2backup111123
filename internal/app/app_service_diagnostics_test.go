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

	"cs2backup/internal/logger"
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

// TestDiagnosticRedactionContract verifies that every real LAN PIN, Steam switch,
// AutoLoginUser, loginusers.vdf, user-path, Steam64, and token log format is completely
// scrubbed across both structured JSON and rotating plain-text logs while keeping all
// exported JSON files strictly valid.
func TestDiagnosticRedactionContract(t *testing.T) {
	tmp := testutil.TempDir(t)
	svc := NewAppServiceWithConfigDir(filepath.Join(tmp, "appconfig"))

	svc.LogSuccess("局域网共享服务已启动: http://192.168.1.5:18080 (PIN: 112233, 保护: true)")
	svc.LogSuccess("已开启局域网 PIN 码保护: 223344")
	svc.LogSuccess("已重新生成局域网访问 PIN 码: 334455")
	svc.LogInfo("正在切换 Steam 登录账号至 [alice_secret]并启动 CS2（国服）...")
	svc.LogError("切换 Steam 账号失败 [bob_secret]: access denied at C:\\Users\\DeltaUser\\Steam")
	svc.LogSuccessDetail("steam", "charlie_secret",
		"成功切换 Steam 账号至 [charlie_secret]，Steam 客户端正在启动",
		[]logger.LogChange{
			{
				Kind:     "kv",
				Action:   "set",
				Key:      `HKCU\Software\Valve\Steam\AutoLoginUser`,
				OldValue: "old_secret_acct",
				NewValue: "charlie_secret",
			},
			{
				Kind:     "kv",
				Action:   "replace",
				Key:      "loginusers.vdf[charlie_secret].MostRecent",
				OldValue: "0",
				NewValue: "1",
			},
		},
	)
	svc.LogInfo("debug /home/foxtrot_user 76561198376490947 Bearer superSecretJwt999 token=querySecretToken888")

	outZip := filepath.Join(tmp, "diag_contract.zip")
	svc.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		return outZip, nil
	})
	saved, err := svc.ExportDiagnosticBundle()
	if err != nil {
		t.Fatalf("ExportDiagnosticBundle: %v", err)
	}

	zr, err := zip.OpenReader(saved)
	if err != nil {
		t.Fatalf("open diagnostic zip: %v", err)
	}
	defer zr.Close()

	secrets := []string{
		"112233", "223344", "334455",
		"alice_secret", "bob_secret", "charlie_secret", "old_secret_acct",
		"DeltaUser", "foxtrot_user",
		"76561198376490947",
		"superSecretJwt999", "querySecretToken888",
	}

	jsonCount := 0
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		content := string(raw)

		if strings.HasSuffix(f.Name, ".json") {
			jsonCount++
			if !json.Valid(raw) {
				t.Errorf("exported %s is invalid JSON after redaction:\n%s", f.Name, content)
			}
		}
		for _, secret := range secrets {
			if strings.Contains(content, secret) {
				t.Errorf("secret %q leaked in %s:\n%s", secret, f.Name, content)
			}
		}
	}
	if jsonCount < 4 {
		t.Fatalf("expected at least 4 JSON files validated in diagnostic bundle, got %d", jsonCount)
	}
}
