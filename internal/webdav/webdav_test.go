package webdav

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"cs2backup/internal/backup"
	"cs2backup/internal/store"
	"cs2backup/internal/testutil"
)

// fakeSecretProtector provides a deterministic cross-platform protector for unit tests.
type fakeSecretProtector struct{}

func (fakeSecretProtector) Protect(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	return DPAPIPrefix + base64.StdEncoding.EncodeToString([]byte("FAKE_ENC:"+plain)), nil
}

func (fakeSecretProtector) Unprotect(cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	if !strings.HasPrefix(cipher, DPAPIPrefix) {
		return "", errors.New("missing dpapi prefix")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(cipher, DPAPIPrefix))
	if err != nil {
		return "", err
	}
	s := string(raw)
	if !strings.HasPrefix(s, "FAKE_ENC:") {
		return "", errors.New("corrupt fake cipher")
	}
	return strings.TrimPrefix(s, "FAKE_ENC:"), nil
}

// mockWebDAVServer implements an RFC 4918 in-memory WebDAV server (Nutstore/Nextcloud/Synology compatible).
type mockWebDAVServer struct {
	mu           sync.RWMutex
	basePrefix   string
	username     string
	password     string
	dirs         map[string]bool
	files        map[string][]byte
	putCount     int
	zipPutCount  int
	mkcolCount   int
	getCount     int
	propfindHits int
}

func newMockWebDAVServer(basePrefix, username, password string) *mockWebDAVServer {
	cleanBase := strings.TrimRight(path.Clean("/"+basePrefix), "/")
	if cleanBase == "/" {
		cleanBase = ""
	}
	dirs := map[string]bool{"/": true}
	if cleanBase != "" {
		cur := ""
		for _, seg := range strings.Split(strings.Trim(cleanBase, "/"), "/") {
			cur += "/" + seg
			dirs[cur] = true
		}
	}
	return &mockWebDAVServer{
		basePrefix: cleanBase,
		username:   username,
		password:   password,
		dirs:       dirs,
		files:      make(map[string][]byte),
	}
}

func (m *mockWebDAVServer) normPath(p string) string {
	cleaned := path.Clean("/" + p)
	return cleaned
}

func (m *mockWebDAVServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if m.username != "" || m.password != "" {
		u, p, ok := r.BasicAuth()
		if !ok || u != m.username || p != m.password {
			w.Header().Set("WWW-Authenticate", `Basic realm="MockWebDAV"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
	}

	reqPath := m.normPath(r.URL.Path)

	switch r.Method {
	case "PROPFIND":
		m.mu.Lock()
		m.propfindHits++
		isDir := m.dirs[reqPath]
		fileData, isFile := m.files[reqPath]
		depth := r.Header.Get("Depth")
		var responses []string
		if !isDir && !isFile {
			m.mu.Unlock()
			http.NotFound(w, r)
			return
		}
		if isDir {
			href := reqPath
			if !strings.HasSuffix(href, "/") {
				href += "/"
			}
			responses = append(responses, fmt.Sprintf(
				`<D:response><D:href>%s</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`,
				href,
			))
			if depth == "1" {
				for d := range m.dirs {
					if d != reqPath && path.Dir(d) == reqPath {
						responses = append(responses, fmt.Sprintf(
							`<D:response><D:href>%s/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`,
							d,
						))
					}
				}
				for f, data := range m.files {
					if path.Dir(f) == reqPath {
						responses = append(responses, fmt.Sprintf(
							`<D:response><D:href>%s</D:href><D:propstat><D:prop><D:resourcetype/><D:getcontentlength>%d</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`,
							f, len(data),
						))
					}
				}
			}
		} else {
			responses = append(responses, fmt.Sprintf(
				`<D:response><D:href>%s</D:href><D:propstat><D:prop><D:resourcetype/><D:getcontentlength>%d</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`,
				reqPath, len(fileData),
			))
		}
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`+strings.Join(responses, "")+`</D:multistatus>`)

	case "MKCOL":
		m.mu.Lock()
		defer m.mu.Unlock()
		m.mkcolCount++
		if m.dirs[reqPath] {
			w.WriteHeader(http.StatusMethodNotAllowed) // RFC 4918: already exists
			return
		}
		parent := path.Dir(reqPath)
		if !m.dirs[parent] {
			http.Error(w, "Conflict: missing parent", http.StatusConflict)
			return
		}
		m.dirs[reqPath] = true
		w.WriteHeader(http.StatusCreated)

	case http.MethodHead:
		m.mu.RLock()
		data, ok := m.files[reqPath]
		m.mu.RUnlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
		w.WriteHeader(http.StatusOK)

	case http.MethodGet:
		m.mu.Lock()
		m.getCount++
		data, ok := m.files[reqPath]
		m.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)

	case http.MethodPut:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		parent := path.Dir(reqPath)
		if !m.dirs[parent] {
			http.Error(w, "Conflict: missing parent dir "+parent, http.StatusConflict)
			return
		}
		_, existed := m.files[reqPath]
		copied := make([]byte, len(body))
		copy(copied, body)
		m.files[reqPath] = copied
		m.putCount++
		if strings.HasSuffix(reqPath, ".zip") {
			m.zipPutCount++
		}
		if existed {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusCreated)
		}

	case http.MethodDelete:
		m.mu.Lock()
		defer m.mu.Unlock()
		if _, ok := m.files[reqPath]; ok {
			delete(m.files, reqPath)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if m.dirs[reqPath] {
			delete(m.dirs, reqPath)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)

	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (m *mockWebDAVServer) setFile(fullPath string, data []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clean := m.normPath(fullPath)
	cur := ""
	for _, seg := range strings.Split(strings.Trim(path.Dir(clean), "/"), "/") {
		if seg == "" || seg == "." {
			continue
		}
		cur += "/" + seg
		m.dirs[cur] = true
	}
	copied := make([]byte, len(data))
	copy(copied, data)
	m.files[clean] = copied
}

func (m *mockWebDAVServer) getFile(fullPath string) ([]byte, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	data, ok := m.files[m.normPath(fullPath)]
	if !ok {
		return nil, false
	}
	copied := make([]byte, len(data))
	copy(copied, data)
	return copied, true
}

func (m *mockWebDAVServer) resetCounts() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.putCount = 0
	m.zipPutCount = 0
	m.mkcolCount = 0
	m.getCount = 0
}

// seedLocalSnapshot writes a valid local snapshot directory + updates snapshot_manifest.json.
func seedLocalSnapshot(t *testing.T, backupDir, accountID, snapshotID, createdAt, note string, files map[string]string) string {
	t.Helper()
	snapDir := filepath.Join(backupDir, "snapshots", accountID, snapshotID)
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		t.Fatal(err)
	}

	hashes := make(map[string]string, len(files))
	var totalBytes int64
	for rel, content := range files {
		dst := filepath.Join(snapDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(content))
		hashes[rel] = hex.EncodeToString(sum[:])
		totalBytes += int64(len(content))
	}

	manifestPath := filepath.Join(backupDir, "snapshots", accountID, "snapshot_manifest.json")
	var m backup.SnapshotManifest
	if raw, err := os.ReadFile(manifestPath); err == nil {
		_ = json.Unmarshal(raw, &m)
	}
	m.AccountID = accountID
	m.Snapshots = append(m.Snapshots, backup.SnapshotInfo{
		ID:         snapshotID,
		AccountID:  accountID,
		CreatedAt:  createdAt,
		Note:       note,
		TotalFiles: len(files),
		TotalBytes: totalBytes,
		FileHashes: hashes,
	})
	sort.Slice(m.Snapshots, func(i, j int) bool {
		return m.Snapshots[i].CreatedAt > m.Snapshots[j].CreatedAt
	})
	data, err := json.MarshalIndent(&m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return ComputeManifestSHA256(hashes, "", false)
}

// buildCustomZip creates an arbitrary ZIP in memory and returns its bytes and SHA-256 hex digest.
func buildCustomZip(t *testing.T, entries map[string][]byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(entries))
	for k := range entries {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(entries[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:])
}

func TestDPAPISecretProtectorRoundTrip(t *testing.T) {
	// 1. Test injected fake protector (cross-platform)
	restore := SetSecretProtectorForTesting(fakeSecretProtector{})
	enc, err := ProtectSecret("my-super-secret-密码!@#")
	if err != nil {
		restore()
		t.Fatalf("fake ProtectSecret failed: %v", err)
	}
	if !strings.HasPrefix(enc, DPAPIPrefix) {
		restore()
		t.Fatalf("expected %q prefix, got %q", DPAPIPrefix, enc)
	}
	if strings.Contains(enc, "my-super-secret") {
		restore()
		t.Fatalf("ciphertext leaked plaintext: %q", enc)
	}
	dec, err := UnprotectSecret(enc)
	if err != nil {
		restore()
		t.Fatalf("fake UnprotectSecret failed: %v", err)
	}
	if dec != "my-super-secret-密码!@#" {
		restore()
		t.Fatalf("expected round-trip plaintext, got %q", dec)
	}
	restore()

	// 2. On Windows, exercise real crypt32.dll CryptProtectData / CryptUnprotectData
	if runtime.GOOS == "windows" {
		plain := "NutstoreAppPass-2026-秘密🔑!"
		winEnc, err := ProtectSecret(plain)
		if err != nil {
			t.Fatalf("Windows DPAPI ProtectSecret failed: %v", err)
		}
		if !strings.HasPrefix(winEnc, DPAPIPrefix) {
			t.Fatalf("expected dpapi: prefix, got %q", winEnc)
		}
		if strings.Contains(winEnc, plain) {
			t.Fatalf("DPAPI ciphertext should never contain plaintext")
		}
		winDec, err := UnprotectSecret(winEnc)
		if err != nil {
			t.Fatalf("Windows DPAPI UnprotectSecret failed: %v", err)
		}
		if winDec != plain {
			t.Fatalf("DPAPI round-trip mismatch: got %q, want %q", winDec, plain)
		}

		// Invalid formats must fail closed.
		if _, err := UnprotectSecret("not-a-dpapi-prefix"); err == nil {
			t.Fatalf("expected error for missing dpapi: prefix")
		}
		if _, err := UnprotectSecret("dpapi:!!!invalid-base64!!!"); err == nil {
			t.Fatalf("expected error for invalid base64 payload")
		}
	}
}

func TestConfigPersistenceAndPasswordLifecycle(t *testing.T) {
	restore := SetSecretProtectorForTesting(fakeSecretProtector{})
	defer restore()

	tmp := testutil.TempDir(t)
	cs, err := store.NewConfigStore(tmp)
	if err != nil {
		t.Fatal(err)
	}

	// Reject http:// unless AllowInsecureHTTP is true.
	if _, err := SaveConfig(cs, SaveConfigRequest{
		Enabled:           true,
		EndpointURL:       "http://192.168.1.10:5005/dav",
		RemotePath:        "/cs2backup",
		Username:          "nas_user",
		Password:          "nas_pass_123",
		AllowInsecureHTTP: false,
	}); !errors.Is(err, ErrInsecureHTTPNotAllowed) {
		t.Fatalf("expected ErrInsecureHTTPNotAllowed, got %v", err)
	}

	// Reject embedded userinfo in EndpointURL.
	if _, err := SaveConfig(cs, SaveConfigRequest{
		Enabled:     true,
		EndpointURL: "https://user:pass@dav.jianguoyun.com/dav",
		RemotePath:  "/cs2backup",
	}); err == nil {
		t.Fatalf("expected error for URL containing embedded userinfo")
	}

	// Save valid HTTPS config with password.
	view, err := SaveConfig(cs, SaveConfigRequest{
		Enabled:     true,
		EndpointURL: "https://dav.jianguoyun.com/dav/",
		RemotePath:  "cs2/my-sync",
		Username:    "player@example.com",
		Password:    "AppSecret987654",
	})
	if err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	if !view.Enabled || !view.HasPassword || view.RemotePath != "/cs2/my-sync" {
		t.Fatalf("unexpected ConfigView: %+v", view)
	}

	// Verify ConfigView JSON never contains plaintext or dpapi ciphertext.
	viewJSON, _ := json.Marshal(view)
	for _, forbidden := range []string{"AppSecret987654", "dpapi:", "encrypted_password"} {
		if strings.Contains(string(viewJSON), forbidden) {
			t.Fatalf("ConfigView JSON leaked %q: %s", forbidden, string(viewJSON))
		}
	}

	// Verify raw config.json on disk never contains plaintext password.
	rawDisk, err := os.ReadFile(cs.ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawDisk), "AppSecret987654") {
		t.Fatalf("plaintext password persisted to config.json: %s", string(rawDisk))
	}
	if !strings.Contains(string(rawDisk), `"encrypted_password": "dpapi:`) {
		t.Fatalf("expected encrypted_password with dpapi: prefix in config.json: %s", string(rawDisk))
	}

	// Saving again with empty password & clear_password=false MUST preserve existing encrypted password.
	view2, err := SaveConfig(cs, SaveConfigRequest{
		Enabled:     true,
		EndpointURL: "https://dav.jianguoyun.com/dav",
		RemotePath:  "/cs2/my-sync",
		Username:    "player@example.com",
		Password:    "",
	})
	if err != nil {
		t.Fatalf("SaveConfig preserve password failed: %v", err)
	}
	if !view2.HasPassword {
		t.Fatalf("expected HasPassword=true when saving with blank password")
	}
	conn, err := ResolveSavedConnection(cs, true)
	if err != nil {
		t.Fatalf("ResolveSavedConnection failed: %v", err)
	}
	if conn.Password != "AppSecret987654" {
		t.Fatalf("expected preserved password, got %q", conn.Password)
	}

	// Saving with clear_password=true MUST erase encrypted password.
	view3, err := SaveConfig(cs, SaveConfigRequest{
		Enabled:       false,
		EndpointURL:   "https://dav.jianguoyun.com/dav",
		RemotePath:    "/cs2/my-sync",
		Username:      "player@example.com",
		ClearPassword: true,
	})
	if err != nil {
		t.Fatalf("SaveConfig clear password failed: %v", err)
	}
	if view3.HasPassword {
		t.Fatalf("expected HasPassword=false after ClearPassword=true")
	}
}

func TestClientHTTPSPolicyAndOperations(t *testing.T) {
	mock := newMockWebDAVServer("/dav", "davuser", "davpass")
	httpSrv := httptest.NewServer(mock)
	defer httpSrv.Close()
	tlsSrv := httptest.NewTLSServer(mock)
	defer tlsSrv.Close()

	// HTTP disallowed by default.
	if _, err := NewClient(ClientOptions{
		EndpointURL:       httpSrv.URL + "/dav",
		RemotePath:        "/cs2backup",
		Username:          "davuser",
		Password:          "davpass",
		AllowInsecureHTTP: false,
	}); !errors.Is(err, ErrInsecureHTTPNotAllowed) {
		t.Fatalf("expected ErrInsecureHTTPNotAllowed, got %v", err)
	}

	// HTTPS allowed by default (using test TLS client).
	tlsCli, err := NewClient(ClientOptions{
		EndpointURL: tlsSrv.URL + "/dav",
		RemotePath:  "/cs2backup",
		Username:    "davuser",
		Password:    "davpass",
		HTTPClient:  tlsSrv.Client(),
	})
	if err != nil {
		t.Fatalf("NewClient HTTPS failed: %v", err)
	}

	// RemotePath doesn't exist yet -> TestConnection probes root and reports RemotePathExists=false.
	res, err := tlsCli.TestConnection(context.Background())
	if err != nil || !res.Success || res.RemotePathExists {
		t.Fatalf("expected success with RemotePathExists=false, got res=%+v err=%v", res, err)
	}

	// EnsureDir recursively creates /dav/cs2backup/snapshots/123456.
	if err := tlsCli.EnsureDir(context.Background(), "snapshots/123456"); err != nil {
		t.Fatalf("EnsureDir failed: %v", err)
	}
	// Now TestConnection sees RemotePathExists=true.
	res2, err := tlsCli.TestConnection(context.Background())
	if err != nil || !res2.Success || !res2.RemotePathExists {
		t.Fatalf("expected success with RemotePathExists=true, got res=%+v err=%v", res2, err)
	}

	// PUT, HEAD, GET, PROPFIND Depth 1, DELETE.
	if err := tlsCli.Put(context.Background(), "snapshots/123456/test.txt", []byte("hello-webdav"), "text/plain"); err != nil {
		t.Fatalf("Put failed: %v", err)
	}
	exists, info, err := tlsCli.Head(context.Background(), "snapshots/123456/test.txt")
	if err != nil || !exists || info.Size != 12 {
		t.Fatalf("Head unexpected: exists=%v info=%+v err=%v", exists, info, err)
	}
	got, err := tlsCli.Get(context.Background(), "snapshots/123456/test.txt", 1024)
	if err != nil || string(got) != "hello-webdav" {
		t.Fatalf("Get unexpected: %q err=%v", string(got), err)
	}
	items, statusCode, err := tlsCli.Propfind(context.Background(), "snapshots/123456", 1)
	if err != nil || statusCode != http.StatusMultiStatus || len(items) < 2 {
		t.Fatalf("Propfind Depth 1 unexpected: status=%d items=%+v err=%v", statusCode, items, err)
	}
	if err := tlsCli.Delete(context.Background(), "snapshots/123456/test.txt"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	exists, _, err = tlsCli.Head(context.Background(), "snapshots/123456/test.txt")
	if err != nil || exists {
		t.Fatalf("expected deleted file to be gone: exists=%v err=%v", exists, err)
	}

	// Wrong credentials -> 401 and error must NEVER leak password or Basic auth token.
	badCli, err := NewClient(ClientOptions{
		EndpointURL:       httpSrv.URL + "/dav",
		RemotePath:        "/cs2backup",
		Username:          "davuser",
		Password:          "WRONG_SECRET_PASS_999",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	badRes, badErr := badCli.TestConnection(context.Background())
	if badErr == nil || (badRes != nil && badRes.Success) {
		t.Fatalf("expected auth failure, got res=%+v err=%v", badRes, badErr)
	}
	if strings.Contains(badErr.Error(), "WRONG_SECRET_PASS_999") || strings.Contains(badErr.Error(), "Basic ") {
		t.Fatalf("error message leaked credentials: %v", badErr)
	}
}

func TestIncrementalPushAndVerifiedPull(t *testing.T) {
	mock := newMockWebDAVServer("/dav", "syncuser", "syncpass")
	srv := httptest.NewServer(mock)
	defer srv.Close()

	cli, err := NewClient(ClientOptions{
		EndpointURL:       srv.URL + "/dav",
		RemotePath:        "/cs2backup",
		Username:          "syncuser",
		Password:          "syncpass",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	tmp := testutil.TempDir(t)
	devABackup := filepath.Join(tmp, "devA_backup")
	devBBackup := filepath.Join(tmp, "devB_backup")
	liveUserdata := filepath.Join(tmp, "Steam", "userdata", "123456", "730", "local", "cfg")
	if err := os.MkdirAll(liveUserdata, 0o755); err != nil {
		t.Fatal(err)
	}
	liveFile := filepath.Join(liveUserdata, "cs2_user_keys_0_slot0.vcfg")
	if err := os.WriteFile(liveFile, []byte("LIVE_UNMODIFIED_CONTENT"), 0o644); err != nil {
		t.Fatal(err)
	}

	seedLocalSnapshot(t, devABackup, "123456", "20260501_100000", "2026-05-01T10:00:00Z", "snap 1", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "keys-v1",
		"local/cfg/cs2_video.txt":              "video-v1",
	})
	seedLocalSnapshot(t, devABackup, "123456", "20260501_110000", "2026-05-01T11:00:00Z", "snap 2", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "keys-v2",
	})

	optsA := SyncOptions{BackupPath: devABackup, ConfigDir: filepath.Join(tmp, "cfgA"), DeviceName: "PC-A"}

	// Dry-run preview shows 2 to upload.
	preview, err := PreviewSync(context.Background(), cli, optsA)
	if err != nil {
		t.Fatalf("PreviewSync failed: %v", err)
	}
	if len(preview.ToUpload) != 2 || len(preview.ToDownload) != 0 || preview.SkippedCount != 0 {
		t.Fatalf("unexpected initial preview: %+v", preview)
	}

	// Push #1 uploads both snapshots.
	push1, err := Sync(context.Background(), cli, "push", optsA)
	if err != nil {
		t.Fatalf("Sync push #1 failed: %v", err)
	}
	if len(push1.Uploaded) != 2 || push1.SkippedCount != 0 || len(push1.Conflicts) != 0 {
		t.Fatalf("unexpected push #1 result: %+v", push1)
	}

	// Push #2 with unchanged snapshots MUST skip both and make ZERO PUT requests!
	mock.resetCounts()
	push2, err := Sync(context.Background(), cli, "push", optsA)
	if err != nil {
		t.Fatalf("Sync push #2 failed: %v", err)
	}
	if len(push2.Uploaded) != 0 || push2.SkippedCount != 2 {
		t.Fatalf("expected 0 uploaded & 2 skipped on second push, got %+v", push2)
	}
	if mock.putCount != 0 || mock.zipPutCount != 0 {
		t.Fatalf("expected 0 PUT requests on unchanged incremental push, got put=%d zipPut=%d", mock.putCount, mock.zipPutCount)
	}

	// Add 3rd snapshot on Device A -> incremental push uploads ONLY 1 ZIP!
	seedLocalSnapshot(t, devABackup, "123456", "20260501_120000", "2026-05-01T12:00:00Z", "snap 3", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "keys-v3",
	})
	mock.resetCounts()
	push3, err := Sync(context.Background(), cli, "push", optsA)
	if err != nil {
		t.Fatalf("Sync push #3 failed: %v", err)
	}
	if len(push3.Uploaded) != 1 || push3.SkippedCount != 2 || mock.zipPutCount != 1 {
		t.Fatalf("expected 1 incremental ZIP upload, got res=%+v zipPut=%d", push3, mock.zipPutCount)
	}

	// Device B pulls all 3 snapshots cleanly.
	optsB := SyncOptions{BackupPath: devBBackup, ConfigDir: filepath.Join(tmp, "cfgB"), DeviceName: "PC-B"}
	pull1, err := Sync(context.Background(), cli, "pull", optsB)
	if err != nil {
		t.Fatalf("Sync pull #1 failed: %v", err)
	}
	if len(pull1.Downloaded) != 3 || len(pull1.Conflicts) != 0 {
		t.Fatalf("expected 3 downloaded snapshots, got %+v", pull1)
	}

	// Verify pulled snapshot integrity via backup.VerifySnapshotIntegrity.
	for _, id := range []string{"20260501_100000", "20260501_110000", "20260501_120000"} {
		report, vErr := backup.VerifySnapshotIntegrity(devBBackup, "123456", id)
		if vErr != nil || !report.Healthy {
			t.Fatalf("pulled snapshot %s failed integrity check: report=%+v err=%v", id, report, vErr)
		}
	}

	// Live Steam userdata must NEVER be touched by pull.
	liveBytes, err := os.ReadFile(liveFile)
	if err != nil || string(liveBytes) != "LIVE_UNMODIFIED_CONTENT" {
		t.Fatalf("live userdata was unexpectedly modified: %q err=%v", string(liveBytes), err)
	}

	// Second pull on Device B skips all 3 without downloading ZIPs.
	mock.resetCounts()
	pull2, err := Sync(context.Background(), cli, "pull", optsB)
	if err != nil {
		t.Fatalf("Sync pull #2 failed: %v", err)
	}
	if len(pull2.Downloaded) != 0 || pull2.SkippedCount != 3 {
		t.Fatalf("expected 0 downloaded & 3 skipped, got %+v", pull2)
	}
}

func TestPullRejectsTamperedAndZipSlipBeforeCreatingTargetDir(t *testing.T) {
	cases := []struct {
		name      string
		buildCase func(t *testing.T) (RemoteSnapshotEntry, []byte)
		wantErr   string
	}{
		{
			name: "tampered_zip_sha256",
			buildCase: func(t *testing.T) (RemoteSnapshotEntry, []byte) {
				payload := []byte("clean-config")
				h := sha256.Sum256(payload)
				fh := map[string]string{"local/cfg/a.cfg": hex.EncodeToString(h[:])}
				mBytes, _ := json.Marshal(SnapshotZipManifest{
					SchemaVersion: 1, AccountID: "777", SnapshotID: "20260501_000001",
					CreatedAt: "2026-05-01T00:00:01Z", FileHashes: fh,
				})
				zipBytes, _ := buildCustomZip(t, map[string][]byte{
					"manifest.json":         mBytes,
					"files/local/cfg/a.cfg": payload,
				})
				return RemoteSnapshotEntry{
					AccountID:      "777",
					SnapshotID:     "20260501_000001",
					CreatedAt:      "2026-05-01T00:00:01Z",
					ManifestSHA256: ComputeManifestSHA256(fh, "", false),
					ZipSHA256:      "0000000000000000000000000000000000000000000000000000000000000000",
					ZipSize:        int64(len(zipBytes)),
					RemoteFile:     "snapshots/777/20260501_000001.zip",
				}, zipBytes
			},
			wantErr: "ZIP 校验和不匹配",
		},
		{
			name: "tampered_payload_file_sha256",
			buildCase: func(t *testing.T) (RemoteSnapshotEntry, []byte) {
				orig := []byte("original-content")
				h := sha256.Sum256(orig)
				fh := map[string]string{"local/cfg/a.cfg": hex.EncodeToString(h[:])}
				mBytes, _ := json.Marshal(SnapshotZipManifest{
					SchemaVersion: 1, AccountID: "777", SnapshotID: "20260501_000002",
					CreatedAt: "2026-05-01T00:00:02Z", FileHashes: fh,
				})
				// ZIP itself has tampered file bytes, while zip_sha256 matches the tampered ZIP!
				zipBytes, zipSHA := buildCustomZip(t, map[string][]byte{
					"manifest.json":         mBytes,
					"files/local/cfg/a.cfg": []byte("TAMPERED-CONTENT"),
				})
				return RemoteSnapshotEntry{
					AccountID:      "777",
					SnapshotID:     "20260501_000002",
					CreatedAt:      "2026-05-01T00:00:02Z",
					ManifestSHA256: ComputeManifestSHA256(fh, "", false),
					ZipSHA256:      zipSHA,
					ZipSize:        int64(len(zipBytes)),
					RemoteFile:     "snapshots/777/20260501_000002.zip",
				}, zipBytes
			},
			wantErr: "SHA-256 校验失败",
		},
		{
			name: "zip_slip_traversal",
			buildCase: func(t *testing.T) (RemoteSnapshotEntry, []byte) {
				payload := []byte("evil")
				h := sha256.Sum256(payload)
				fh := map[string]string{"local/cfg/a.cfg": hex.EncodeToString(h[:])}
				mBytes, _ := json.Marshal(SnapshotZipManifest{
					SchemaVersion: 1, AccountID: "777", SnapshotID: "20260501_000003",
					CreatedAt: "2026-05-01T00:00:03Z", FileHashes: fh,
				})
				zipBytes, zipSHA := buildCustomZip(t, map[string][]byte{
					"manifest.json":         mBytes,
					"files/local/cfg/a.cfg": payload,
					"../../escaped.txt":     []byte("pwned"),
				})
				return RemoteSnapshotEntry{
					AccountID:      "777",
					SnapshotID:     "20260501_000003",
					CreatedAt:      "2026-05-01T00:00:03Z",
					ManifestSHA256: ComputeManifestSHA256(fh, "", false),
					ZipSHA256:      zipSHA,
					ZipSize:        int64(len(zipBytes)),
					RemoteFile:     "snapshots/777/20260501_000003.zip",
				}, zipBytes
			},
			wantErr: "Zip-Slip",
		},
		{
			name: "empty_manifest",
			buildCase: func(t *testing.T) (RemoteSnapshotEntry, []byte) {
				fh := map[string]string{}
				mBytes, _ := json.Marshal(SnapshotZipManifest{
					SchemaVersion: 1, AccountID: "777", SnapshotID: "20260501_000004",
					CreatedAt: "2026-05-01T00:00:04Z", FileHashes: fh,
				})
				zipBytes, zipSHA := buildCustomZip(t, map[string][]byte{
					"manifest.json": mBytes,
				})
				return RemoteSnapshotEntry{
					AccountID:      "777",
					SnapshotID:     "20260501_000004",
					CreatedAt:      "2026-05-01T00:00:04Z",
					ManifestSHA256: ComputeManifestSHA256(fh, "", false),
					ZipSHA256:      zipSHA,
					ZipSize:        int64(len(zipBytes)),
					RemoteFile:     "snapshots/777/20260501_000004.zip",
				}, zipBytes
			},
			wantErr: "manifest.json 为空",
		},
		{
			name: "unlisted_extra_file_in_zip",
			buildCase: func(t *testing.T) (RemoteSnapshotEntry, []byte) {
				payload := []byte("legit")
				h := sha256.Sum256(payload)
				fh := map[string]string{"local/cfg/a.cfg": hex.EncodeToString(h[:])}
				mBytes, _ := json.Marshal(SnapshotZipManifest{
					SchemaVersion: 1, AccountID: "777", SnapshotID: "20260501_000005",
					CreatedAt: "2026-05-01T00:00:05Z", FileHashes: fh,
				})
				zipBytes, zipSHA := buildCustomZip(t, map[string][]byte{
					"manifest.json":            mBytes,
					"files/local/cfg/a.cfg":    payload,
					"files/local/cfg/sneak.sh": []byte("unlisted-payload"),
				})
				return RemoteSnapshotEntry{
					AccountID:      "777",
					SnapshotID:     "20260501_000005",
					CreatedAt:      "2026-05-01T00:00:05Z",
					ManifestSHA256: ComputeManifestSHA256(fh, "", false),
					ZipSHA256:      zipSHA,
					ZipSize:        int64(len(zipBytes)),
					RemoteFile:     "snapshots/777/20260501_000005.zip",
				}, zipBytes
			},
			wantErr: "未在 manifest.json 中声明的文件",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMockWebDAVServer("/dav", "u", "p")
			srv := httptest.NewServer(mock)
			defer srv.Close()

			entry, zipBytes := tc.buildCase(t)
			idxBytes, _ := json.Marshal(RemoteIndex{
				SchemaVersion: 1,
				Snapshots:     []RemoteSnapshotEntry{entry},
			})
			mock.setFile("/dav/cs2backup/index.json", idxBytes)
			mock.setFile("/dav/cs2backup/"+entry.RemoteFile, zipBytes)

			cli, err := NewClient(ClientOptions{
				EndpointURL:       srv.URL + "/dav",
				RemotePath:        "/cs2backup",
				Username:          "u",
				Password:          "p",
				AllowInsecureHTTP: true,
			})
			if err != nil {
				t.Fatal(err)
			}

			tmp := testutil.TempDir(t)
			backupDir := filepath.Join(tmp, "backup")
			_, pullErr := Sync(context.Background(), cli, "pull", SyncOptions{
				BackupPath: backupDir,
				ConfigDir:  filepath.Join(tmp, "cfg"),
			})
			if pullErr == nil {
				t.Fatalf("expected pull error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(pullErr.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, pullErr)
			}

			// Critical safety invariant (CODING_STANDARDS §4): NO target directory created on disk!
			acctDir := filepath.Join(backupDir, "snapshots", entry.AccountID)
			if _, statErr := os.Stat(acctDir); !os.IsNotExist(statErr) {
				t.Fatalf("target snapshot directory %s should NOT exist after rejected pull", acctDir)
			}
			if _, statErr := os.Stat(filepath.Join(tmp, "escaped.txt")); !os.IsNotExist(statErr) {
				t.Fatalf("zip-slip file escaped.txt was written!")
			}
		})
	}
}

func TestConflictPreservationOnPushAndPull(t *testing.T) {
	mock := newMockWebDAVServer("/dav", "u", "p")
	srv := httptest.NewServer(mock)
	defer srv.Close()

	cli, err := NewClient(ClientOptions{
		EndpointURL:       srv.URL + "/dav",
		RemotePath:        "/cs2backup",
		Username:          "u",
		Password:          "p",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	tmp := testutil.TempDir(t)
	devABackup := filepath.Join(tmp, "devA")
	devBBackup := filepath.Join(tmp, "devB")
	fixedTime := time.Date(2026, 5, 1, 15, 30, 0, 0, time.UTC)

	// Device A pushes snapshot 20260501_120000 with content "REMOTE_ORIGINAL_NEWER".
	seedLocalSnapshot(t, devABackup, "123456", "20260501_120000", "2026-05-01T12:05:00Z", "device A", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "REMOTE_ORIGINAL_NEWER",
	})
	if _, err := Sync(context.Background(), cli, "push", SyncOptions{
		BackupPath: devABackup,
		ConfigDir:  filepath.Join(tmp, "cfgA"),
		DeviceName: "PC-A",
		Now:        func() time.Time { return fixedTime },
	}); err != nil {
		t.Fatalf("Device A push failed: %v", err)
	}

	origRemotePath := "/dav/cs2backup/snapshots/123456/20260501_120000.zip"
	origRemoteZipBytes, ok := mock.getFile(origRemotePath)
	if !ok {
		t.Fatalf("expected original remote ZIP at %s", origRemotePath)
	}

	// Device B independently has SAME snapshot ID 20260501_120000 with DIFFERENT content "LOCAL_DIVERGENT".
	seedLocalSnapshot(t, devBBackup, "123456", "20260501_120000", "2026-05-01T12:10:00Z", "device B", map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "LOCAL_DIVERGENT",
	})
	optsB := SyncOptions{
		BackupPath: devBBackup,
		ConfigDir:  filepath.Join(tmp, "cfgB"),
		DeviceName: "PC-B",
		Now:        func() time.Time { return fixedTime },
	}

	// Preview must detect the conflict.
	prev, err := PreviewSync(context.Background(), cli, optsB)
	if err != nil {
		t.Fatalf("PreviewSync failed: %v", err)
	}
	if len(prev.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict in preview, got %+v", prev)
	}

	// 1) Push from Device B: MUST NOT overwrite remote original ZIP! Uploads conflict-preserved filename instead.
	pushRes, err := Sync(context.Background(), cli, "push", optsB)
	if err != nil {
		t.Fatalf("Device B conflict push failed: %v", err)
	}
	if len(pushRes.Conflicts) != 1 || len(pushRes.Uploaded) != 1 {
		t.Fatalf("expected 1 conflict & 1 conflict-preserved upload, got %+v", pushRes)
	}
	if !strings.Contains(pushRes.Conflicts[0].PreservedID, "20260501_120000_conflict_") {
		t.Fatalf("expected conflict-preserving ID, got %q", pushRes.Conflicts[0].PreservedID)
	}
	afterPushRemoteZipBytes, _ := mock.getFile(origRemotePath)
	if !bytes.Equal(origRemoteZipBytes, afterPushRemoteZipBytes) {
		t.Fatalf("CRITICAL: original remote snapshot ZIP was overwritten during conflict push!")
	}
	if _, exists := mock.getFile("/dav/cs2backup/" + pushRes.Conflicts[0].RemoteFile); !exists {
		t.Fatalf("expected conflict-preserved ZIP at %s", pushRes.Conflicts[0].RemoteFile)
	}

	// 2) Pull on Device B: MUST NOT overwrite local original snapshot! Saves remote under conflict-preserved ID.
	pullRes, err := Sync(context.Background(), cli, "pull", optsB)
	if err != nil {
		t.Fatalf("Device B conflict pull failed: %v", err)
	}
	if len(pullRes.Conflicts) != 1 || len(pullRes.Downloaded) != 1 {
		t.Fatalf("expected 1 conflict & 1 conflict-preserved download, got %+v", pullRes)
	}
	if !strings.Contains(pullRes.Conflicts[0].PreservedID, "20260501_120000_remote_") {
		t.Fatalf("expected remote conflict-preserving ID, got %q", pullRes.Conflicts[0].PreservedID)
	}

	// Local original snapshot MUST remain untouched.
	localOrigBytes, err := os.ReadFile(filepath.Join(devBBackup, "snapshots", "123456", "20260501_120000", "local", "cfg", "cs2_user_keys_0_slot0.vcfg"))
	if err != nil || string(localOrigBytes) != "LOCAL_DIVERGENT" {
		t.Fatalf("CRITICAL: local snapshot was overwritten during conflict pull! got %q err=%v", string(localOrigBytes), err)
	}
	// Conflict-preserved remote snapshot MUST contain remote original content.
	preservedRemoteBytes, err := os.ReadFile(filepath.Join(devBBackup, "snapshots", "123456", pullRes.Conflicts[0].PreservedID, "local", "cfg", "cs2_user_keys_0_slot0.vcfg"))
	if err != nil || string(preservedRemoteBytes) != "REMOTE_ORIGINAL_NEWER" {
		t.Fatalf("expected conflict-preserved remote content, got %q err=%v", string(preservedRemoteBytes), err)
	}

	// Subsequent PreviewSync and Sync("both") should now be reconciled (no infinite conflict loop!).
	prevAfter, err := PreviewSync(context.Background(), cli, optsB)
	if err != nil {
		t.Fatalf("PreviewSync after conflict resolution failed: %v", err)
	}
	if len(prevAfter.ToUpload) != 0 || len(prevAfter.ToDownload) != 0 || len(prevAfter.Conflicts) != 0 {
		t.Fatalf("expected reconciled state with 0 pending items/conflicts, got %+v", prevAfter)
	}
}

func TestBidirectionalSyncBothPreservesConflictsAndSyncsBothDirections(t *testing.T) {
	mock := newMockWebDAVServer("/dav", "u", "p")
	srv := httptest.NewServer(mock)
	defer srv.Close()

	cli, err := NewClient(ClientOptions{
		EndpointURL:       srv.URL + "/dav",
		RemotePath:        "/cs2backup",
		Username:          "u",
		Password:          "p",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	tmp := testutil.TempDir(t)
	devA := filepath.Join(tmp, "devA")
	devB := filepath.Join(tmp, "devB")
	fixedTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	// Device A seeds remote with snap_remote_only + snap_shared (remote version).
	seedLocalSnapshot(t, devA, "999", "20260601_010000", "2026-06-01T01:00:00Z", "remote only", map[string]string{
		"local/cfg/r.cfg": "REMOTE_ONLY_DATA",
	})
	seedLocalSnapshot(t, devA, "999", "20260601_020000", "2026-06-01T02:00:00Z", "shared remote", map[string]string{
		"local/cfg/s.cfg": "SHARED_REMOTE_VERSION",
	})
	if _, err := Sync(context.Background(), cli, "push", SyncOptions{
		BackupPath: devA,
		ConfigDir:  filepath.Join(tmp, "cfgA"),
		Now:        func() time.Time { return fixedTime },
	}); err != nil {
		t.Fatalf("seed remote push failed: %v", err)
	}

	origRemoteShared, _ := mock.getFile("/dav/cs2backup/snapshots/999/20260601_020000.zip")

	// Device B has snap_local_only + snap_shared (local divergent version).
	seedLocalSnapshot(t, devB, "999", "20260601_030000", "2026-06-01T03:00:00Z", "local only", map[string]string{
		"local/cfg/l.cfg": "LOCAL_ONLY_DATA",
	})
	seedLocalSnapshot(t, devB, "999", "20260601_020000", "2026-06-01T02:30:00Z", "shared local", map[string]string{
		"local/cfg/s.cfg": "SHARED_LOCAL_VERSION",
	})

	optsB := SyncOptions{
		BackupPath: devB,
		ConfigDir:  filepath.Join(tmp, "cfgB"),
		DeviceName: "PC-B",
		Now:        func() time.Time { return fixedTime },
	}

	bothRes, err := Sync(context.Background(), cli, "both", optsB)
	if err != nil {
		t.Fatalf("Sync both failed: %v", err)
	}
	if len(bothRes.Downloaded) != 2 || len(bothRes.Uploaded) != 2 || len(bothRes.Conflicts) != 2 {
		t.Fatalf("expected 2 downloaded, 2 uploaded, 2 conflicts (pull+push preservation); got %+v", bothRes)
	}

	// Verify neither original was overwritten.
	afterRemoteShared, _ := mock.getFile("/dav/cs2backup/snapshots/999/20260601_020000.zip")
	if !bytes.Equal(origRemoteShared, afterRemoteShared) {
		t.Fatalf("remote original shared ZIP was overwritten during Sync(both)")
	}
	localShared, err := os.ReadFile(filepath.Join(devB, "snapshots", "999", "20260601_020000", "local", "cfg", "s.cfg"))
	if err != nil || string(localShared) != "SHARED_LOCAL_VERSION" {
		t.Fatalf("local original shared snapshot was overwritten during Sync(both): %q err=%v", string(localShared), err)
	}

	// Subsequent preview MUST be completely clean (0 to_upload, 0 to_download, 0 conflicts).
	prev, err := PreviewSync(context.Background(), cli, optsB)
	if err != nil {
		t.Fatalf("PreviewSync after both failed: %v", err)
	}
	if len(prev.ToUpload) != 0 || len(prev.ToDownload) != 0 || len(prev.Conflicts) != 0 {
		t.Fatalf("expected fully reconciled preview after Sync(both), got %+v", prev)
	}
}

type countingSecretProtector struct {
	inner          SecretProtector
	unprotectCalls int
}

func (c *countingSecretProtector) Protect(plain string) (string, error) {
	return c.inner.Protect(plain)
}

func (c *countingSecretProtector) Unprotect(cipher string) (string, error) {
	c.unprotectCalls++
	return c.inner.Unprotect(cipher)
}

func TestResolveConnectionForTest_NoCrossHostOrHTTPDowngradePasswordLeak(t *testing.T) {
	spy := &countingSecretProtector{inner: fakeSecretProtector{}}
	restore := SetSecretProtectorForTesting(spy)
	defer restore()

	tmp := testutil.TempDir(t)
	cs, err := store.NewConfigStore(tmp)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := SaveConfig(cs, SaveConfigRequest{
		Enabled:     true,
		EndpointURL: "https://dav.jianguoyun.com/dav",
		RemotePath:  "/cs2backup",
		Username:    "saved_user",
		Password:    "UltraSecretPassword999",
	}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	// 1. Cross-host test with blank password MUST NOT decrypt or send saved password.
	spy.unprotectCalls = 0
	crossHostConn, err := ResolveConnectionForTest(cs, SaveConfigRequest{
		EndpointURL: "https://attacker.example.com/dav",
		RemotePath:  "/cs2backup",
		Username:    "other_user",
		Password:    "",
	})
	if err != nil {
		t.Fatalf("ResolveConnectionForTest cross-host: %v", err)
	}
	if crossHostConn.Password != "" || spy.unprotectCalls != 0 {
		t.Fatalf("cross-host leaked stored password: pwd=%q unprotectCalls=%d", crossHostConn.Password, spy.unprotectCalls)
	}

	// 2. HTTPS -> HTTP downgrade on same host MUST NOT decrypt or send saved password.
	spy.unprotectCalls = 0
	downgradeConn, err := ResolveConnectionForTest(cs, SaveConfigRequest{
		EndpointURL:       "http://dav.jianguoyun.com/dav",
		RemotePath:        "/cs2backup",
		Username:          "saved_user",
		Password:          "",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatalf("ResolveConnectionForTest http downgrade: %v", err)
	}
	if downgradeConn.Password != "" || spy.unprotectCalls != 0 {
		t.Fatalf("HTTP downgrade leaked stored password: pwd=%q unprotectCalls=%d", downgradeConn.Password, spy.unprotectCalls)
	}

	// 3. Different port on same host MUST NOT decrypt or send saved password.
	spy.unprotectCalls = 0
	diffPortConn, err := ResolveConnectionForTest(cs, SaveConfigRequest{
		EndpointURL: "https://dav.jianguoyun.com:8443/dav",
		RemotePath:  "/cs2backup",
		Username:    "saved_user",
		Password:    "",
	})
	if err != nil {
		t.Fatalf("ResolveConnectionForTest different port: %v", err)
	}
	if diffPortConn.Password != "" || spy.unprotectCalls != 0 {
		t.Fatalf("different port leaked stored password: pwd=%q unprotectCalls=%d", diffPortConn.Password, spy.unprotectCalls)
	}

	// 4. Same normalized (scheme, host) with different casing / subpath / default port SHOULD reuse stored password.
	for _, sameURL := range []string{
		"HTTPS://DAV.JIANGUOYUN.COM/dav/other",
		"https://dav.jianguoyun.com:443/dav",
		"",
	} {
		spy.unprotectCalls = 0
		conn, err := ResolveConnectionForTest(cs, SaveConfigRequest{
			EndpointURL: sameURL,
			RemotePath:  "/cs2backup",
			Username:    "saved_user",
			Password:    "",
		})
		if err != nil {
			t.Fatalf("ResolveConnectionForTest(%q): %v", sameURL, err)
		}
		if conn.Password != "UltraSecretPassword999" || spy.unprotectCalls != 1 {
			t.Fatalf("ResolveConnectionForTest(%q) expected reused password, got pwd=%q unprotectCalls=%d", sameURL, conn.Password, spy.unprotectCalls)
		}
	}
}
