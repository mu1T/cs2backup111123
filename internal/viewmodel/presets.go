package viewmodel

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"cs2backup/internal/atomicfile"
)

// 预设操作错误定义。
var (
	ErrEmptyPresetName     = errors.New("预设名称不能为空")
	ErrPresetNotFound      = errors.New("预设不存在")
	ErrCannotDeleteBuiltin = errors.New("内置预设不可删除，仅支持隐藏")
	ErrNotBuiltinPreset    = errors.New("仅允许隐藏内置预设")
)

// Preset 分类常量。
const (
	PresetCategoryOfficial = "official"
	PresetCategoryPro      = "pro"
	PresetCategoryUser     = "user"
)

// Preset 表示一份可整体套用的 Viewmodel Preset（持枪预设）。
//
// 内置预设（官方三档与职业选手）由代码提供真值，仅允许隐藏与恢复；
// 用户预设保存在本地 JSON 文件中，支持新增、同名覆盖与删除。
type Preset struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	Builtin   bool      `json:"builtin"`
	Viewmodel Viewmodel `json:"viewmodel"`
	Note      string    `json:"note"`
}

func officialPresetItem(id, name string, presetPos int, note string) Preset {
	vm, _ := OfficialPreset(presetPos)
	vm.Normalize()
	return Preset{
		ID:        id,
		Name:      name,
		Category:  PresetCategoryOfficial,
		Builtin:   true,
		Viewmodel: vm,
		Note:      note,
	}
}

func proPresetItem(id, name string, fov, x, y, z float64, presetPos int, leftHanded bool, note string) Preset {
	vm := Viewmodel{
		FOV:        fov,
		OffsetX:    x,
		OffsetY:    y,
		OffsetZ:    z,
		PresetPos:  presetPos,
		LeftHanded: leftHanded,
	}
	vm.Normalize()
	return Preset{
		ID:        id,
		Name:      name,
		Category:  PresetCategoryPro,
		Builtin:   true,
		Viewmodel: vm,
		Note:      note,
	}
}

// BuiltinPresets 返回全部内置 Viewmodel Preset（官方三档在前，职业选手在后）。
func BuiltinPresets() []Preset {
	return []Preset{
		officialPresetItem("official-desktop", "Desktop (桌面)", PresetPosDesktop, "CS2 官方预设 1 · 居中偏近，视野 60"),
		officialPresetItem("official-couch", "Couch (客厅)", PresetPosCouch, "CS2 官方预设 2 · 紧凑低视野，适合远距大屏"),
		officialPresetItem("official-classic", "Classic (经典)", PresetPosClassic, "CS2 官方预设 3 · 职业赛场最常用基准"),

		proPresetItem("pro-donk", "donk", 68, 2.5, 0, -1.5, PresetPosClassic, false, "Spirit · 经典 68 FOV 标准持枪"),
		proPresetItem("pro-zywoo", "ZywOo", 68, 2.5, 0, -1.5, PresetPosClassic, false, "Vitality · 经典 68 FOV 标准持枪"),
		proPresetItem("pro-niko", "NiKo", 68, 2.5, 0, -1.5, PresetPosClassic, false, "Falcons · 经典 68 FOV，稳健右手定位"),
		proPresetItem("pro-monesy", "m0NESY", 68, 2.5, 2, -2, PresetPosCustom, false, "Falcons · 前伸压低视野，减少枪身遮挡"),
		proPresetItem("pro-s1mple", "s1mple", 68, 2.5, 0, -1.5, PresetPosClassic, false, "经典 68 FOV 狙击手通用持枪"),
		proPresetItem("pro-ropz", "ropz", 68, 2.5, 0, -1.5, PresetPosClassic, false, "Vitality · 经典 68 FOV 极简视野"),
		proPresetItem("pro-flamez", "flameZ", 68, 2.5, 2, -2, PresetPosCustom, false, "Vitality · 前伸贴底，最大化右下角视野"),
		proPresetItem("pro-xantares", "XANTARES", 60, 1, 1, -1.5, PresetPosDesktop, false, "Aurora · 60 FOV 桌面档，贴近准星便于控枪"),
		proPresetItem("pro-elige", "EliGE", 68, 2.5, 0, -2, PresetPosCustom, false, "FaZe · 低 Z 轴压枪身，减少底部遮挡"),
	}
}

// FindBuiltinPreset 按 ID 查找内置预设。
func FindBuiltinPreset(id string) (Preset, bool) {
	for _, p := range BuiltinPresets() {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// presetStoreData 是持久化至 JSON 文件的结构。
// 内置预设由代码提供真值，磁盘只记录隐藏列表和用户自定义预设。
type presetStoreData struct {
	HiddenBuiltin []string `json:"hidden_builtin"`
	User          []Preset `json:"user"`
}

// PresetStore 管理内置持枪预设的显隐与用户自定义预设的原子持久化。
type PresetStore struct {
	mu   sync.RWMutex
	path string
	data presetStoreData
}

// NewPresetStore 基于指定 JSON 文件路径构造 PresetStore。
// 当文件不存在、为空或 JSON 损坏时，优雅回退为空用户预设与空隐藏列表。
func NewPresetStore(path string) (*PresetStore, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, errors.New("预设存储路径不能为空")
	}
	s := &PresetStore{path: trimmed}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *PresetStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.data = presetStoreData{}
			return nil
		}
		return fmt.Errorf("读取持枪预设失败: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		s.data = presetStoreData{}
		return nil
	}
	var data presetStoreData
	if err := json.Unmarshal(raw, &data); err != nil {
		// 文件损坏时不阻断启动，回退为空集合并保留原文件供排查。
		s.data = presetStoreData{}
		return nil
	}
	for i := range data.User {
		data.User[i].Category = PresetCategoryUser
		data.User[i].Builtin = false
		data.User[i].Viewmodel.Normalize()
	}
	s.data = data
	return nil
}

// List 返回未隐藏的内置预设与全部用户预设，保证返回非 nil 切片。
func (s *PresetStore) List() ([]Preset, error) {
	s.mu.RLock()
	hidden := make(map[string]bool, len(s.data.HiddenBuiltin))
	for _, id := range s.data.HiddenBuiltin {
		hidden[id] = true
	}
	user := append([]Preset(nil), s.data.User...)
	s.mu.RUnlock()

	builtins := BuiltinPresets()
	out := make([]Preset, 0, len(builtins)+len(user))
	for _, p := range builtins {
		if hidden[p.ID] {
			continue
		}
		out = append(out, p)
	}
	out = append(out, user...)
	return out, nil
}

func (s *PresetStore) persistLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化持枪预设失败: %w", err)
	}
	if _, err := atomicfile.Write(s.path, raw, atomicfile.Options{}); err != nil {
		return fmt.Errorf("保存持枪预设失败: %w", err)
	}
	return nil
}

func stableUserPresetID(trimmedName string) string {
	sum := sha256.Sum256([]byte(trimmedName))
	return fmt.Sprintf("user-%x", sum[:6])
}

// SaveUserPreset 保存用户自定义预设：校验非空名称、规范化参数、同名覆盖（保持稳定 ID）并原子写盘。
func (s *PresetStore) SaveUserPreset(name string, vm Viewmodel, note string) (*Preset, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return nil, ErrEmptyPresetName
	}
	if runes := []rune(trimmedName); len(runes) > 40 {
		trimmedName = string(runes[:40])
	}
	trimmedNote := strings.TrimSpace(note)
	vm.Normalize()

	s.mu.Lock()
	defer s.mu.Unlock()

	prev := append([]Preset(nil), s.data.User...)

	existingIdx := -1
	for i, u := range s.data.User {
		if u.Name == trimmedName {
			existingIdx = i
			break
		}
	}

	var saved Preset
	if existingIdx >= 0 {
		saved = s.data.User[existingIdx]
		saved.Category = PresetCategoryUser
		saved.Builtin = false
		saved.Viewmodel = vm
		saved.Note = trimmedNote
		s.data.User[existingIdx] = saved
	} else {
		saved = Preset{
			ID:        stableUserPresetID(trimmedName),
			Name:      trimmedName,
			Category:  PresetCategoryUser,
			Builtin:   false,
			Viewmodel: vm,
			Note:      trimmedNote,
		}
		s.data.User = append(s.data.User, saved)
	}

	if err := s.persistLocked(); err != nil {
		s.data.User = prev
		return nil, err
	}
	cp := saved
	return &cp, nil
}

// DeleteUserPreset 删除用户自定义预设并原子写盘；拒绝删除内置预设，不存在时返回 ErrPresetNotFound。
func (s *PresetStore) DeleteUserPreset(id string) error {
	if _, isBuiltin := FindBuiltinPreset(id); isBuiltin {
		return ErrCannotDeleteBuiltin
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, u := range s.data.User {
		if u.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrPresetNotFound
	}

	prev := append([]Preset(nil), s.data.User...)
	s.data.User = append(s.data.User[:idx], s.data.User[idx+1:]...)
	if err := s.persistLocked(); err != nil {
		s.data.User = prev
		return err
	}
	return nil
}

// HideBuiltinPreset 隐藏指定内置预设并原子写盘；非内置预设返回 ErrNotBuiltinPreset。
func (s *PresetStore) HideBuiltinPreset(id string) error {
	if _, isBuiltin := FindBuiltinPreset(id); !isBuiltin {
		return ErrNotBuiltinPreset
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.data.HiddenBuiltin {
		if existing == id {
			return nil
		}
	}

	prev := append([]string(nil), s.data.HiddenBuiltin...)
	s.data.HiddenBuiltin = append(s.data.HiddenBuiltin, id)
	if err := s.persistLocked(); err != nil {
		s.data.HiddenBuiltin = prev
		return err
	}
	return nil
}

// RestoreBuiltinPresets 清空隐藏列表以恢复全部内置预设，并原子写盘。
func (s *PresetStore) RestoreBuiltinPresets() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.data.HiddenBuiltin) == 0 {
		return nil
	}

	prev := append([]string(nil), s.data.HiddenBuiltin...)
	s.data.HiddenBuiltin = []string{}
	if err := s.persistLocked(); err != nil {
		s.data.HiddenBuiltin = prev
		return err
	}
	return nil
}

// HiddenBuiltinPresets 返回当前被隐藏的内置预设列表（保证非 nil 切片）。
func (s *PresetStore) HiddenBuiltinPresets() []Preset {
	s.mu.RLock()
	hiddenIDs := append([]string(nil), s.data.HiddenBuiltin...)
	s.mu.RUnlock()

	out := make([]Preset, 0, len(hiddenIDs))
	for _, id := range hiddenIDs {
		if p, ok := FindBuiltinPreset(id); ok {
			out = append(out, p)
		}
	}
	return out
}
