package lan

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"cs2backup/internal/testutil"
)

func TestServerInfoAndLifecycle(t *testing.T) {
	s := NewServer()
	s.SetPort(0) // dynamic port
	s.SetShareName("TestHost")
	s.SetAppVersion("2.0.0")

	if err := s.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer s.Stop()

	if !s.IsRunning() {
		t.Fatalf("server should be marked running")
	}

	port := s.GetPort()
	if port <= 0 {
		t.Fatalf("server port not assigned: %d", port)
	}

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/lan/info", port))
	if err != nil {
		t.Fatalf("failed GET /api/lan/info: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK, got %d", resp.StatusCode)
	}

	var info map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		t.Fatalf("decode info response failed: %v", err)
	}

	if info["name"] != "TestHost" {
		t.Errorf("info name = %v; want TestHost", info["name"])
	}
	if info["app_version"] != "2.0.0" {
		t.Errorf("info app_version = %v; want 2.0.0", info["app_version"])
	}

	if err := s.Stop(); err != nil {
		t.Errorf("stop failed: %v", err)
	}
	if s.IsRunning() {
		t.Errorf("server still running after Stop")
	}
}

func TestPINAuthAndRateLimit(t *testing.T) {
	s := NewServer()
	s.SetPort(0)
	s.SetPINEnabled(true)
	pin := s.GetPIN()
	if len(pin) != 6 {
		t.Fatalf("expected 6-digit PIN, got %s", pin)
	}

	if err := s.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer s.Stop()

	port := s.GetPort()
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	// 1. Unauthenticated request to protected endpoint should fail (401)
	resp, err := http.Get(baseURL + "/api/lan/backups")
	if err != nil {
		t.Fatalf("GET /api/lan/backups failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized, got %d", resp.StatusCode)
	}

	// 2. Wrong PIN attempts trigger rate limiting after 5 attempts
	client := &http.Client{Timeout: 2 * time.Second}
	for i := 1; i <= 5; i++ {
		reqBody := `{"pin":"000000"}`
		if pin == "000000" {
			reqBody = `{"pin":"111111"}`
		}
		authResp, err := client.Post(baseURL+"/api/lan/auth", "application/json", strings.NewReader(reqBody))
		if err != nil {
			t.Fatalf("attempt %d failed: %v", i, err)
		}
		authResp.Body.Close()
		if i < 5 && authResp.StatusCode != http.StatusUnauthorized {
			t.Errorf("attempt %d: expected 401, got %d", i, authResp.StatusCode)
		}
	}

	// 6th attempt should be rate limited (429)
	reqBody := `{"pin":"000000"}`
	authResp, err := client.Post(baseURL+"/api/lan/auth", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatalf("attempt 6 failed: %v", err)
	}
	authResp.Body.Close()
	if authResp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("expected 429 Too Many Requests, got %d", authResp.StatusCode)
	}

	// 3. Clear rate limit by regenerating PIN / resetting failed attempts
	newPIN, err := s.RegeneratePIN()
	if err != nil {
		t.Fatalf("RegeneratePIN failed: %v", err)
	}
	if len(newPIN) != 6 {
		t.Errorf("regenerated PIN invalid: %s", newPIN)
	}

	// 4. Authenticate with correct PIN
	validBody := fmt.Sprintf(`{"pin":"%s"}`, newPIN)
	authResp, err = client.Post(baseURL+"/api/lan/auth", "application/json", strings.NewReader(validBody))
	if err != nil {
		t.Fatalf("valid auth failed: %v", err)
	}
	defer authResp.Body.Close()

	if authResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for valid PIN, got %d", authResp.StatusCode)
	}

	var authData struct {
		Success bool   `json:"success"`
		Token   string `json:"token"`
	}
	if err := json.NewDecoder(authResp.Body).Decode(&authData); err != nil {
		t.Fatalf("decode auth data failed: %v", err)
	}
	if !authData.Success || authData.Token == "" {
		t.Fatalf("auth data invalid: %+v", authData)
	}

	// 5. Access /api/lan/backups with token
	req, _ := http.NewRequest("GET", baseURL+"/api/lan/backups", nil)
	req.Header.Set("Authorization", "Bearer "+authData.Token)
	backupsResp, err := client.Do(req)
	if err != nil {
		t.Fatalf("authenticated GET /api/lan/backups failed: %v", err)
	}
	defer backupsResp.Body.Close()

	if backupsResp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK with valid token, got %d", backupsResp.StatusCode)
	}
}

func TestPINAuthRateLimit_IgnoresXForwardedFor(t *testing.T) {
	s := NewServer()
	s.SetPort(0)
	s.SetPINEnabled(true)
	s.SetPIN("654321")

	if err := s.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer s.Stop()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", s.GetPort())
	client := &http.Client{Timeout: 2 * time.Second}

	for i := 1; i <= 5; i++ {
		req, err := http.NewRequest(http.MethodPost, baseURL+"/api/lan/auth", strings.NewReader(`{"pin":"000000"}`))
		if err != nil {
			t.Fatalf("attempt %d build request failed: %v", i, err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("10.0.0.%d", i))

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("attempt %d failed: %v", i, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401 Unauthorized, got %d", i, resp.StatusCode)
		}
	}

	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/lan/auth", strings.NewReader(`{"pin":"000000"}`))
	if err != nil {
		t.Fatalf("attempt 6 build request failed: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "10.0.0.99")

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("attempt 6 failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests despite spoofed X-Forwarded-For, got %d", resp.StatusCode)
	}
}

type failingRandReader struct {
	err error
}

func (f failingRandReader) Read([]byte) (int, error) {
	return 0, f.err
}

func TestRegeneratePIN_ReturnsErrorOnRandFailure(t *testing.T) {
	s := NewServer()
	s.SetPIN("884210")
	s.randReader = failingRandReader{err: errors.New("entropy unavailable")}

	pin, err := s.RegeneratePIN()
	if err == nil {
		t.Fatalf("expected error when random source fails, got nil (pin=%q)", pin)
	}
	if pin == "123456" || pin != "" {
		t.Fatalf("expected empty PIN on error (never fallback 123456), got %q", pin)
	}
	if got := s.GetPIN(); got != "884210" {
		t.Fatalf("existing PIN should remain unchanged on error: got %q, want %q", got, "884210")
	}
}

func TestPINAuth_EmptyPINGuardAndVerification(t *testing.T) {
	s := NewServer()
	s.SetPort(0)
	s.SetPINEnabled(true)
	s.SetPIN("")

	if err := s.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer s.Stop()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", s.GetPort())
	client := &http.Client{Timeout: 2 * time.Second}

	resp, err := client.Post(baseURL+"/api/lan/auth", "application/json", strings.NewReader(`{"pin":""}`))
	if err != nil {
		t.Fatalf("empty pin auth request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when server PIN is empty, got %d", resp.StatusCode)
	}

	s.SetPIN("907153")
	for _, wrong := range []string{"", "90715", "9071530", "907154"} {
		body := fmt.Sprintf(`{"pin":%q}`, wrong)
		r, err := client.Post(baseURL+"/api/lan/auth", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("wrong pin %q request failed: %v", wrong, err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("wrong pin %q: expected 401, got %d", wrong, r.StatusCode)
		}
	}

	okResp, err := client.Post(baseURL+"/api/lan/auth", "application/json", strings.NewReader(`{"pin":"907153"}`))
	if err != nil {
		t.Fatalf("valid pin request failed: %v", err)
	}
	okResp.Body.Close()
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for valid PIN, got %d", okResp.StatusCode)
	}
}

func TestBackupsListAndDownload(t *testing.T) {
	tempDir := testutil.TempDir(t)

	// Create a fake local backup folder: userdata_backup/12345/730/local/cfg/
	localDir := filepath.Join(tempDir, "userdata_backup", "12345", "730", "local", "cfg")
	os.MkdirAll(localDir, 0755)
	os.WriteFile(filepath.Join(localDir, "cs2_video.txt"), []byte("video_settings"), 0644)

	// Create a fake ZIP package
	zipFile := filepath.Join(tempDir, "CS2Backup_Test_1.zip")
	_, err := CreateLANPackage(PackageOptions{
		AccountID:       "123456789",
		Name:            "ZywOo_Shared",
		IncludeUserdata: true,
		UserdataDir:     filepath.Join(tempDir, "userdata_backup", "12345"),
		IncludeCfg:      false,
		OutputPath:      zipFile,
	})
	if err != nil {
		t.Fatalf("failed creating zip package: %v", err)
	}

	s := NewServer()
	s.SetPort(0)
	s.SetPINEnabled(false) // public mode for ease of test
	s.SetBackupRoot(tempDir)
	s.AddZIPBackup(zipFile)
	s.AddLocalBackup("12345", "Local_s1mple", filepath.Join(tempDir, "userdata_backup", "12345"))

	if err := s.Start(); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer s.Stop()

	port := s.GetPort()
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	// List backups
	resp, err := http.Get(baseURL + "/api/lan/backups")
	if err != nil {
		t.Fatalf("GET /api/lan/backups failed: %v", err)
	}
	defer resp.Body.Close()

	var data struct {
		Backups []SharedBackupItem `json:"backups"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		t.Fatalf("decode backups failed: %v", err)
	}

	if len(data.Backups) != 2 {
		t.Fatalf("expected 2 backups, got %d", len(data.Backups))
	}

	var zipItem, localItem *SharedBackupItem
	for i := range data.Backups {
		if data.Backups[i].IsLocal {
			localItem = &data.Backups[i]
		} else {
			zipItem = &data.Backups[i]
		}
	}

	if zipItem == nil || localItem == nil {
		t.Fatalf("missing zipItem or localItem in backups: %+v", data.Backups)
	}

	// Download ZIP package
	zipResp, err := http.Get(baseURL + "/api/lan/download/" + zipItem.ID)
	if err != nil {
		t.Fatalf("download zip failed: %v", err)
	}
	defer zipResp.Body.Close()
	if zipResp.StatusCode != http.StatusOK {
		t.Errorf("download zip status = %d; want 200", zipResp.StatusCode)
	}
	zipBytes, _ := io.ReadAll(zipResp.Body)
	if len(zipBytes) == 0 {
		t.Errorf("downloaded zip is empty")
	}

	// Download local backup (streams as zip on the fly)
	locResp, err := http.Get(baseURL + "/api/lan/download/" + localItem.ID)
	if err != nil {
		t.Fatalf("download local failed: %v", err)
	}
	defer locResp.Body.Close()
	if locResp.StatusCode != http.StatusOK {
		t.Errorf("download local status = %d; want 200", locResp.StatusCode)
	}
	locBytes, _ := io.ReadAll(locResp.Body)
	if len(locBytes) == 0 {
		t.Errorf("downloaded local backup is empty")
	}

	// Verify local downloaded zip contains restore.bat
	zr, err := zip.NewReader(bytes.NewReader(locBytes), int64(len(locBytes)))
	if err != nil {
		t.Fatalf("failed reading downloaded local zip: %v", err)
	}
	hasRestore := false
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "restore.bat") {
			hasRestore = true
		}
	}
	if !hasRestore {
		t.Errorf("downloaded local zip missing restore.bat")
	}
}

func TestHandleBackups_ListsMetadataWithoutFullValidation(t *testing.T) {
	tempDir := testutil.TempDir(t)

	userdataDir := filepath.Join(tempDir, "730", "local", "cfg")
	if err := os.MkdirAll(userdataDir, 0755); err != nil {
		t.Fatalf("mkdir userdataDir failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userdataDir, "cs2_video.txt"), []byte("original_video_cfg"), 0644); err != nil {
		t.Fatalf("write cs2_video.txt failed: %v", err)
	}

	origZip := filepath.Join(tempDir, "orig.zip")
	_, err := CreateLANPackage(PackageOptions{
		AccountID:       "777888",
		Name:            "FastList_Backup",
		IncludeUserdata: true,
		UserdataDir:     filepath.Join(tempDir, "730"),
		OutputPath:      origZip,
	})
	if err != nil {
		t.Fatalf("CreateLANPackage failed: %v", err)
	}

	// Tamper with payload content while keeping metadata.json intact.
	tamperedZip := filepath.Join(tempDir, "CS2Backup_Tampered.zip")
	r, err := zip.OpenReader(origZip)
	if err != nil {
		t.Fatalf("open orig zip failed: %v", err)
	}
	defer r.Close()

	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	for _, f := range r.File {
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatalf("create entry %s failed: %v", f.Name, err)
		}
		if strings.HasSuffix(f.Name, "cs2_video.txt") {
			_, _ = w.Write([]byte("tampered_non_metadata_content"))
		} else {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open entry %s failed: %v", f.Name, err)
			}
			_, _ = io.Copy(w, rc)
			rc.Close()
		}
	}
	zw.Close()
	if err := os.WriteFile(tamperedZip, buf.Bytes(), 0644); err != nil {
		t.Fatalf("write tampered zip failed: %v", err)
	}

	// Confirm full validation rejects the tampered payload.
	val, err := ValidatePackage(tamperedZip)
	if err != nil {
		t.Fatalf("ValidatePackage unexpected error: %v", err)
	}
	if val.AllValid {
		t.Fatalf("expected tampered zip to fail full validation")
	}

	s := NewServer()
	s.SetPort(0)
	s.SetPINEnabled(false)
	s.AddZIPBackup(tamperedZip)

	if err := s.Start(); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer s.Stop()

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/lan/backups", s.GetPort()))
	if err != nil {
		t.Fatalf("GET /api/lan/backups failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var data struct {
		Backups []SharedBackupItem `json:"backups"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		t.Fatalf("decode backups failed: %v", err)
	}
	if len(data.Backups) != 1 {
		t.Fatalf("expected 1 backup item, got %d", len(data.Backups))
	}
	item := data.Backups[0]
	if item.BackupName != "FastList_Backup" {
		t.Errorf("BackupName = %q; want FastList_Backup", item.BackupName)
	}
	if item.AccountID != "777888" {
		t.Errorf("AccountID = %q; want 777888", item.AccountID)
	}
	if !item.ContainsUserdata || item.ContainsCfg {
		t.Errorf("flags = (userdata:%v, cfg:%v); want (true, false)", item.ContainsUserdata, item.ContainsCfg)
	}
}

func TestStaticSPAServing(t *testing.T) {
	mockFS := fstest.MapFS{
		"index.html": &fstest.MapFile{
			Data: []byte("<!DOCTYPE html><html><body>CS2 App</body></html>"),
		},
		"assets/app.js": &fstest.MapFile{
			Data: []byte("console.log('CS2');"),
		},
	}

	s := NewServer()
	s.SetPort(0)
	s.SetAssets(mockFS)

	if err := s.Start(); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	defer s.Stop()

	port := s.GetPort()
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	// 1. Root / -> index.html
	resp, err := http.Get(baseURL + "/")
	if err != nil {
		t.Fatalf("GET / failed: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "CS2 App") {
		t.Errorf("expected index.html, got: %s", string(body))
	}

	// 2. Asset /assets/app.js
	respJs, err := http.Get(baseURL + "/assets/app.js")
	if err != nil {
		t.Fatalf("GET /assets/app.js failed: %v", err)
	}
	defer respJs.Body.Close()
	jsBody, _ := io.ReadAll(respJs.Body)
	if !strings.Contains(string(jsBody), "console.log('CS2')") {
		t.Errorf("expected js asset, got: %s", string(jsBody))
	}

	// 3. Unknown route /lan-sharing/unknown -> SPA fallback to index.html
	respFallback, err := http.Get(baseURL + "/lan-sharing/unknown")
	if err != nil {
		t.Fatalf("GET fallback failed: %v", err)
	}
	defer respFallback.Body.Close()
	fallbackBody, _ := io.ReadAll(respFallback.Body)
	if !strings.Contains(string(fallbackBody), "CS2 App") {
		t.Errorf("expected SPA fallback to index.html, got: %s", string(fallbackBody))
	}
}

func TestServer_SessionsBounded(t *testing.T) {
	s := NewServer()
	for i := 0; i < 250; i++ {
		_ = s.createSession()
	}

	s.mu.RLock()
	sessionsLen := len(s.sessions)
	s.mu.RUnlock()

	if sessionsLen > maxSessions {
		t.Fatalf("sessions exceeded maximum bound: %d > %d", sessionsLen, maxSessions)
	}
}

func TestServer_FailedAttemptsBounded(t *testing.T) {
	s := NewServer()
	for i := 0; i < 250; i++ {
		s.recordFailedAttempt(fmt.Sprintf("192.168.1.%d", i))
	}

	s.mu.RLock()
	failedLen := len(s.failedAttempts)
	s.mu.RUnlock()

	if failedLen > maxFailedAttemptIPs {
		t.Fatalf("failedAttempts exceeded maximum bound: %d > %d", failedLen, maxFailedAttemptIPs)
	}
}
