package version

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v2.3.0", "v2.4.0", -1},
		{"2.4.0", "v2.4.0", 0},
		{"v2.5.0", "v2.4.9", 1},
		{"v2.4.0-rc1", "v2.4.0", -1},
		{"dev", "v2.4.0", 0},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckLatestRelease_DetectsUpdateAndValidatesURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"tag_name":     "v2.5.0",
			"name":         "CS2 Config Backup v2.5.0",
			"html_url":     "https://github.com/mu1T/cs2backup111123/releases/tag/v2.5.0",
			"published_at": "2026-12-30T10:00:00Z",
			"body":         "新增一键修复与配置名片导出",
		})
	}))
	defer srv.Close()

	res, err := CheckLatestRelease(context.Background(), srv.Client(), srv.URL, "v2.3.0")
	if err != nil {
		t.Fatalf("CheckLatestRelease failed: %v", err)
	}
	if !res.HasUpdate || res.LatestVersion != "v2.5.0" {
		t.Fatalf("expected HasUpdate=true, LatestVersion=v2.5.0, got %+v", res)
	}
	if res.ReleaseURL != "https://github.com/mu1T/cs2backup111123/releases/tag/v2.5.0" {
		t.Fatalf("unexpected release url: %q", res.ReleaseURL)
	}

	// Same version reports HasUpdate=false
	resSame, err := CheckLatestRelease(context.Background(), srv.Client(), srv.URL, "v2.5.0")
	if err != nil {
		t.Fatalf("CheckLatestRelease same version failed: %v", err)
	}
	if resSame.HasUpdate {
		t.Fatalf("expected HasUpdate=false for same version")
	}

	// Untrusted redirect URL gets clamped to DefaultFallbackReleaseURL
	evilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"tag_name": "v9.9.9",
			"html_url": "https://evil.example.com/fake.exe",
		})
	}))
	defer evilSrv.Close()

	resEvil, err := CheckLatestRelease(context.Background(), evilSrv.Client(), evilSrv.URL, "v2.3.0")
	if err != nil {
		t.Fatalf("evilSrv check failed: %v", err)
	}
	if resEvil.ReleaseURL != DefaultFallbackReleaseURL {
		t.Fatalf("expected untrusted URL clamped to %q, got %q", DefaultFallbackReleaseURL, resEvil.ReleaseURL)
	}
}
