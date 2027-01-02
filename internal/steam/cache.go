package steam

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/store"
)

// CachedUser represents an entry in config/user_cache.json.
type CachedUser struct {
	Username  string `json:"username"`
	UpdatedAt string `json:"updated_at"`
	// Source 记录这个昵称是从哪来的，决定它在展示优先级里的位置：
	//   "xml"  —— Steam 社区接口给的，服务端真值，最优先；
	//   "none" —— 查过接口但对方没设置社区资料，短期内不必再查；
	//   其他   —— 本地来源或历史数据。
	Source string `json:"source,omitempty"`
}

// 昵称来源标记。
const (
	UsernameSourceXML  = "xml"
	UsernameSourceNone = "none"
)

// ConfigData represents data saved in config/config.json.
type ConfigData struct {
	SteamPath string                 `json:"steam_path"`
	Extra     map[string]interface{} `json:"-"`
}

// Account tag constraints persisted in config/user_tags.json.
const (
	MaxTagsPerAccount = 6
	MaxTagRunes       = 16
)

// NormalizeTags trims whitespace, truncates each tag to MaxTagRunes runes,
// deduplicates case-insensitively (preserving first-seen casing), and caps
// the list at MaxTagsPerAccount entries. Always returns a non-nil slice.
func NormalizeTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, raw := range tags {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		runes := []rune(trimmed)
		if len(runes) > MaxTagRunes {
			trimmed = strings.TrimSpace(string(runes[:MaxTagRunes]))
			if trimmed == "" {
				continue
			}
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
		if len(out) >= MaxTagsPerAccount {
			break
		}
	}
	return out
}

// CacheManager manages config/user_cache.json, config/user_notes.json,
// config/user_tags.json, and delegates config/config.json access to a shared ConfigStore.
type CacheManager struct {
	mu            sync.RWMutex
	configDir     string
	userCache     map[string]CachedUser
	userNotes     map[string]string
	userTags      map[string][]string
	userCachePath string
	userNotesPath string
	userTagsPath  string
	cfgStore      *store.ConfigStore
}

// NewCacheManager loads or creates cache files in the given config directory.
func NewCacheManager(configDir string) (*CacheManager, error) {
	return NewCacheManagerWithStore(configDir, nil)
}

// NewCacheManagerWithStore creates a CacheManager backed by a shared ConfigStore for config.json.
func NewCacheManagerWithStore(configDir string, cfgStore *store.ConfigStore) (*CacheManager, error) {
	if configDir == "" {
		configDir = "config"
	}
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create config dir %s: %w", configDir, err)
	}
	if cfgStore == nil {
		var err error
		cfgStore, err = store.NewConfigStore(configDir)
		if err != nil {
			return nil, err
		}
	}

	cm := &CacheManager{
		configDir:     configDir,
		userCache:     make(map[string]CachedUser),
		userNotes:     make(map[string]string),
		userTags:      make(map[string][]string),
		userCachePath: filepath.Join(configDir, "user_cache.json"),
		userNotesPath: filepath.Join(configDir, "user_notes.json"),
		userTagsPath:  filepath.Join(configDir, "user_tags.json"),
		cfgStore:      cfgStore,
	}

	_ = cm.loadUserCache()
	_ = cm.loadUserNotes()
	_ = cm.loadUserTags()

	return cm, nil
}

// ConfigStore returns the underlying shared ConfigStore managing config/config.json.
func (cm *CacheManager) ConfigStore() *store.ConfigStore {
	if cm == nil {
		return nil
	}
	return cm.cfgStore
}

func (cm *CacheManager) loadUserCache() error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	data, err := os.ReadFile(cm.userCachePath)
	if err != nil {
		return err
	}

	var m map[string]CachedUser
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}

	// 顺手清掉「昵称 == 账号 ID」的历史脏数据（旧版本留下的），
	// 让它们在下次扫描时走本地 localconfig 或网络重新取一次。
	dirty := false
	for id, u := range m {
		if strings.TrimSpace(u.Username) == id {
			delete(m, id)
			dirty = true
		}
	}
	cm.userCache = m
	if dirty {
		_ = cm.saveUserCacheLocked()
	}
	return nil
}

func (cm *CacheManager) saveUserCacheLocked() error {
	data, err := json.MarshalIndent(cm.userCache, "", "  ")
	if err != nil {
		return err
	}
	_, werr := atomicfile.Write(cm.userCachePath, data, atomicfile.Options{Mode: 0o644})
	return werr
}

func (cm *CacheManager) loadUserNotes() error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	data, err := os.ReadFile(cm.userNotesPath)
	if err != nil {
		return err
	}

	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	cm.userNotes = m
	return nil
}

func (cm *CacheManager) saveUserNotesLocked() error {
	data, err := json.MarshalIndent(cm.userNotes, "", "  ")
	if err != nil {
		return err
	}
	_, werr := atomicfile.Write(cm.userNotesPath, data, atomicfile.Options{Mode: 0o644})
	return werr
}

func (cm *CacheManager) loadUserTags() error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	data, err := os.ReadFile(cm.userTagsPath)
	if err != nil {
		return err
	}

	var m map[string][]string
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	cleaned := make(map[string][]string, len(m))
	for id, rawTags := range m {
		if strings.TrimSpace(id) == "" {
			continue
		}
		norm := NormalizeTags(rawTags)
		if len(norm) > 0 {
			cleaned[id] = norm
		}
	}
	cm.userTags = cleaned
	return nil
}

func (cm *CacheManager) saveUserTagsLocked() error {
	data, err := json.MarshalIndent(cm.userTags, "", "  ")
	if err != nil {
		return err
	}
	_, werr := atomicfile.Write(cm.userTagsPath, data, atomicfile.Options{Mode: 0o644})
	return werr
}

// GetUsername retrieves the cached persona name for an Account ID.
func (cm *CacheManager) GetUsername(accountID string) (string, bool) {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	u, ok := cm.userCache[accountID]
	if !ok || u.Username == "" {
		return "", false
	}
	// 历史版本曾把账号 ID 当成昵称写进缓存，这种值等于没有名字，
	// 不能让调用方拿它去显示（否则界面上就是一串数字）。
	if strings.TrimSpace(u.Username) == accountID {
		return "", false
	}
	return u.Username, true
}

// SetUsername saves or updates the cached persona name for an Account ID.
func (cm *CacheManager) SetUsername(accountID, username string) error {
	return cm.SetUsernameFrom(accountID, username, "")
}

// SetUsernameFrom 同 SetUsername，但记下来源（xml / none / 空）。
func (cm *CacheManager) SetUsernameFrom(accountID, username, source string) error {
	username = strings.TrimSpace(username)
	if accountID == "" {
		return nil
	}
	// 账号 ID 不是昵称。写进来只会让界面显示一串数字，且挡住后续的真实名字。
	if username == accountID {
		return nil
	}
	// 空昵称只在「明确查过、对方没设置」时才落盘，用来记一个「别再查了」的时间戳。
	if username == "" && source != UsernameSourceNone {
		return nil
	}

	cm.mu.Lock()
	defer cm.mu.Unlock()

	cm.userCache[accountID] = CachedUser{
		Username:  username,
		UpdatedAt: time.Now().Format("2006-01-02T15:04:05.000000"),
		Source:    source,
	}
	return cm.saveUserCacheLocked()
}

// GetUsernameEntry 返回完整缓存条目（带来源与时间戳）。
//
// 与 GetUsername 一样，把「昵称等于账号 ID」的历史脏数据视为不存在。
func (cm *CacheManager) GetUsernameEntry(accountID string) (CachedUser, bool) {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	u, ok := cm.userCache[accountID]
	if !ok {
		return CachedUser{}, false
	}
	if strings.TrimSpace(u.Username) == accountID {
		return CachedUser{}, false
	}
	return u, true
}

// GetNote retrieves the user note for an Account ID.
func (cm *CacheManager) GetNote(accountID string) string {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	return cm.userNotes[accountID]
}

// SetNote saves or updates the user note for an Account ID.
func (cm *CacheManager) SetNote(accountID, note string) error {
	if accountID == "" {
		return fmt.Errorf("accountID is empty")
	}

	cm.mu.Lock()
	defer cm.mu.Unlock()

	if note == "" {
		delete(cm.userNotes, accountID)
	} else {
		cm.userNotes[accountID] = note
	}

	return cm.saveUserNotesLocked()
}

// GetTags retrieves the custom tags for an Account ID. Always returns a non-nil copy.
func (cm *CacheManager) GetTags(accountID string) []string {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	src := cm.userTags[accountID]
	if len(src) == 0 {
		return []string{}
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

// SetTags normalizes and persists custom tags for an Account ID in config/user_tags.json
// without touching config/user_notes.json. Returns the normalized tags persisted.
func (cm *CacheManager) SetTags(accountID string, tags []string) ([]string, error) {
	if strings.TrimSpace(accountID) == "" {
		return nil, fmt.Errorf("accountID is empty")
	}

	normalized := NormalizeTags(tags)

	cm.mu.Lock()
	defer cm.mu.Unlock()

	if len(normalized) == 0 {
		delete(cm.userTags, accountID)
	} else {
		stored := make([]string, len(normalized))
		copy(stored, normalized)
		cm.userTags[accountID] = stored
	}

	if err := cm.saveUserTagsLocked(); err != nil {
		return nil, err
	}
	return normalized, nil
}

// GetSavedSteamPath reads steam_path from config/config.json.
func (cm *CacheManager) GetSavedSteamPath() string {
	return cm.cfgStore.GetSteamPath()
}

// SaveSteamPath writes steam_path to config/config.json, preserving all other existing fields.
func (cm *CacheManager) SaveSteamPath(steamPath string) error {
	return cm.cfgStore.SetSteamPath(steamPath)
}

// GetSavedCS2Path reads cs2_path from config/config.json.
//
// 这是用户手动指定的 CS2 配置目录（game/csgo/cfg）。留空表示交给自动探测，
// 适用于一台机器上装了不止一份 CS2、或游戏装在非 Steam 默认库的情况。
func (cm *CacheManager) GetSavedCS2Path() string {
	return cm.cfgStore.GetCS2Path()
}

// SaveCS2Path writes cs2_path to config/config.json, preserving all other existing fields.
// 传空串等于恢复自动探测。
func (cm *CacheManager) SaveCS2Path(cs2Path string) error {
	return cm.cfgStore.SetCS2Path(cs2Path)
}

// GetSavedBackupPath reads backup_path from config/config.json.
func (cm *CacheManager) GetSavedBackupPath() string {
	return cm.cfgStore.GetBackupPath()
}

// GetBackupRetention 读取「每个账号保留多少个历史版本」。
// 未配置时返回 nil，由调用方决定默认值（备份包用 10）；
// 显式配置为 0 时返回指向 0 的指针，以区分「从未设置」与「用户关闭自动清理」。
func (cm *CacheManager) GetBackupRetention() *int {
	return cm.cfgStore.GetBackupRetention()
}

// SaveBackupRetention 持久化历史版本保留上限。
func (cm *CacheManager) SaveBackupRetention(n int) error {
	return cm.cfgStore.SetBackupRetention(n)
}

// SaveBackupPath writes backup_path to config/config.json, preserving all other existing fields.
func (cm *CacheManager) SaveBackupPath(backupPath string) error {
	return cm.cfgStore.SetBackupPath(backupPath)
}
