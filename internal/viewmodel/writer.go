package viewmodel

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
	"cs2backup/internal/vcfg"
)

// 受管区块起止标记与散落重复行归档前缀（与准星工坊区块完全独立，互不干扰）。
const (
	managedBlockStartMarker = "// ===== 持枪视角设置（由 CS2 配置备份工具生成）====="
	managedBlockEndMarker   = "// ===== 持枪视角设置结束 ====="
	managedCommentPrefix    = "// [持枪视角] "
)

type convarEntry struct {
	key   string
	value string
}

// managedConvars 返回规范化后按强制执行顺序排列的 6 条持枪视角指令。
//
// viewmodel_presetpos 0 必须排在第一位，避免 CS2 官方预设覆盖随后的自定义 FOV 与三轴偏移。
func managedConvars(vm Viewmodel) []convarEntry {
	vm.Normalize()
	return []convarEntry{
		{key: KeyPresetPos, value: "0"},
		{key: KeyFOV, value: formatFloat(vm.FOV)},
		{key: KeyOffsetX, value: formatFloat(vm.OffsetX)},
		{key: KeyOffsetY, value: formatFloat(vm.OffsetY)},
		{key: KeyOffsetZ, value: formatFloat(vm.OffsetZ)},
		{key: KeyLeftHanded, value: formatBool(vm.LeftHanded)},
	}
}

func managedBlockLines(vm Viewmodel) []string {
	entries := managedConvars(vm)
	lines := make([]string, 0, len(entries)+2)
	lines = append(lines, managedBlockStartMarker)
	for _, e := range entries {
		lines = append(lines, e.key+" "+e.value)
	}
	lines = append(lines, managedBlockEndMarker)
	return lines
}

// RenderManagedBlock 生成用于 autoexec.cfg 的独立持枪视角受管区块文本。
//
// 先执行 Normalize() 钳位参数，并在区块内强制将 viewmodel_presetpos 0 排在第一位。
func RenderManagedBlock(vm Viewmodel) string {
	return strings.Join(managedBlockLines(vm), "\n")
}

// RenderStandaloneCFG 生成可直接 exec 的独立 viewmodel.cfg 文本。
//
// 先执行 Normalize() 钳位参数，并强制将 viewmodel_presetpos 0 排在第一位。
func RenderStandaloneCFG(vm Viewmodel) string {
	entries := managedConvars(vm)
	lines := make([]string, 0, len(entries)+2)
	lines = append(lines, "// CS2 持枪视角设置（由 CS2 配置备份工具生成）")
	lines = append(lines, "// 用法：放进 game/csgo/cfg/ 后在控制台执行 exec viewmodel.cfg")
	for _, e := range entries {
		lines = append(lines, e.key+" "+e.value)
	}
	return strings.Join(lines, "\n") + "\n"
}

// WriteReport 描述一次 autoexec.cfg 写入对持枪视角键的改动明细。
//
// 所有切片均保证初始化为非 nil 空切片，避免 JSON 序列化为 null。
type WriteReport struct {
	ReplacedKeys  []string           `json:"replaced_keys"`
	AppendedKeys  []string           `json:"appended_keys"`
	CommentedKeys []string           `json:"commented_keys"`
	Changes       []logger.LogChange `json:"changes"`
}

// WriteToAutoexecText 将持枪视角受管区块写入 autoexec.cfg 文本，返回更新后文本与写入报告。
//
//   - 首次写入追加至文件末尾；
//   - 再次写入原地替换旧持枪受管区块（幂等无堆叠）；
//   - 保留原文件的换行符风格（LF/CRLF）、末尾换行与 UTF-8 BOM。
func WriteToAutoexecText(existing string, vm Viewmodel) (string, WriteReport) {
	entries := managedConvars(vm)
	block := managedBlockLines(vm)

	report := WriteReport{
		ReplacedKeys:  []string{},
		AppendedKeys:  []string{},
		CommentedKeys: []string{},
		Changes:       []logger.LogChange{},
	}

	lines, eol, trailingNewline, bom := splitLinesWithMeta(existing)
	if existing == "" {
		trailingNewline = true
	}

	before := collectExistingConvarValues(lines)
	commentedSeen := make(map[string]bool, len(AllKeys))
	recordCommented := func(stmt convarEntry) {
		if !commentedSeen[stmt.key] {
			commentedSeen[stmt.key] = true
			report.CommentedKeys = append(report.CommentedKeys, stmt.key)
		}
		report.Changes = append(report.Changes, logger.LogChange{
			Kind:     "convar",
			Action:   "comment",
			Key:      stmt.key,
			OldValue: stmt.value,
			Note:     "散落持枪指令已注释归档，统一由受管区块生效",
		})
	}

	start, end := findManagedBlock(lines)
	out := make([]string, 0, len(lines)+len(block)+2)

	for i, raw := range lines {
		if start >= 0 && i == start {
			out = append(out, block...)
			continue
		}
		if start >= 0 && i > start && i <= end {
			continue
		}

		rewritten, commentedStmts := archiveScatteredViewmodelLine(raw)
		out = append(out, rewritten...)
		for _, st := range commentedStmts {
			recordCommented(st)
		}
	}

	if start < 0 {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		out = append(out, block...)
	}

	for _, e := range entries {
		if prev, ok := before[e.key]; ok {
			if prev != e.value {
				report.ReplacedKeys = append(report.ReplacedKeys, e.key)
				report.Changes = append(report.Changes, logger.LogChange{
					Kind:     "convar",
					Action:   "replace",
					Key:      e.key,
					OldValue: prev,
					NewValue: e.value,
				})
			}
		} else {
			report.AppendedKeys = append(report.AppendedKeys, e.key)
			report.Changes = append(report.Changes, logger.LogChange{
				Kind:     "convar",
				Action:   "add",
				Key:      e.key,
				NewValue: e.value,
			})
		}
	}

	return joinLinesWithMeta(out, eol, trailingNewline, bom), report
}

// WriteAutoexecFile 以原子写入方式将持枪视角受管区块写入指定 autoexec.cfg 文件。
//
// 若父目录不存在会自动创建；若原文件不存在则新建。
func WriteAutoexecFile(autoexecPath string, vm Viewmodel) (*WriteReport, error) {
	path := strings.TrimSpace(autoexecPath)
	if path == "" {
		return nil, errors.New("autoexec.cfg 路径不能为空")
	}

	original, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取 autoexec.cfg 失败: %w", err)
	}

	updated, report := WriteToAutoexecText(string(original), vm)
	if _, err := atomicfile.Write(path, []byte(updated), atomicfile.Options{Backup: true}); err != nil {
		return nil, err
	}
	return &report, nil
}

// ExportStandaloneFile 以原子写入方式导出独立的 viewmodel.cfg 文件。
//
// 若父目录不存在会自动创建。
func ExportStandaloneFile(targetPath string, vm Viewmodel) error {
	path := strings.TrimSpace(targetPath)
	if path == "" {
		return errors.New("viewmodel.cfg 导出路径不能为空")
	}

	content := RenderStandaloneCFG(vm)
	_, err := atomicfile.Write(path, []byte(content), atomicfile.Options{})
	return err
}

func archiveScatteredViewmodelLine(raw string) ([]string, []convarEntry) {
	clean := vcfg.StripCFGLineComment(raw)
	if clean == "" {
		return []string{raw}, nil
	}

	stmts := vcfg.SplitCFGStatements(clean)
	var keptStmts []string
	var vmStmts []string
	var vmEntries []convarEntry

	for _, stmt := range stmts {
		tokens := vcfg.TokenizeCFGStatement(stmt)
		if len(tokens) > 0 {
			key := strings.ToLower(strings.TrimSpace(tokens[0]))
			if isViewmodelKey(key) {
				vmStmts = append(vmStmts, stmt)
				val := ""
				if len(tokens) > 1 {
					val = strings.Join(tokens[1:], " ")
				}
				vmEntries = append(vmEntries, convarEntry{key: key, value: val})
				continue
			}
		}
		keptStmts = append(keptStmts, stmt)
	}

	if len(vmStmts) == 0 {
		return []string{raw}, nil
	}
	if len(keptStmts) == 0 {
		return []string{managedCommentPrefix + strings.TrimSpace(raw)}, vmEntries
	}
	return []string{
		strings.Join(keptStmts, "; "),
		managedCommentPrefix + strings.Join(vmStmts, "; "),
	}, vmEntries
}

func isViewmodelKey(key string) bool {
	switch key {
	case KeyPresetPos, KeyFOV, KeyOffsetX, KeyOffsetY, KeyOffsetZ, KeyLeftHanded:
		return true
	default:
		return false
	}
}

func normalizeRawConvarValue(key, rawVal string) string {
	switch key {
	case KeyPresetPos:
		if v, ok := parseInt(rawVal); ok {
			return strconv.Itoa(v)
		}
	case KeyFOV, KeyOffsetX, KeyOffsetY, KeyOffsetZ:
		if v, ok := parseFloat(rawVal); ok {
			return formatFloat(v)
		}
	case KeyLeftHanded:
		if v, ok := parseBool(rawVal); ok {
			return formatBool(v)
		}
	}
	return strings.TrimSpace(rawVal)
}

func collectExistingConvarValues(lines []string) map[string]string {
	before := make(map[string]string, len(AllKeys))
	for _, raw := range lines {
		clean := vcfg.StripCFGLineComment(raw)
		if clean == "" {
			continue
		}
		for _, stmt := range vcfg.SplitCFGStatements(clean) {
			tokens := vcfg.TokenizeCFGStatement(stmt)
			if len(tokens) < 2 {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(tokens[0]))
			if !isViewmodelKey(key) {
				continue
			}
			before[key] = normalizeRawConvarValue(key, tokens[1])
		}
	}
	return before
}

func findManagedBlock(lines []string) (start, end int) {
	start, end = -1, -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if start < 0 && trimmed == managedBlockStartMarker {
			start = i
			continue
		}
		if start >= 0 && trimmed == managedBlockEndMarker {
			end = i
			return start, end
		}
	}
	return -1, -1
}

func splitLinesWithMeta(text string) (lines []string, eol string, trailingNewline, bom bool) {
	eol = "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	bom = strings.HasPrefix(text, "\ufeff")
	if bom {
		text = strings.TrimPrefix(text, "\ufeff")
	}
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	if norm == "" {
		return nil, eol, false, bom
	}
	trailingNewline = strings.HasSuffix(norm, "\n")
	if trailingNewline {
		norm = norm[:len(norm)-1]
	}
	return strings.Split(norm, "\n"), eol, trailingNewline, bom
}

func joinLinesWithMeta(lines []string, eol string, trailingNewline, bom bool) string {
	out := strings.Join(lines, eol)
	if trailingNewline && out != "" {
		out += eol
	}
	if bom {
		out = "\ufeff" + out
	}
	return out
}

func formatFloat(v float64) string {
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatBool(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
