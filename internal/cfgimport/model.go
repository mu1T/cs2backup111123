// Package cfgimport implements safe parsing, sanitization, cherry-picking, diff previewing,
// and atomic managed-block application of external CS2 .cfg files and pasted console snippets
// into game/csgo/cfg/autoexec.cfg.
package cfgimport

import (
	"cs2backup/internal/backup"
	"cs2backup/internal/logger"
	"cs2backup/internal/vcfg"
)

// Selectable cherry-pick categories.
const (
	CategoryCrosshair    = "crosshair"
	CategoryViewmodel    = "viewmodel"
	CategoryRadar        = "radar"
	CategorySensitivity  = "sensitivity"
	CategoryKeybinds     = "keybinds"
	CategoryScripts      = "scripts"
	CategoryOtherConvars = "other_convars"
)

// Hard-strip reason categories (non-selectable).
const (
	StripDestructive = "destructive"
	StripCheat       = "cheat"
	StripHardware    = "hardware"
	StripAutomation  = "automation"
	StripRemovedCSGO = "removed_csgo"
	StripUnsupported = "unsupported"
)

// ItemKind identifies the underlying CFG entity represented by an ImportItem.
const (
	ItemKindConvar    = "convar"
	ItemKindShareCode = "sharecode"
	ItemKindKeybind   = "keybind"
	ItemKindUnbind    = "unbind"
	ItemKindScript    = "script"
)

// MaxExternalCFGBytes caps the maximum accepted size (1 MB) of an external .cfg file or snippet.
const MaxExternalCFGBytes = 1 * 1024 * 1024

// CanonicalCategories defines deterministic UI & processing order for cherry-pick categories.
var CanonicalCategories = []string{
	CategoryCrosshair,
	CategoryViewmodel,
	CategoryRadar,
	CategorySensitivity,
	CategoryKeybinds,
	CategoryScripts,
	CategoryOtherConvars,
}

var categoryLabels = map[string]string{
	CategoryCrosshair:    "准星",
	CategoryViewmodel:    "持枪视角",
	CategoryRadar:        "雷达",
	CategorySensitivity:  "灵敏度",
	CategoryKeybinds:     "按键绑定",
	CategoryScripts:      "脚本/Alias",
	CategoryOtherConvars: "其他安全参数",
}

var stripCategoryLabels = map[string]string{
	StripDestructive: "破坏性/会话/外部调用",
	StripCheat:       "作弊/服务端参数",
	StripHardware:    "硬件/驱动/视频参数",
	StripAutomation:  "违规自动化/宏",
	StripRemovedCSGO: "CS2 已移除旧指令",
	StripUnsupported: "未受管/非法格式",
}

// CategoryLabel returns the localized Chinese label for a selectable category.
func CategoryLabel(category string) string {
	if lbl, ok := categoryLabels[category]; ok {
		return lbl
	}
	return category
}

// StripCategoryLabel returns the localized Chinese label for a hard-strip category.
func StripCategoryLabel(category string) string {
	if lbl, ok := stripCategoryLabels[category]; ok {
		return lbl
	}
	return category
}

// ImportItem represents a single safe, cherry-pickable CFG entry ready to be routed into a managed block.
type ImportItem struct {
	ID            string              `json:"id"`
	Category      string              `json:"category"`
	CategoryLabel string              `json:"category_label"`
	Kind          string              `json:"kind"`
	Key           string              `json:"key"`
	Label         string              `json:"label"`
	Value         string              `json:"value"`
	Command       string              `json:"command"`
	RawLine       string              `json:"raw_line"`
	Line          int                 `json:"line"`
	Selected      bool                `json:"selected"`
	ShareCode     string              `json:"share_code,omitempty"`
	Script        *vcfg.ManagedScript `json:"script,omitempty"`
}

// StrippedItem reports a hard-stripped or skipped statement with its concise Chinese reason.
type StrippedItem struct {
	Category      string `json:"category"`
	CategoryLabel string `json:"category_label"`
	Command       string `json:"command"`
	RawLine       string `json:"raw_line"`
	Line          int    `json:"line"`
	Reason        string `json:"reason"`
}

// CategorySummary aggregates item counts for a single cherry-pick category.
type CategorySummary struct {
	Category      string `json:"category"`
	Label         string `json:"label"`
	TotalCount    int    `json:"total_count"`
	SelectedCount int    `json:"selected_count"`
}

// ParseResult holds all sanitized safe items, stripped items, and category summaries for raw CFG input.
type ParseResult struct {
	Items             []ImportItem      `json:"items"`
	StrippedItems     []StrippedItem    `json:"stripped_items"`
	Categories        []CategorySummary `json:"categories"`
	DetectedShareCode string            `json:"detected_share_code,omitempty"`
	HasBOM            bool              `json:"has_bom"`
	TotalStatements   int               `json:"total_statements"`
}

// PreviewRequest configures an in-memory import preview against existing autoexec.cfg text.
type PreviewRequest struct {
	RawText      string   `json:"raw_text"`
	SelectedIDs  []string `json:"selected_ids"`
	UseSelection bool     `json:"use_selection"`
}

// ImportPreview combines parsed/sanitized items with an exact before/after autoexec.cfg line diff.
type ImportPreview struct {
	Items             []ImportItem       `json:"items"`
	StrippedItems     []StrippedItem     `json:"stripped_items"`
	Categories        []CategorySummary  `json:"categories"`
	DetectedShareCode string             `json:"detected_share_code,omitempty"`
	AutoexecPath      string             `json:"autoexec_path"`
	AutoexecExists    bool               `json:"autoexec_exists"`
	BeforeText        string             `json:"before_text"`
	AfterText         string             `json:"after_text"`
	Diff              *backup.DiffResult `json:"diff"`
	SelectedCount     int                `json:"selected_count"`
	TotalSafeCount    int                `json:"total_safe_count"`
	StrippedCount     int                `json:"stripped_count"`
	HasChanges        bool               `json:"has_changes"`
	CS2Running        bool               `json:"cs2_running"`
	Warnings          []string           `json:"warnings"`
}

// ApplyRequest specifies the raw CFG/snippet and chosen item IDs to apply into autoexec.cfg.
type ApplyRequest struct {
	RawText      string   `json:"raw_text"`
	SelectedIDs  []string `json:"selected_ids"`
	UseSelection bool     `json:"use_selection"`
	SourceName   string   `json:"source_name,omitempty"`
}

// ApplyResult summarizes an atomic apply operation to game/csgo/cfg/autoexec.cfg.
type ApplyResult struct {
	AutoexecPath      string             `json:"autoexec_path"`
	BackupPath        string             `json:"backup_path,omitempty"`
	Created           bool               `json:"created"`
	AppliedCount      int                `json:"applied_count"`
	SkippedCount      int                `json:"skipped_count"`
	StrippedCount     int                `json:"stripped_count"`
	AppliedCategories []string           `json:"applied_categories"`
	AppliedItems      []ImportItem       `json:"applied_items"`
	Diff              *backup.DiffResult `json:"diff"`
	CS2Running        bool               `json:"cs2_running"`
	Changes           []logger.LogChange `json:"changes"`
	Warnings          []string           `json:"warnings"`
}

// FileLoadResult holds the validated text content returned when picking an external .cfg file.
type FileLoadResult struct {
	Cancelled bool   `json:"cancelled"`
	FilePath  string `json:"file_path"`
	FileName  string `json:"file_name"`
	Content   string `json:"content"`
	SizeBytes int    `json:"size_bytes"`
	HasBOM    bool   `json:"has_bom"`
}
