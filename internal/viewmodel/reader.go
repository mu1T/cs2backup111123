package viewmodel

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	machineConvarsFileName = "cs2_machine_convars.vcfg"
	userConvarsFileName    = "cs2_user_convars_0_slot0.vcfg"
	autoexecFileName       = "autoexec.cfg"
)

// LoadResult 是三层配置聚合读取的完整结果，包含合并后的持枪视角与来源溯源信息。
type LoadResult struct {
	Viewmodel         Viewmodel         `json:"viewmodel"`
	Sources           map[string]string `json:"sources"`
	FromAutoexec      bool              `json:"from_autoexec"`
	AutoexecFoundKeys []string          `json:"autoexec_found_keys"`
}

// 生效来源常量。
const (
	SourceDefault        = "default"
	SourceMachineConvars = "machine_convars"
	SourceUserConvars    = "user_convars"
	SourceAutoexec       = "autoexec"
)

// AllKeys 返回持枪视角全部 6 个核心 ConVar 键名（固定顺序）。
var AllKeys = []string{
	KeyFOV,
	KeyOffsetX,
	KeyOffsetY,
	KeyOffsetZ,
	KeyPresetPos,
	KeyLeftHanded,
}

type vdfTokenType int

const (
	vdfTokenEOF vdfTokenType = iota
	vdfTokenString
	vdfTokenOpenBrace
	vdfTokenCloseBrace
)

type vdfToken struct {
	typ vdfTokenType
	val string
}

type vdfTokenizer struct {
	reader *bufio.Reader
	buf    bytes.Buffer
}

func newVDFTokenizer(r io.Reader) *vdfTokenizer {
	return &vdfTokenizer{reader: bufio.NewReaderSize(r, 4096)}
}

func (t *vdfTokenizer) nextToken() (vdfToken, error) {
	t.buf.Reset()

	for {
		b, err := t.reader.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return vdfToken{typ: vdfTokenEOF}, nil
			}
			return vdfToken{}, err
		}

		// Skip UTF-8 BOM at stream start or whitespace
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
			continue
		}
		if b == 0xEF {
			peek, err := t.reader.Peek(2)
			if err == nil && len(peek) == 2 && peek[0] == 0xBB && peek[1] == 0xBF {
				_, _ = t.reader.Discard(2)
				continue
			}
		}

		// Line comment `//`
		if b == '/' {
			peek, err := t.reader.Peek(1)
			if err == nil && len(peek) > 0 && peek[0] == '/' {
				_, _ = t.reader.ReadByte()
				for {
					cb, err := t.reader.ReadByte()
					if err != nil || cb == '\n' {
						break
					}
				}
				continue
			}
		}

		if b == '{' {
			return vdfToken{typ: vdfTokenOpenBrace, val: "{"}, nil
		}
		if b == '}' {
			return vdfToken{typ: vdfTokenCloseBrace, val: "}"}, nil
		}

		if b == '"' {
			for {
				cb, err := t.reader.ReadByte()
				if err != nil {
					return vdfToken{typ: vdfTokenString, val: t.buf.String()}, nil
				}
				if cb == '\\' {
					escaped, err := t.reader.ReadByte()
					if err != nil {
						t.buf.WriteByte(cb)
						break
					}
					switch escaped {
					case '"':
						t.buf.WriteByte('"')
					case '\\':
						t.buf.WriteByte('\\')
					case 'n':
						t.buf.WriteByte('\n')
					case 't':
						t.buf.WriteByte('\t')
					default:
						t.buf.WriteByte('\\')
						t.buf.WriteByte(escaped)
					}
					continue
				}
				if cb == '"' {
					return vdfToken{typ: vdfTokenString, val: t.buf.String()}, nil
				}
				t.buf.WriteByte(cb)
			}
		}

		t.buf.WriteByte(b)
		for {
			peek, err := t.reader.Peek(1)
			if err != nil {
				break
			}
			pb := peek[0]
			if pb == ' ' || pb == '\t' || pb == '\r' || pb == '\n' || pb == '{' || pb == '}' || pb == '"' {
				break
			}
			_, _ = t.reader.ReadByte()
			t.buf.WriteByte(pb)
		}
		return vdfToken{typ: vdfTokenString, val: t.buf.String()}, nil
	}
}

func skipVDFSection(tok *vdfTokenizer) error {
	depth := 1
	for depth > 0 {
		t, err := tok.nextToken()
		if err != nil {
			return err
		}
		switch t.typ {
		case vdfTokenEOF:
			return nil
		case vdfTokenOpenBrace:
			depth++
		case vdfTokenCloseBrace:
			depth--
		}
	}
	return nil
}

type versionedValue struct {
	version int
	value   string
}

// stripVersionSuffix 剥离 Source 2 ConVar 键名末尾的 `$<digits>` 版本后缀。
//
// 例如 `viewmodel_fov$3` -> (`viewmodel_fov`, 3)。
// 无合法数字后缀时返回 `(strings.ToLower(key), -1)`，保证任何带版本号的条目优先于无后缀条目。
func stripVersionSuffix(rawKey string) (string, int) {
	key := strings.ToLower(strings.TrimSpace(rawKey))
	idx := strings.LastIndexByte(key, '$')
	if idx <= 0 || idx == len(key)-1 {
		return key, -1
	}
	suffix := key[idx+1:]
	for i := 0; i < len(suffix); i++ {
		if suffix[i] < '0' || suffix[i] > '9' {
			return key, -1
		}
	}
	ver, err := strconv.Atoi(suffix)
	if err != nil {
		return key, -1
	}
	return key[:idx], ver
}

// ParseVCFGConvars 解析 CS2 `.vcfg` 文件中 `config -> convars` 节区的键值对。
//
// 自动剥离 Source 2 键名末尾的 `$<digits>` 版本后缀，并将键名归一为小写；
// 同一规范键存在多个版本时保留版本号最高者。
func ParseVCFGConvars(r io.Reader) (map[string]string, error) {
	tok := newVDFTokenizer(r)
	best := make(map[string]versionedValue)

	var parseConvarsBlock func() error
	parseConvarsBlock = func() error {
		for {
			t, err := tok.nextToken()
			if err != nil {
				return err
			}
			if t.typ == vdfTokenEOF || t.typ == vdfTokenCloseBrace {
				return nil
			}
			if t.typ != vdfTokenString {
				continue
			}
			valTok, err := tok.nextToken()
			if err != nil {
				return err
			}
			if valTok.typ == vdfTokenOpenBrace {
				if err := skipVDFSection(tok); err != nil {
					return err
				}
				continue
			}
			if valTok.typ != vdfTokenString {
				continue
			}
			baseKey, ver := stripVersionSuffix(t.val)
			prev, exists := best[baseKey]
			if !exists || ver >= prev.version {
				best[baseKey] = versionedValue{version: ver, value: valTok.val}
			}
		}
	}

	var parseConfigBlock func() error
	parseConfigBlock = func() error {
		for {
			t, err := tok.nextToken()
			if err != nil {
				return err
			}
			if t.typ == vdfTokenEOF || t.typ == vdfTokenCloseBrace {
				return nil
			}
			if t.typ != vdfTokenString {
				continue
			}
			next, err := tok.nextToken()
			if err != nil {
				return err
			}
			if next.typ == vdfTokenOpenBrace {
				if strings.EqualFold(t.val, "convars") {
					if err := parseConvarsBlock(); err != nil {
						return err
					}
				} else {
					if err := skipVDFSection(tok); err != nil {
						return err
					}
				}
			}
		}
	}

	for {
		t, err := tok.nextToken()
		if err != nil {
			return nil, err
		}
		if t.typ == vdfTokenEOF {
			break
		}
		if t.typ != vdfTokenString {
			continue
		}
		next, err := tok.nextToken()
		if err != nil {
			return nil, err
		}
		if next.typ == vdfTokenOpenBrace {
			if strings.EqualFold(t.val, "config") {
				if err := parseConfigBlock(); err != nil {
					return nil, err
				}
			} else if strings.EqualFold(t.val, "convars") {
				if err := parseConvarsBlock(); err != nil {
					return nil, err
				}
			} else {
				if err := skipVDFSection(tok); err != nil {
					return nil, err
				}
			}
		}
	}

	out := make(map[string]string, len(best))
	for k, v := range best {
		out[k] = v.value
	}
	return out, nil
}

// applyAutoexec 按行与语句执行顺序将 autoexec.cfg 中的持枪指令应用到基准 Viewmodel。
//
// 返回更新后的 Viewmodel 以及在 autoexec.cfg 中实际出现的持枪键集合。
// 遵循 CS2 引擎语义：当 `viewmodel_presetpos 1/2/3` 执行时，会立即覆盖当前的
// `viewmodel_fov` 与 `viewmodel_offset_x/y/z`，而后续指令会继续覆盖它们。
func applyAutoexec(base Viewmodel, text string) (Viewmodel, map[string]bool) {
	vm := base
	sources := make(map[string]string, len(AllKeys))
	keys := applyAutoexecWithSources(&vm, text, sources)
	found := make(map[string]bool, len(keys))
	for _, k := range keys {
		found[k] = true
	}
	return vm, found
}

func applyAutoexecWithSources(vm *Viewmodel, text string, sources map[string]string) []string {
	found := make([]string, 0, len(AllKeys))
	seen := make(map[string]bool, len(AllKeys))

	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	for _, rawLine := range strings.Split(text, "\n") {
		clean := stripCFGComment(rawLine)
		if clean == "" {
			continue
		}
		for _, stmt := range splitCFGStatements(clean) {
			tokens := tokenizeCFGStatement(stmt)
			if len(tokens) < 2 {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(tokens[0]))
			rawVal := tokens[1]
			if applyViewmodelConvar(vm, key, rawVal, true) {
				sources[key] = SourceAutoexec
				if key == KeyPresetPos {
					if _, isOfficial := OfficialPreset(vm.PresetPos); isOfficial {
						sources[KeyFOV] = SourceAutoexec
						sources[KeyOffsetX] = SourceAutoexec
						sources[KeyOffsetY] = SourceAutoexec
						sources[KeyOffsetZ] = SourceAutoexec
					}
				}
				if !seen[key] {
					seen[key] = true
					found = append(found, key)
				}
			}
		}
	}
	return found
}

// LoadEffective 按 CS2 真实生效优先级聚合读取指定账号的持枪视角配置：
//
//	default < cs2_machine_convars.vcfg < cs2_user_convars_0_slot0.vcfg < autoexec.cfg
//
// 缺失任意配置文件时优雅回退至下层/引擎默认值，不返回错误。
func LoadEffective(steamPath, cs2Path, accountID string) (*LoadResult, error) {
	vm := Default()
	sources := make(map[string]string, len(AllKeys))
	for _, k := range AllKeys {
		sources[k] = SourceDefault
	}

	steamPath = strings.TrimSpace(steamPath)
	accountID = strings.TrimSpace(accountID)
	if steamPath != "" && accountID != "" {
		localCfgDir := filepath.Join(steamPath, "userdata", accountID, "730", "local", "cfg")

		if convars, ok, err := readVCFGFile(filepath.Join(localCfgDir, machineConvarsFileName)); err != nil {
			return nil, err
		} else if ok {
			applyConvarMap(&vm, convars, SourceMachineConvars, sources)
		}

		if convars, ok, err := readVCFGFile(filepath.Join(localCfgDir, userConvarsFileName)); err != nil {
			return nil, err
		} else if ok {
			applyConvarMap(&vm, convars, SourceUserConvars, sources)
		}
	}

	autoexecFound := []string{}
	if autoexecPath := resolveAutoexecPath(cs2Path); autoexecPath != "" {
		data, err := os.ReadFile(autoexecPath)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		} else {
			autoexecFound = applyAutoexecWithSources(&vm, string(data), sources)
		}
	}

	vm.Normalize()
	return &LoadResult{
		Viewmodel:         vm,
		Sources:           sources,
		FromAutoexec:      len(autoexecFound) > 0,
		AutoexecFoundKeys: autoexecFound,
	}, nil
}

func readVCFGFile(path string) (map[string]string, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()

	convars, err := ParseVCFGConvars(f)
	if err != nil {
		return nil, false, err
	}
	return convars, true, nil
}

func applyConvarMap(vm *Viewmodel, convars map[string]string, source string, sources map[string]string) {
	// 先应用 viewmodel_presetpos，再应用同文件内的显式 fov/offset 键，
	// 避免官方预设把同文件中的自定义偏移覆盖掉。
	if rawVal, ok := convars[KeyPresetPos]; ok {
		if applyViewmodelConvar(vm, KeyPresetPos, rawVal, true) {
			sources[KeyPresetPos] = source
			if _, isOfficial := OfficialPreset(vm.PresetPos); isOfficial {
				sources[KeyFOV] = source
				sources[KeyOffsetX] = source
				sources[KeyOffsetY] = source
				sources[KeyOffsetZ] = source
			}
		}
	}
	for _, key := range []string{KeyFOV, KeyOffsetX, KeyOffsetY, KeyOffsetZ, KeyLeftHanded} {
		if rawVal, ok := convars[key]; ok {
			if applyViewmodelConvar(vm, key, rawVal, false) {
				sources[key] = source
			}
		}
	}
}

// resolveAutoexecPath 同时兼容传入 CS2 安装根目录与直接传入 game/csgo/cfg 目录。
func resolveAutoexecPath(cs2Path string) string {
	cs2Path = strings.TrimSpace(cs2Path)
	if cs2Path == "" {
		return ""
	}
	nested := filepath.Join(cs2Path, "game", "csgo", "cfg", autoexecFileName)
	if _, err := os.Stat(nested); err == nil {
		return nested
	}
	direct := filepath.Join(cs2Path, autoexecFileName)
	if _, err := os.Stat(direct); err == nil {
		return direct
	}
	if strings.EqualFold(filepath.Base(filepath.Clean(cs2Path)), "cfg") {
		return direct
	}
	return nested
}

// applyViewmodelConvar 将单条持枪 ConVar 写入 Viewmodel。
//
// 当 applyPresetSideEffect 为 true 且遇到 `viewmodel_presetpos 1/2/3` 时，
// 同步将 FOV 与三轴偏移覆写为对应官方预设值（保留 LeftHanded）。
func applyViewmodelConvar(vm *Viewmodel, key, rawVal string, applyPresetSideEffect bool) bool {
	switch key {
	case KeyFOV:
		if v, ok := parseFloat(rawVal); ok {
			vm.FOV = v
			return true
		}
	case KeyOffsetX:
		if v, ok := parseFloat(rawVal); ok {
			vm.OffsetX = v
			return true
		}
	case KeyOffsetY:
		if v, ok := parseFloat(rawVal); ok {
			vm.OffsetY = v
			return true
		}
	case KeyOffsetZ:
		if v, ok := parseFloat(rawVal); ok {
			vm.OffsetZ = v
			return true
		}
	case KeyPresetPos:
		if v, ok := parseInt(rawVal); ok {
			vm.PresetPos = v
			if applyPresetSideEffect {
				if preset, isOfficial := OfficialPreset(v); isOfficial {
					vm.FOV = preset.FOV
					vm.OffsetX = preset.OffsetX
					vm.OffsetY = preset.OffsetY
					vm.OffsetZ = preset.OffsetZ
				}
			}
			return true
		}
	case KeyLeftHanded:
		if v, ok := parseBool(rawVal); ok {
			vm.LeftHanded = v
			return true
		}
	}
	return false
}

// stripCFGComment 剥离引号外的 `//` 行注释并裁剪首尾空白。
func stripCFGComment(line string) string {
	inQuotes := false
	for i := 0; i < len(line); i++ {
		if line[i] == '"' {
			inQuotes = !inQuotes
			continue
		}
		if !inQuotes && line[i] == '/' && i+1 < len(line) && line[i+1] == '/' {
			return strings.TrimSpace(line[:i])
		}
	}
	return strings.TrimSpace(line)
}

// splitCFGStatements 按引号外的 `;` 将一行拆分为多条控制台语句。
func splitCFGStatements(line string) []string {
	var stmts []string
	inQuotes := false
	start := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '"' {
			inQuotes = !inQuotes
			continue
		}
		if !inQuotes && line[i] == ';' {
			if part := strings.TrimSpace(line[start:i]); part != "" {
				stmts = append(stmts, part)
			}
			start = i + 1
		}
	}
	if part := strings.TrimSpace(line[start:]); part != "" {
		stmts = append(stmts, part)
	}
	return stmts
}

// tokenizeCFGStatement 将单条 cfg 语句拆分为词元，自动剥离包裹引号。
func tokenizeCFGStatement(stmt string) []string {
	var tokens []string
	var cur strings.Builder
	inQuotes := false
	hasToken := false

	for i := 0; i < len(stmt); i++ {
		ch := stmt[i]
		if ch == '"' {
			inQuotes = !inQuotes
			hasToken = true
			continue
		}
		if !inQuotes && (ch == ' ' || ch == '\t') {
			if hasToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				hasToken = false
			}
			continue
		}
		cur.WriteByte(ch)
		hasToken = true
	}
	if hasToken {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func parseFloat(raw string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func parseInt(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if v, err := strconv.Atoi(s); err == nil {
		return v, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(f), true
	}
	return 0, false
}

func parseBool(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}
