package crosshair

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/vcfg"
)

const (
	// AutoexecFileName 是游戏启动时唯一会自动执行的那份配置。
	AutoexecFileName = "autoexec.cfg"
	// ExportFileName 是导出给用户的独立准星配置文件名。
	ExportFileName = "crosshair.cfg"

	// 生效来源常量，与 internal/vcfg 保持一致。
	SourceDefault        = vcfg.SourceDefault
	SourceMachineConvars = vcfg.SourceMachineConvars
	SourceUserConvars    = vcfg.SourceUserConvars
	SourceAutoexec       = vcfg.SourceAutoexec
)

// ErrCFGDirUnset 表示还没配置 CS2 游戏 cfg 目录。
var ErrCFGDirUnset = errors.New("尚未定位到 CS2 游戏 cfg 目录，请先在路径设置里指定 Steam 安装目录")

// Service 负责 game/csgo/cfg 下的准星读写。
//
// 刻意只操作这一个目录：userdata/<id>/730/local/cfg 下放的是游戏自己读写的
// .vcfg，不会被 exec，写进去等于没设置。
type Service struct {
	cfgDir string
}

// NewService 用 CS2 游戏 cfg 目录构造服务。
func NewService(cfgDir string) *Service {
	return &Service{cfgDir: strings.TrimSpace(cfgDir)}
}

// CFGDir 返回当前使用的 cfg 目录。
func (s *Service) CFGDir() string { return s.cfgDir }

// AutoexecPath 返回 autoexec.cfg 的绝对路径。
func (s *Service) AutoexecPath() string {
	if s.cfgDir == "" {
		return ""
	}
	return filepath.Join(s.cfgDir, AutoexecFileName)
}

// ExportPath 返回 crosshair.cfg 的绝对路径。
func (s *Service) ExportPath() string {
	if s.cfgDir == "" {
		return ""
	}
	return filepath.Join(s.cfgDir, ExportFileName)
}

// State 是准星配置的四层聚合读取结果。
type State struct {
	// Path 是 autoexec.cfg 的绝对路径。
	Path string `json:"path"`
	// Exists 表示 autoexec.cfg 是否已存在。
	Exists bool `json:"exists"`
	// Parsed 是解析出的准星现状。
	Parsed ParsedCFG `json:"parsed"`
	// ShareCode 是当前设置编码出的分享码，便于前端展示。
	ShareCode string `json:"share_code"`
	// Source 是整体最高优先级生效来源："autoexec" | "user_convars" | "machine_convars" | "default"。
	Source string `json:"source"`
	// Sources 记录每个准星 convar 键的生效来源。
	Sources map[string]string `json:"sources"`
	// FromAutoexec 表示是否有任意准星键来自 autoexec.cfg。
	FromAutoexec bool `json:"from_autoexec"`
	// AutoexecFoundKeys 记录在 autoexec.cfg 中实际命中的准星键。
	AutoexecFoundKeys []string `json:"autoexec_found_keys"`
}

// Load 仅读取 autoexec.cfg 并解析准星现状（保留无 Account ID 时的兼容行为）。
//
// 文件不存在不算错误：用户第一次用这个功能时本来就没有 autoexec.cfg，
// 此时返回默认值并标记 Exists=false，让前端提示清楚。
func (s *Service) Load() (*State, error) {
	return s.LoadEffective("", "")
}

// LoadEffective 按四层只读优先级读取准星配置：
//
//	default < cs2_machine_convars.vcfg < cs2_user_convars_0_slot0.vcfg < autoexec.cfg
//
// 当 accountID 为空或为 "game_cfg" 时，跳过 .vcfg 层，保持仅读 autoexec.cfg 的兼容行为。
func (s *Service) LoadEffective(steamPath, accountID string) (*State, error) {
	steamPath = strings.TrimSpace(steamPath)
	accountID = strings.TrimSpace(accountID)
	hasAccount := steamPath != "" && accountID != "" && accountID != "game_cfg"

	if s.cfgDir == "" && !hasAccount {
		return nil, ErrCFGDirUnset
	}

	localCFGDir := ""
	if accountID != "" && accountID != "game_cfg" {
		userdataRoot := "userdata"
		if steamPath != "" {
			userdataRoot = filepath.Join(steamPath, "userdata")
		}
		accountDir, _, err := atomicfile.ResolveSingleChild(userdataRoot, accountID)
		if err != nil {
			return nil, fmt.Errorf("账号 ID 非法: %w", err)
		}
		if hasAccount {
			localCFGDir = filepath.Join(accountDir, "730", "local", "cfg")
		}
	}

	profile, err := vcfg.ResolveProfile(vcfg.ResolveOptions{
		LocalCFGDir:     localCFGDir,
		GameCFGDir:      s.cfgDir,
		IncludeGameCFG:  s.cfgDir != "",
		IncludeDefaults: false,
	})
	if err != nil {
		return nil, fmt.Errorf("读取准星配置失败: %w", err)
	}

	ch := Default()
	convars := ch.Convars()
	foundKeys := make([]string, 0, len(convars))
	missingKeys := make([]string, 0, len(convars))
	autoexecFoundKeys := make([]string, 0, len(convars))
	sources := make(map[string]string, len(convars))

	highestRank := 0
	highestSource := SourceDefault

	for _, c := range convars {
		entry, ok := profile.Convars[c.Key]
		if !ok {
			sources[c.Key] = SourceDefault
			missingKeys = append(missingKeys, c.Key)
			continue
		}
		if !applyConvar(&ch, c.Key, entry.Value) {
			sources[c.Key] = SourceDefault
			missingKeys = append(missingKeys, c.Key)
			continue
		}

		src := normalizeCrosshairSource(entry.Source)
		sources[c.Key] = src
		foundKeys = append(foundKeys, c.Key)
		if src == SourceAutoexec {
			autoexecFoundKeys = append(autoexecFoundKeys, c.Key)
		}
		if rank := sourceRank(src); rank > highestRank {
			highestRank = rank
			highestSource = src
		}
	}

	ch.Normalize()

	parsed := ParsedCFG{
		Crosshair:   ch,
		FoundKeys:   foundKeys,
		MissingKeys: missingKeys,
	}
	if toggleEntry, ok := profile.Convars[DisplayToggleKey]; ok {
		parsed.DisplayToggle = toggleEntry.Value
		parsed.DisplayTogglePresent = true
	}

	return &State{
		Path:              s.AutoexecPath(),
		Exists:            profile.AutoexecExists,
		Parsed:            parsed,
		ShareCode:         Encode(ch),
		Source:            highestSource,
		Sources:           sources,
		FromAutoexec:      len(autoexecFoundKeys) > 0,
		AutoexecFoundKeys: autoexecFoundKeys,
	}, nil
}

func normalizeCrosshairSource(src string) string {
	switch src {
	case vcfg.SourceAutoexec, vcfg.SourceLaunchExec, vcfg.SourceLaunchConvar:
		return SourceAutoexec
	case vcfg.SourceUserConvars:
		return SourceUserConvars
	case vcfg.SourceMachineConvars:
		return SourceMachineConvars
	default:
		return SourceDefault
	}
}

func sourceRank(src string) int {
	switch src {
	case SourceAutoexec:
		return 3
	case SourceUserConvars:
		return 2
	case SourceMachineConvars:
		return 1
	default:
		return 0
	}
}

// SaveOptions 控制写入行为。
type SaveOptions struct {
	// Backup 为 true 时先备份原文件。
	Backup bool
}

// SaveResult 是写入结果。
type SaveResult struct {
	// Path 是写入的 autoexec.cfg 路径。
	Path string `json:"path"`
	// Report 描述具体改了哪些键。
	Report WriteReport `json:"report"`
	// BackupPath 是备份文件路径，未备份时为空。
	BackupPath string `json:"backup_path"`
	// ShareCode 是写入设置对应的分享码。
	ShareCode string `json:"share_code"`
	// Created 表示 autoexec.cfg 是本次新建的。
	Created bool `json:"created"`
}

// Save 把准星写进 autoexec.cfg。
func (s *Service) Save(ch Crosshair, opts SaveOptions) (*SaveResult, error) {
	if s.cfgDir == "" {
		return nil, ErrCFGDirUnset
	}
	if err := os.MkdirAll(s.cfgDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建 cfg 目录失败: %w", err)
	}

	path := s.AutoexecPath()
	original, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取 %s 失败: %w", AutoexecFileName, err)
	}
	exists := err == nil

	shareCode := Encode(ch)
	updated, report := ApplyToCFG(string(original), ch, shareCode)

	res := &SaveResult{
		Path:      path,
		Report:    report,
		ShareCode: shareCode,
		Created:   !exists,
	}

	writeRes, werr := atomicfile.Write(path, []byte(updated), atomicfile.Options{Backup: opts.Backup})
	if werr != nil {
		return nil, werr
	}
	res.BackupPath = writeRes.BackupPath
	return res, nil
}

// ExportCFG 写出独立的 crosshair.cfg，返回文件路径。
func (s *Service) ExportCFG(ch Crosshair, generatedAt string) (string, error) {
	if s.cfgDir == "" {
		return "", ErrCFGDirUnset
	}
	path := s.ExportPath()
	content := RenderCFG(ch, Encode(ch), generatedAt)
	if _, err := atomicfile.Write(path, []byte(content), atomicfile.Options{}); err != nil {
		return "", err
	}
	return path, nil
}

