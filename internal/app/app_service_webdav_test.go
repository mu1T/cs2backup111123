package app

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"cs2backup/internal/testutil"
	"cs2backup/internal/webdav"
)

type appTestSecretProtector struct{}

func (appTestSecretProtector) Protect(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	return webdav.DPAPIPrefix + base64.StdEncoding.EncodeToString([]byte("APP_ENC:"+plain)), nil
}

func (appTestSecretProtector) Unprotect(cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	if !strings.HasPrefix(cipher, webdav.DPAPIPrefix) {
		return "", errors.New("missing dpapi prefix")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(cipher, webdav.DPAPIPrefix))
	if err != nil {
		return "", err
	}
	s := string(raw)
	if !strings.HasPrefix(s, "APP_ENC:") {
		return "", errors.New("invalid test cipher")
	}
	return strings.TrimPrefix(s, "APP_ENC:"), nil
}

type appMockWebDAV struct {
	mu       sync.RWMutex
	username string
	password string
	dirs     map[string]bool
	files    map[string][]byte
}

func newAppMockWebDAV(username, password string) *appMockWebDAV {
	return &appMockWebDAV{
		username: username,
		password: password,
		dirs:     map[string]bool{"/": true, "/dav": true},
		files:    make(map[string][]byte),
	}
}

func (m *appMockWebDAV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u, p, ok := r.BasicAuth()
	if !ok || u != m.username || p != m.password {
		w.Header().Set("WWW-Authenticate", `Basic realm="Test"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	reqPath := path.Clean("/" + r.URL.Path)

	switch r.Method {
	case "PROPFIND":
		m.mu.RLock()
		isDir := m.dirs[reqPath]
		_, isFile := m.files[reqPath]
		m.mu.RUnlock()
		if !isDir && !isFile {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, fmt.Sprintf(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`, reqPath))
	case "MKCOL":
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.dirs[reqPath] {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if !m.dirs[path.Dir(reqPath)] {
			http.Error(w, "Conflict", http.StatusConflict)
			return
		}
		m.dirs[reqPath] = true
		w.WriteHeader(http.StatusCreated)
	case http.MethodHead:
		m.mu.RLock()
		data, exists := m.files[reqPath]
		m.mu.RUnlock()
		if !exists {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
		w.WriteHeader(http.StatusOK)
	case http.MethodGet:
		m.mu.RLock()
		data, exists := m.files[reqPath]
		m.mu.RUnlock()
		if !exists {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	case http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		defer m.mu.Unlock()
		if !m.dirs[path.Dir(reqPath)] {
			http.Error(w, "Conflict", http.StatusConflict)
			return
		}
		copied := make([]byte, len(body))
		copy(copied, body)
		m.files[reqPath] = copied
		w.WriteHeader(http.StatusCreated)
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func setupAppServiceWithSnapshot(t *testing.T, rootDir, accountID, keyContent string) (*AppService, string) {
	t.Helper()
	steamDir := filepath.Join(rootDir, "Steam")
	backupDir := filepath.Join(rootDir, "Backups")
	cfgDir := filepath.Join(rootDir, "appconfig")
	user730 := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(user730, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(user730, "cs2_user_keys_0_slot0.vcfg")
	if err := os.WriteFile(keyFile, []byte(keyContent), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewAppServiceWithConfigDir(cfgDir)
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath: %v", err)
	}
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}
	return svc, keyFile
}

func TestAppServiceWebDAVConfigTestAndSync(t *testing.T) {
	restoreProtector := webdav.SetSecretProtectorForTesting(appTestSecretProtector{})
	defer restoreProtector()

	mock := newAppMockWebDAV("nutstore_user", "nutstore_app_secret")
	tlsSrv := httptest.NewTLSServer(mock)
	defer tlsSrv.Close()

	tmp := testutil.TempDir(t)
	svcA, _ := setupAppServiceWithSnapshot(t, filepath.Join(tmp, "pcA"), "123456", "PC_A_BINDINGS_V1")
	restoreHTTP_A := svcA.SetWebDAVHTTPClientForTesting(tlsSrv.Client())
	defer restoreHTTP_A()

	// Create a local snapshot on PC-A.
	snapA, err := svcA.CreateSnapshot("123456", "pc-a initial")
	if err != nil {
		t.Fatalf("CreateSnapshot PC-A failed: %v", err)
	}

	// 1) TestWebDAVConnection works with UNSAVED form inputs!
	testRes, err := svcA.TestWebDAVConnection(webdav.SaveConfigRequest{
		EndpointURL: tlsSrv.URL + "/dav",
		RemotePath:  "/cs2backup",
		Username:    "nutstore_user",
		Password:    "nutstore_app_secret",
	})
	if err != nil || !testRes.Success || testRes.RemotePathExists {
		t.Fatalf("unsaved TestWebDAVConnection failed: res=%+v err=%v", testRes, err)
	}

	// 2) SaveWebDAVConfig with enabled=false -> SyncWebDAV must refuse.
	viewDisabled, err := svcA.SaveWebDAVConfig(webdav.SaveConfigRequest{
		Enabled:     false,
		EndpointURL: tlsSrv.URL + "/dav",
		RemotePath:  "/cs2backup",
		Username:    "nutstore_user",
		Password:    "nutstore_app_secret",
	})
	if err != nil || !viewDisabled.HasPassword || viewDisabled.Enabled {
		t.Fatalf("SaveWebDAVConfig disabled unexpected: view=%+v err=%v", viewDisabled, err)
	}
	if _, err := svcA.SyncWebDAV("push"); err == nil {
		t.Fatalf("expected SyncWebDAV to reject when enabled=false")
	}

	// 3) TestWebDAVConnection with BLANK password falls back to saved DPAPI password!
	testSavedRes, err := svcA.TestWebDAVConnection(webdav.SaveConfigRequest{
		EndpointURL: tlsSrv.URL + "/dav",
		RemotePath:  "/cs2backup",
		Username:    "nutstore_user",
		Password:    "",
	})
	if err != nil || !testSavedRes.Success {
		t.Fatalf("TestWebDAVConnection with saved password failed: res=%+v err=%v", testSavedRes, err)
	}

	// Enable WebDAV without re-typing password -> preserves encrypted password.
	viewEnabled, err := svcA.SaveWebDAVConfig(webdav.SaveConfigRequest{
		Enabled:     true,
		EndpointURL: tlsSrv.URL + "/dav",
		RemotePath:  "/cs2backup",
		Username:    "nutstore_user",
	})
	if err != nil || !viewEnabled.Enabled || !viewEnabled.HasPassword {
		t.Fatalf("SaveWebDAVConfig enable failed: view=%+v err=%v", viewEnabled, err)
	}

	// 4) PreviewWebDAVSync & SyncWebDAV("push") on PC-A.
	var emittedA []string
	svcA.SetEventEmitter(func(ctx context.Context, name string, data ...interface{}) {
		emittedA = append(emittedA, name)
	})

	prevA, err := svcA.PreviewWebDAVSync()
	if err != nil || len(prevA.ToUpload) != 1 || len(prevA.ToDownload) != 0 {
		t.Fatalf("PreviewWebDAVSync PC-A unexpected: prev=%+v err=%v", prevA, err)
	}

	pushRes, err := svcA.SyncWebDAV("push")
	if err != nil || len(pushRes.Uploaded) != 1 || pushRes.Uploaded[0].SnapshotID != snapA.ID {
		t.Fatalf("SyncWebDAV push failed: res=%+v err=%v", pushRes, err)
	}
	for _, ev := range emittedA {
		if ev == "backup:updated" {
			t.Fatalf("push-only sync should not emit backup:updated")
		}
	}

	// Verify last_sync_at & last_sync_summary persisted in GetWebDAVConfig.
	cfgAfterPush, err := svcA.GetWebDAVConfig()
	if err != nil || cfgAfterPush.LastSyncAt == "" || cfgAfterPush.LastSyncSummary == "" {
		t.Fatalf("expected last_sync_at & last_sync_summary persisted, got %+v err=%v", cfgAfterPush, err)
	}

	// 5) PC-B pulls via SyncWebDAV("pull"): emits backup:updated, imports snapshot, NEVER touches live Steam userdata!
	svcB, liveKeyFileB := setupAppServiceWithSnapshot(t, filepath.Join(tmp, "pcB"), "123456", "PC_B_LIVE_UNTOUCHED")
	restoreHTTP_B := svcB.SetWebDAVHTTPClientForTesting(tlsSrv.Client())
	defer restoreHTTP_B()

	var emittedB []string
	svcB.SetEventEmitter(func(ctx context.Context, name string, data ...interface{}) {
		emittedB = append(emittedB, name)
	})

	if _, err := svcB.SaveWebDAVConfig(webdav.SaveConfigRequest{
		Enabled:     true,
		EndpointURL: tlsSrv.URL + "/dav",
		RemotePath:  "/cs2backup",
		Username:    "nutstore_user",
		Password:    "nutstore_app_secret",
	}); err != nil {
		t.Fatalf("SaveWebDAVConfig PC-B failed: %v", err)
	}

	pullRes, err := svcB.SyncWebDAV("pull")
	if err != nil || len(pullRes.Downloaded) != 1 || pullRes.Downloaded[0].SnapshotID != snapA.ID {
		t.Fatalf("SyncWebDAV pull PC-B failed: res=%+v err=%v", pullRes, err)
	}

	sawBackupUpdated := false
	for _, ev := range emittedB {
		if ev == "backup:updated" {
			sawBackupUpdated = true
			break
		}
	}
	if !sawBackupUpdated {
		t.Fatalf("expected backup:updated event after pull imported snapshots, got %v", emittedB)
	}

	// Pulled snapshot must be visible in GetSnapshots("123456"), GetBackedUpAccounts(), and pass integrity check.
	snapsB, err := svcB.GetSnapshots("123456")
	if err != nil || len(snapsB) != 1 || snapsB[0].ID != snapA.ID {
		t.Fatalf("expected pulled snapshot in PC-B GetSnapshots, got %+v err=%v", snapsB, err)
	}
	backedUpB, err := svcB.GetBackedUpAccounts()
	if err != nil {
		t.Fatalf("GetBackedUpAccounts PC-B failed: %v", err)
	}
	foundPulledAccount := false
	for _, acc := range backedUpB {
		if acc == "123456" {
			foundPulledAccount = true
			break
		}
	}
	if !foundPulledAccount {
		t.Fatalf("expected WebDAV-pulled-only account 123456 in PC-B GetBackedUpAccounts, got %v", backedUpB)
	}
	report, err := svcB.VerifySnapshotIntegrity("123456", snapA.ID)
	if err != nil || !report.Healthy {
		t.Fatalf("expected pulled snapshot healthy, got %+v err=%v", report, err)
	}

	// Live Steam userdata on PC-B must NOT be overwritten.
	liveBytes, err := os.ReadFile(liveKeyFileB)
	if err != nil || string(liveBytes) != "PC_B_LIVE_UNTOUCHED" {
		t.Fatalf("CRITICAL: SyncWebDAV pull modified live Steam userdata: %q err=%v", string(liveBytes), err)
	}
}
