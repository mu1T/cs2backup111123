package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"cs2backup/internal/logger"
	"cs2backup/internal/viewmodel"
)

// ErrViewmodelCFGDirUnset 在无法定位 CS2 game/csgo/cfg 目录时返回。
var ErrViewmodelCFGDirUnset = errors.New("未定位到 CS2 配置目录（game/csgo/cfg），请先在路径设置中指定 Steam 或 CS2 目录")

func (s *AppService) viewmodelCFGDir() (string, error) {
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(cfgDir) == "" {
		return "", ErrViewmodelCFGDirUnset
	}
	return cfgDir, nil
}

// LoadViewmodel 聚合读取指定账号的持枪视角配置（default < machine_convars < user_convars < autoexec.cfg）。
func (s *AppService) LoadViewmodel(accountID string) (*viewmodel.LoadResult, error) {
	steamPath := s.GetSteamPath()
	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		cfgDir = ""
	}
	res, err := viewmodel.LoadEffective(steamPath, cfgDir, accountID)
	if err != nil {
		s.LogError(fmt.Sprintf("读取持枪视角设置失败: %v", err))
		return nil, err
	}
	return res, nil
}

// SaveViewmodelToAutoexec 将持枪视角受管区块写入 <cs2Path>/game/csgo/cfg/autoexec.cfg。
func (s *AppService) SaveViewmodelToAutoexec(vm viewmodel.Viewmodel) (*viewmodel.WriteReport, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	cfgDir, err := s.viewmodelCFGDir()
	if err != nil {
		return nil, err
	}

	autoexecPath := filepath.Join(cfgDir, "autoexec.cfg")
	s.LogInfo("正在把持枪视角设置写入 autoexec.cfg...")
	report, err := viewmodel.WriteAutoexecFile(autoexecPath, vm)
	if err != nil {
		s.LogError(fmt.Sprintf("写入持枪视角设置失败: %v", err))
		return nil, err
	}

	s.LogSuccessDetail(
		"viewmodel",
		autoexecPath,
		fmt.Sprintf(
			"已更新 autoexec.cfg 持枪视角区块：替换 %d 项，追加 %d 项，归档注释 %d 项",
			len(report.ReplacedKeys), len(report.AppendedKeys), len(report.CommentedKeys),
		),
		report.Changes,
	)
	return report, nil
}

// ExportViewmodelCFG 导出独立的 viewmodel.cfg 并返回最终路径。
// 若 targetPath 为空，默认导出至 <cs2Path>/game/csgo/cfg/viewmodel.cfg。
func (s *AppService) ExportViewmodelCFG(vm viewmodel.Viewmodel, targetPath string) (string, error) {
	path := strings.TrimSpace(targetPath)
	if path == "" {
		cfgDir, err := s.viewmodelCFGDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(cfgDir, "viewmodel.cfg")
	}

	if err := viewmodel.ExportStandaloneFile(path, vm); err != nil {
		s.LogError(fmt.Sprintf("导出 viewmodel.cfg 失败: %v", err))
		return "", err
	}

	s.LogSuccessDetail("viewmodel", path, fmt.Sprintf("已导出持枪视角配置: %s", path), []logger.LogChange{
		{Kind: "file", Action: "add", Key: path, Note: "导出独立 viewmodel.cfg"},
	})
	return path, nil
}

// ListViewmodelPresets 返回未隐藏的内置预设与全部用户自定义预设。
func (s *AppService) ListViewmodelPresets() ([]viewmodel.Preset, error) {
	s.mu.RLock()
	store := s.viewmodelPresets
	s.mu.RUnlock()
	if store == nil {
		return viewmodel.BuiltinPresets(), nil
	}
	return store.List()
}

// SaveViewmodelPreset 保存用户自定义持枪视角预设。
func (s *AppService) SaveViewmodelPreset(name string, vm viewmodel.Viewmodel, note string) (*viewmodel.Preset, error) {
	s.mu.RLock()
	store := s.viewmodelPresets
	s.mu.RUnlock()
	if store == nil {
		return nil, fmt.Errorf("持枪视角预设存储未初始化")
	}
	preset, err := store.SaveUserPreset(name, vm, note)
	if err != nil {
		s.LogError(fmt.Sprintf("保存持枪视角预设失败: %v", err))
		return nil, err
	}
	s.LogSuccess(fmt.Sprintf("已保存持枪视角预设「%s」", preset.Name))
	return preset, nil
}

// DeleteViewmodelPreset 删除用户自定义持枪视角预设。
func (s *AppService) DeleteViewmodelPreset(id string) error {
	s.mu.RLock()
	store := s.viewmodelPresets
	s.mu.RUnlock()
	if store == nil {
		return fmt.Errorf("持枪视角预设存储未初始化")
	}
	if err := store.DeleteUserPreset(id); err != nil {
		s.LogError(fmt.Sprintf("删除持枪视角预设失败: %v", err))
		return err
	}
	s.LogSuccess("已删除持枪视角预设")
	return nil
}

// HideBuiltinViewmodelPreset 隐藏指定的内置持枪视角预设。
func (s *AppService) HideBuiltinViewmodelPreset(id string) error {
	s.mu.RLock()
	store := s.viewmodelPresets
	s.mu.RUnlock()
	if store == nil {
		return fmt.Errorf("持枪视角预设存储未初始化")
	}
	if err := store.HideBuiltinPreset(id); err != nil {
		s.LogError(fmt.Sprintf("隐藏内置持枪视角预设失败: %v", err))
		return err
	}
	s.LogInfo("已隐藏内置持枪视角预设")
	return nil
}

// RestoreBuiltinViewmodelPresets 恢复全部被隐藏的内置持枪视角预设。
func (s *AppService) RestoreBuiltinViewmodelPresets() error {
	s.mu.RLock()
	store := s.viewmodelPresets
	s.mu.RUnlock()
	if store == nil {
		return fmt.Errorf("持枪视角预设存储未初始化")
	}
	if err := store.RestoreBuiltinPresets(); err != nil {
		s.LogError(fmt.Sprintf("恢复内置持枪视角预设失败: %v", err))
		return err
	}
	s.LogSuccess("已恢复全部内置持枪视角预设")
	return nil
}

// ListHiddenBuiltinViewmodelPresets 返回当前被隐藏的内置持枪视角预设列表。
func (s *AppService) ListHiddenBuiltinViewmodelPresets() ([]viewmodel.Preset, error) {
	s.mu.RLock()
	store := s.viewmodelPresets
	s.mu.RUnlock()
	if store == nil {
		return []viewmodel.Preset{}, nil
	}
	return store.HiddenBuiltinPresets(), nil
}
