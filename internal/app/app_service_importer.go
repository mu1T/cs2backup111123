package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cs2backup/internal/cfgimport"
	"cs2backup/internal/vcfg"
)

// PickExternalCFGFile opens the native single-file dialog to select an external .cfg file,
// enforces the 1 MB size cap and text validation, strips any UTF-8 BOM, and returns filename + content.
// Returns FileLoadResult{Cancelled: true} with nil error when the user cancels the dialog.
func (s *AppService) PickExternalCFGFile() (*cfgimport.FileLoadResult, error) {
	s.mu.RLock()
	picker := s.singlePicker
	s.mu.RUnlock()

	if picker == nil {
		return nil, fmt.Errorf("文件选择对话框未就绪")
	}

	selectedPath, err := picker("选择外部 CS2 配置文件", "CS2 配置文件 (*.cfg;*.txt)", "*.cfg;*.txt")
	if err != nil {
		s.LogError(fmt.Sprintf("选择外部 CFG 文件失败: %v", err))
		return nil, err
	}
	if strings.TrimSpace(selectedPath) == "" {
		return &cfgimport.FileLoadResult{Cancelled: true}, nil
	}

	loaded, err := cfgimport.ReadExternalCFGFile(selectedPath)
	if err != nil {
		s.LogError(fmt.Sprintf("读取外部 CFG 文件失败: %v", err))
		return nil, err
	}

	s.LogInfo(fmt.Sprintf("已加载外部 CFG 文件：%s（%d 字节）", loaded.FileName, loaded.SizeBytes))
	return loaded, nil
}

// PreviewExternalCFGImport parses and sanitizes raw CFG/console-snippet text in memory,
// computes the target autoexec.cfg after applying the selected items into existing managed blocks,
// and returns a line-by-line diff preview without modifying any files on disk.
//
// When useSelection is false and selectedIDs is empty (initial parse), all safe items default to selected.
// When useSelection is true, strictly only IDs present in selectedIDs are applied (allowing empty selection).
func (s *AppService) PreviewExternalCFGImport(rawText string, selectedIDs []string, useSelection bool) (*cfgimport.ImportPreview, error) {
	cfgDir, cfgErr := s.GetCS2CFGPath()
	if cfgErr != nil {
		cfgDir = ""
	}
	resolvedDir := vcfg.ResolveGameCFGDir(cfgDir)

	var (
		autoexecPath   string
		autoexecExists bool
		existingText   string
		extraWarnings  []string
	)

	if resolvedDir != "" {
		autoexecPath = filepath.Join(resolvedDir, vcfg.AutoexecFileName)
		data, readErr := os.ReadFile(autoexecPath)
		if readErr == nil {
			autoexecExists = true
			existingText = string(data)
		} else if !os.IsNotExist(readErr) {
			return nil, fmt.Errorf("读取当前 autoexec.cfg 失败: %w", readErr)
		}
	} else {
		extraWarnings = append(extraWarnings, "尚未定位到 CS2 目录，当前预览基于空白 autoexec.cfg；正式应用前请先在路径设置中指定目录")
	}

	preview, err := cfgimport.BuildPreview(existingText, resolvedDir, cfgimport.PreviewRequest{
		RawText:      rawText,
		SelectedIDs:  selectedIDs,
		UseSelection: useSelection,
	})
	if err != nil {
		s.LogError(fmt.Sprintf("解析外部 CFG 预览失败: %v", err))
		return nil, err
	}

	cs2Running, _ := s.IsCS2Running()
	preview.AutoexecPath = autoexecPath
	preview.AutoexecExists = autoexecExists
	preview.CS2Running = cs2Running
	if cs2Running {
		extraWarnings = append(extraWarnings, "检测到 CS2 正在运行：写入 autoexec.cfg 后请在游戏控制台执行 exec autoexec 使其生效")
	}
	if len(extraWarnings) > 0 {
		preview.Warnings = append(extraWarnings, preview.Warnings...)
	}

	return preview, nil
}

// ApplyExternalCFGImport locks autoexecMu, applies the selected safe cherry-picked items into
// existing managed blocks of game/csgo/cfg/autoexec.cfg in deterministic order, and writes ONLY
// autoexec.cfg atomically with an automatic .bak backup. Never touches .vcfg or cs2_video.txt.
func (s *AppService) ApplyExternalCFGImport(req cfgimport.ApplyRequest) (*cfgimport.ApplyResult, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfgDir) == "" {
		return nil, fmt.Errorf("未定位到 CS2 配置目录（game/csgo/cfg），请先在路径设置中指定 Steam 或 CS2 目录")
	}

	srcLabel := strings.TrimSpace(req.SourceName)
	if srcLabel == "" {
		srcLabel = "粘贴片段"
	}
	s.LogInfo(fmt.Sprintf("正在安全导入外部 CFG（来源：%s）到 autoexec.cfg...", srcLabel))

	result, err := cfgimport.ApplyToAutoexecFile(cfgDir, req)
	if err != nil {
		s.LogError(fmt.Sprintf("导入外部 CFG 失败: %v", err))
		return nil, err
	}

	cs2Running, _ := s.IsCS2Running()
	result.CS2Running = cs2Running
	if cs2Running {
		result.Warnings = append(result.Warnings, "检测到 CS2 正在运行：请在游戏控制台执行 exec autoexec 使新导入的配置生效")
	}

	verb := "更新"
	if result.Created {
		verb = "创建并写入"
	}
	summary := fmt.Sprintf(
		"已安全导入外部 CFG（%s）并%s autoexec.cfg：应用 %d 项，跳过 %d 项，拦截危险/失效项 %d 项",
		srcLabel, verb, result.AppliedCount, result.SkippedCount, result.StrippedCount,
	)
	s.LogSuccessDetail("cfg_import", result.AutoexecPath, summary, result.Changes)
	return result, nil
}
