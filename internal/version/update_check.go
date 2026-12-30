package version

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultGitHubReleasesAPI  = "https://api.github.com/repos/mu1T/cs2backup111123/releases/latest"
	AllowedReleaseURLPrefix   = "https://github.com/mu1T/cs2backup111123/"
	DefaultFallbackReleaseURL = "https://github.com/mu1T/cs2backup111123/releases"
	maxReleaseNotesRunes      = 500
)

// UpdateCheckResult describes the outcome of a lightweight GitHub release check.
// It only notifies and links to the official release page; it never downloads or replaces executables.
type UpdateCheckResult struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	HasUpdate      bool   `json:"has_update"`
	ReleaseURL     string `json:"release_url"`
	ReleaseName    string `json:"release_name"`
	PublishedAt    string `json:"published_at"`
	NotesSummary   string `json:"notes_summary"`
}

// ParseSemver extracts major, minor, patch and optional prerelease tag from strings like "v2.4.0" or "2.3.1-beta.1".
func ParseSemver(raw string) (major, minor, patch int, prerelease string, ok bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return 0, 0, 0, "", false
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		prerelease = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, 0, "", false
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	pat := 0
	var err3 error
	if len(parts) == 3 {
		pat, err3 = strconv.Atoi(parts[2])
	}
	if err1 != nil || err2 != nil || err3 != nil || maj < 0 || min < 0 || pat < 0 {
		return 0, 0, 0, "", false
	}
	return maj, min, pat, prerelease, true
}

// CompareSemver returns -1 if a < b, 0 if equal, 1 if a > b.
// Returns 0 if either version is non-semver (e.g., "dev").
func CompareSemver(a, b string) int {
	aMaj, aMin, aPat, aPre, aOk := ParseSemver(a)
	bMaj, bMin, bPat, bPre, bOk := ParseSemver(b)
	if !aOk || !bOk {
		return 0
	}
	if aMaj != bMaj {
		if aMaj < bMaj {
			return -1
		}
		return 1
	}
	if aMin != bMin {
		if aMin < bMin {
			return -1
		}
		return 1
	}
	if aPat != bPat {
		if aPat < bPat {
			return -1
		}
		return 1
	}
	// Release > prerelease of same core version
	if aPre == "" && bPre != "" {
		return 1
	}
	if aPre != "" && bPre == "" {
		return -1
	}
	if aPre < bPre {
		return -1
	}
	if aPre > bPre {
		return 1
	}
	return 0
}

// IsAllowedReleaseURL verifies that an external release URL points strictly to this repository on GitHub.
func IsAllowedReleaseURL(rawURL string) bool {
	return strings.HasPrefix(strings.TrimSpace(rawURL), AllowedReleaseURLPrefix)
}

func truncateRunes(s string, max int) string {
	cleaned := strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	runes := []rune(cleaned)
	if len(runes) <= max {
		return cleaned
	}
	return strings.TrimSpace(string(runes[:max])) + "…"
}

type githubLatestReleasePayload struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Body        string `json:"body"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
}

// CheckLatestRelease queries the GitHub Releases API (or a test server URL) with a short timeout.
func CheckLatestRelease(ctx context.Context, client *http.Client, apiURL, currentVersion string) (*UpdateCheckResult, error) {
	if strings.TrimSpace(apiURL) == "" {
		apiURL = DefaultGitHubReleasesAPI
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("构造版本检查请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", fmt.Sprintf("cs2backup/%s", strings.TrimSpace(currentVersion)))

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接 GitHub 检查更新，请检查网络: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return &UpdateCheckResult{
			CurrentVersion: currentVersion,
			LatestVersion:  currentVersion,
			HasUpdate:      false,
			ReleaseURL:     DefaultFallbackReleaseURL,
			NotesSummary:   "仓库暂未公开发布正式版本",
		}, nil
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("GitHub API 请求频率受限（HTTP %d），请稍后再试或直接访问 Releases 页面", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("检查更新失败（GitHub 返回 HTTP %d）", resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, 512*1024)
	var payload githubLatestReleasePayload
	if err := json.NewDecoder(limited).Decode(&payload); err != nil {
		return nil, fmt.Errorf("解析 GitHub 发布信息失败: %w", err)
	}

	latest := strings.TrimSpace(payload.TagName)
	releaseURL := strings.TrimSpace(payload.HTMLURL)
	if !IsAllowedReleaseURL(releaseURL) {
		releaseURL = DefaultFallbackReleaseURL
	}

	hasUpdate := false
	if latest != "" && !payload.Draft {
		if _, _, _, _, curOk := ParseSemver(currentVersion); curOk {
			hasUpdate = CompareSemver(currentVersion, latest) < 0
		}
	}

	return &UpdateCheckResult{
		CurrentVersion: currentVersion,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		ReleaseURL:     releaseURL,
		ReleaseName:    strings.TrimSpace(payload.Name),
		PublishedAt:    strings.TrimSpace(payload.PublishedAt),
		NotesSummary:   truncateRunes(payload.Body, maxReleaseNotesRunes),
	}, nil
}
