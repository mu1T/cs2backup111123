package steam

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"cs2backup/internal/atomicfile"
)

// Steam Cloud Status states reported by DetectSteamCloudStatus.
const (
	SteamCloudStateActive     = "active"
	SteamCloudStateDisabled   = "disabled"
	SteamCloudStateNotTracked = "not_tracked"
)

// SteamCloudStatus describes the read-only Steam Cloud tracking state for an account's CS2 (AppID 730) configs.
type SteamCloudStatus struct {
	State             string   `json:"state"`
	CloudTracked      bool     `json:"cloud_tracked"`
	CloudEnabled      bool     `json:"cloud_enabled"`
	CloudFlagPresent  bool     `json:"cloud_flag_present"`
	RemoteCacheExists bool     `json:"remote_cache_exists"`
	TrackedFileCount  int      `json:"tracked_file_count"`
	TrackedFiles      []string `json:"tracked_files"`
	HasSyncRecord     bool     `json:"has_sync_record"`
	Summary           string   `json:"summary"`
	Guidance          string   `json:"guidance"`
}

type remoteCacheSummary struct {
	trackedFiles  []string
	hasSyncRecord bool
}

func stripOptionalBOM(r io.Reader) io.Reader {
	br := bufio.NewReaderSize(r, 8192)
	if bom, err := br.Peek(3); err == nil && len(bom) == 3 && bom[0] == 0xEF && bom[1] == 0xBB && bom[2] == 0xBF {
		_, _ = br.Discard(3)
	}
	return br
}

// parseRemoteCache inspects a remotecache.vdf stream read-only and extracts tracked CS2 .vcfg entries
// and whether a sync record (ChangeNumber > 0 or remotetime/time > 0) is present.
func parseRemoteCache(r io.Reader) (remoteCacheSummary, error) {
	out := remoteCacheSummary{
		trackedFiles: []string{},
	}
	if r == nil {
		return out, nil
	}

	tok := newVDFTokenizer(stripOptionalBOM(r))
	seen := make(map[string]bool)

	for {
		t, err := tok.nextToken()
		if err != nil {
			return out, err
		}
		if t.typ == tokenEOF {
			break
		}
		if t.typ != tokenString {
			continue
		}

		key := strings.TrimSpace(t.val)
		next, err := tok.nextToken()
		if err != nil {
			return out, err
		}
		if next.typ == tokenEOF {
			break
		}
		if next.typ != tokenOpenBrace {
			continue
		}

		if key != "730" {
			skipSection(tok)
			continue
		}

		// Parse inside "730" { ... }
		for {
			et, err := tok.nextToken()
			if err != nil || et.typ == tokenEOF || et.typ == tokenCloseBrace {
				break
			}
			if et.typ != tokenString {
				continue
			}

			entryKey := strings.TrimSpace(et.val)
			entryNext, err := tok.nextToken()
			if err != nil || entryNext.typ == tokenEOF {
				break
			}

			if entryNext.typ == tokenString {
				if strings.EqualFold(entryKey, "ChangeNumber") {
					if n, convErr := strconv.ParseInt(strings.TrimSpace(entryNext.val), 10, 64); convErr == nil && n > 0 {
						out.hasSyncRecord = true
					}
				}
				continue
			}

			if entryNext.typ == tokenOpenBrace {
				persistState := ""
				entryHasSync := false
				for {
					ft, err := tok.nextToken()
					if err != nil || ft.typ == tokenEOF || ft.typ == tokenCloseBrace {
						break
					}
					if ft.typ != tokenString {
						continue
					}
					fk := strings.TrimSpace(ft.val)
					fv, err := tok.nextToken()
					if err != nil || fv.typ == tokenEOF {
						break
					}
					if fv.typ == tokenOpenBrace {
						skipSection(tok)
						continue
					}
					if fv.typ == tokenString {
						val := strings.TrimSpace(fv.val)
						switch strings.ToLower(fk) {
						case "persiststate":
							persistState = val
						case "remotetime", "time", "localtime":
							if ts, convErr := strconv.ParseInt(val, 10, 64); convErr == nil && ts > 0 {
								entryHasSync = true
							}
						}
					}
				}

				normPath := strings.ReplaceAll(entryKey, "\\", "/")
				for strings.HasPrefix(normPath, "./") {
					normPath = strings.TrimPrefix(normPath, "./")
				}
				normPath = strings.TrimPrefix(normPath, "/")
				lower := strings.ToLower(normPath)
				// persiststate "1" (forgotten) or "2" (deleted) means no longer actively tracked.
				if strings.HasSuffix(lower, ".vcfg") && persistState != "1" && persistState != "2" {
					if !seen[lower] {
						seen[lower] = true
						out.trackedFiles = append(out.trackedFiles, normPath)
					}
					if entryHasSync {
						out.hasSyncRecord = true
					}
				}
			}
		}
	}

	sort.Strings(out.trackedFiles)
	return out, nil
}

func parseVDFBoolFlag(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true":
		return true, true
	case "0", "false":
		return false, true
	default:
		return false, false
	}
}

func isInsideApp730Cloud(stack []string) bool {
	if len(stack) < 2 {
		return false
	}
	return stack[len(stack)-1] == "cloud" && isInsideApp730(stack[:len(stack)-1])
}

// ParseApp730CloudEnabled inspects localconfig.vdf read-only for CS2 (AppID 730) cloud toggle flags:
//   - Apps -> 730 -> CloudEnabled / cloud_enabled
//   - Apps -> 730 -> cloud -> enabled
func ParseApp730CloudEnabled(r io.Reader) (enabled bool, found bool, err error) {
	if r == nil {
		return false, false, nil
	}

	tok := newVDFTokenizer(stripOptionalBOM(r))
	var stack []string
	directFound := false
	directVal := false
	nestedFound := false
	nestedVal := false

	for {
		t, err := tok.nextToken()
		if err != nil {
			return false, false, err
		}
		if t.typ == tokenEOF {
			break
		}
		if t.typ == tokenCloseBrace {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if t.typ != tokenString {
			continue
		}

		key := t.val
		next, err := tok.nextToken()
		if err != nil {
			return false, false, err
		}
		if next.typ == tokenEOF {
			break
		}
		if next.typ == tokenOpenBrace {
			stack = append(stack, strings.ToLower(strings.TrimSpace(key)))
			continue
		}
		if next.typ == tokenCloseBrace {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if next.typ == tokenString {
			lowerKey := strings.ToLower(strings.TrimSpace(key))
			if isInsideApp730(stack) && (lowerKey == "cloudenabled" || lowerKey == "cloud_enabled") {
				if v, ok := parseVDFBoolFlag(next.val); ok {
					directFound = true
					directVal = v
				}
			} else if isInsideApp730Cloud(stack) && lowerKey == "enabled" {
				if v, ok := parseVDFBoolFlag(next.val); ok {
					nestedFound = true
					nestedVal = v
				}
			}
		}
	}

	if nestedFound {
		return nestedVal, true, nil
	}
	if directFound {
		return directVal, true, nil
	}
	return false, false, nil
}

// DetectSteamCloudStatus performs a strictly read-only inspection of userdata/<accountID>/730/remotecache.vdf
// and userdata/<accountID>/config/localconfig.vdf to determine Steam Cloud tracking state for CS2.
// Never creates, opens for writing, or modifies either file.
func DetectSteamCloudStatus(steamPath, accountID string) *SteamCloudStatus {
	status := &SteamCloudStatus{
		State:        SteamCloudStateNotTracked,
		TrackedFiles: []string{},
		Summary:      "未检测到 Steam 云同步记录",
		Guidance:     "当前账号暂未发现由 Steam 云端托管的 CS2 配置文件。",
	}

	cleanSteam := strings.TrimSpace(steamPath)
	cleanID := strings.TrimSpace(accountID)
	if cleanSteam == "" || cleanID == "" || cleanID == "game_cfg" {
		return status
	}

	userdataRoot := filepath.Join(cleanSteam, "userdata")
	accountDir, _, err := atomicfile.ResolveSingleChild(userdataRoot, cleanID)
	if err != nil {
		return status
	}

	// 1. Strictly read-only inspection of remotecache.vdf
	remoteCachePath := filepath.Join(accountDir, "730", "remotecache.vdf")
	if rf, err := os.Open(remoteCachePath); err == nil {
		status.RemoteCacheExists = true
		summary, parseErr := parseRemoteCache(rf)
		_ = rf.Close()
		if parseErr == nil {
			status.TrackedFiles = summary.trackedFiles
			status.TrackedFileCount = len(summary.trackedFiles)
			status.HasSyncRecord = summary.hasSyncRecord
		}
	}

	// 2. Strictly read-only inspection of localconfig.vdf AppID 730 cloud flag
	localConfigPath := filepath.Join(accountDir, "config", "localconfig.vdf")
	cloudFlagVal := false
	cloudFlagFound := false
	if lf, err := os.Open(localConfigPath); err == nil {
		val, found, parseErr := ParseApp730CloudEnabled(lf)
		_ = lf.Close()
		if parseErr == nil && found {
			cloudFlagFound = true
			cloudFlagVal = val
		}
	}
	status.CloudFlagPresent = cloudFlagFound

	// 3. Derive unified status, natural Chinese summary, and conflict-handling guidance
	if cloudFlagFound && !cloudFlagVal {
		status.State = SteamCloudStateDisabled
		status.CloudEnabled = false
		status.CloudTracked = false
		status.Summary = "已在 Steam 中关闭 CS2 云同步"
		status.Guidance = "本地还原的配置不会触发 Steam 云同步冲突。"
		return status
	}

	if status.TrackedFileCount > 0 {
		status.State = SteamCloudStateActive
		status.CloudEnabled = true
		status.CloudTracked = true
		status.Summary = fmt.Sprintf("已开启 Steam 云同步，正在同步 %d 个 CS2 配置文件", status.TrackedFileCount)
		status.Guidance = "还原配置后首次启动 CS2 如弹出 Steam 云冲突提示，请选择「上传本地文件」，避免云端旧配置覆盖本地设置。"
		return status
	}

	if cloudFlagFound && cloudFlagVal {
		status.State = SteamCloudStateNotTracked
		status.CloudEnabled = true
		status.CloudTracked = false
		status.Summary = "Steam 已开启 CS2 云同步，暂未检测到本地云同步记录"
		status.Guidance = "若后续启动 CS2 弹出 Steam 云冲突提示，请选择「上传本地文件」。"
		return status
	}

	return status
}

// GetSteamCloudStatus returns the read-only Steam Cloud Status for an account ID.
func (s *Service) GetSteamCloudStatus(accountID string) *SteamCloudStatus {
	return DetectSteamCloudStatus(s.GetSteamPath(), accountID)
}
