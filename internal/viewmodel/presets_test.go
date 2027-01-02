package viewmodel

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestBuiltinPresetsIncludeOfficialAndProWithValidValues(t *testing.T) {
	list := BuiltinPresets()
	if len(list) == 0 {
		t.Fatal("BuiltinPresets() returned empty slice")
	}

	seenID := make(map[string]bool, len(list))
	officialByID := make(map[string]Preset)
	proCount := 0

	for _, p := range list {
		if p.ID == "" || p.Name == "" || p.Note == "" {
			t.Errorf("preset %+v has empty ID, Name, or Note", p)
		}
		if !p.Builtin {
			t.Errorf("preset %q: Builtin = false, want true", p.ID)
		}
		if seenID[p.ID] {
			t.Errorf("duplicate builtin preset ID: %q", p.ID)
		}
		seenID[p.ID] = true

		normalized := p.Viewmodel.Clamp()
		if p.Viewmodel != normalized {
			t.Errorf("preset %q: Viewmodel %+v is not normalized (want %+v)", p.ID, p.Viewmodel, normalized)
		}

		switch p.Category {
		case PresetCategoryOfficial:
			officialByID[p.ID] = p
		case PresetCategoryPro:
			proCount++
		default:
			t.Errorf("preset %q: unexpected category %q", p.ID, p.Category)
		}
	}

	// 验证官方三档预设（Desktop / Couch / Classic）数值与 OfficialPreset 一致。
	wantOfficial := []struct {
		id        string
		presetPos int
	}{
		{"official-desktop", PresetPosDesktop},
		{"official-couch", PresetPosCouch},
		{"official-classic", PresetPosClassic},
	}
	for _, tc := range wantOfficial {
		p, ok := officialByID[tc.id]
		if !ok {
			t.Fatalf("missing official preset %q", tc.id)
		}
		wantVM, _ := OfficialPreset(tc.presetPos)
		if p.Viewmodel != wantVM {
			t.Errorf("official preset %q: got %+v, want %+v", tc.id, p.Viewmodel, wantVM)
		}
	}

	// 验证包含主流职业选手预设。
	if proCount < 6 {
		t.Errorf("pro preset count = %d, want >= 6", proCount)
	}
	for _, id := range []string{"pro-donk", "pro-zywoo", "pro-niko", "pro-monesy", "pro-s1mple", "pro-ropz"} {
		p, ok := FindBuiltinPreset(id)
		if !ok {
			t.Errorf("FindBuiltinPreset(%q) = false, want true", id)
			continue
		}
		if p.Category != PresetCategoryPro || !p.Builtin {
			t.Errorf("FindBuiltinPreset(%q) = %+v, want pro builtin", id, p)
		}
	}
}

func newTestPresetStore(t *testing.T) (*PresetStore, string) {
	t.Helper()
	path := filepath.Join(testutil.TempDir(t), "config", "viewmodel_presets.json")
	store, err := NewPresetStore(path)
	if err != nil {
		t.Fatalf("NewPresetStore(%q) failed: %v", path, err)
	}
	return store, path
}

func TestPresetStoreRejectsEmptyPath(t *testing.T) {
	if _, err := NewPresetStore("   "); err == nil {
		t.Fatal("NewPresetStore with blank path should return error")
	}
}

func TestPresetStoreListDefaultsAndFallbackOnMissingOrCorruptFile(t *testing.T) {
	wantBuiltins := len(BuiltinPresets())

	t.Run("missing file returns all builtins", func(t *testing.T) {
		store, _ := newTestPresetStore(t)
		got, err := store.List()
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if got == nil {
			t.Fatal("List() returned nil slice, want non-nil")
		}
		if len(got) != wantBuiltins {
			t.Fatalf("List() len = %d, want %d", len(got), wantBuiltins)
		}
	})

	t.Run("empty file falls back gracefully", func(t *testing.T) {
		path := filepath.Join(testutil.TempDir(t), "viewmodel_presets.json")
		if err := os.WriteFile(path, []byte("   \n"), 0o644); err != nil {
			t.Fatal(err)
		}
		store, err := NewPresetStore(path)
		if err != nil {
			t.Fatalf("NewPresetStore on empty file failed: %v", err)
		}
		got, err := store.List()
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if len(got) != wantBuiltins {
			t.Fatalf("List() len = %d, want %d", len(got), wantBuiltins)
		}
	})

	t.Run("corrupt JSON falls back gracefully", func(t *testing.T) {
		path := filepath.Join(testutil.TempDir(t), "viewmodel_presets.json")
		if err := os.WriteFile(path, []byte("{corrupt json"), 0o644); err != nil {
			t.Fatal(err)
		}
		store, err := NewPresetStore(path)
		if err != nil {
			t.Fatalf("NewPresetStore on corrupt file failed: %v", err)
		}
		got, err := store.List()
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if len(got) != wantBuiltins {
			t.Fatalf("List() len = %d, want %d", len(got), wantBuiltins)
		}
	})
}

func TestPresetStoreSaveUserPresetValidationOverwriteAndPersist(t *testing.T) {
	store, path := newTestPresetStore(t)

	if _, err := store.SaveUserPreset("   ", Default(), ""); err == nil {
		t.Fatal("SaveUserPreset with blank name should fail")
	}

	rawVM := Viewmodel{
		FOV:        99,
		OffsetX:    -3.5,
		OffsetY:    2.8,
		OffsetZ:    -2.5,
		PresetPos:  0,
		LeftHanded: true,
	}
	saved, err := store.SaveUserPreset("  我的拉枪  ", rawVM, "  左手专用  ")
	if err != nil {
		t.Fatalf("SaveUserPreset failed: %v", err)
	}
	if saved.ID == "" {
		t.Fatal("saved preset ID should not be empty")
	}
	if saved.Name != "我的拉枪" || saved.Note != "左手专用" {
		t.Errorf("trimmed fields mismatch: name=%q note=%q", saved.Name, saved.Note)
	}
	if saved.Category != PresetCategoryUser || saved.Builtin {
		t.Errorf("metadata mismatch: category=%q builtin=%v", saved.Category, saved.Builtin)
	}
	wantClamped := Viewmodel{
		FOV:        68,
		OffsetX:    -2.0,
		OffsetY:    2.0,
		OffsetZ:    -2.0,
		PresetPos:  0,
		LeftHanded: true,
	}
	if saved.Viewmodel != wantClamped {
		t.Errorf("Viewmodel = %+v, want %+v", saved.Viewmodel, wantClamped)
	}

	// 同名保存应覆盖原记录并保持稳定 ID，不产生重复条目。
	updatedVM := Viewmodel{FOV: 64, OffsetX: 1.5, OffsetY: 0.5, OffsetZ: -1.0, PresetPos: 0, LeftHanded: false}
	overwritten, err := store.SaveUserPreset("我的拉枪", updatedVM, "更新备注")
	if err != nil {
		t.Fatalf("SaveUserPreset overwrite failed: %v", err)
	}
	if overwritten.ID != saved.ID {
		t.Errorf("overwritten ID = %q, want stable ID %q", overwritten.ID, saved.ID)
	}
	if overwritten.Viewmodel != updatedVM || overwritten.Note != "更新备注" {
		t.Errorf("overwritten fields not updated: %+v", overwritten)
	}

	// 验证落盘并重开后仍存在且无重复。
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("preset file not persisted at %q: %v", path, err)
	}
	reopened, err := NewPresetStore(path)
	if err != nil {
		t.Fatalf("reopen store failed: %v", err)
	}
	list, err := reopened.List()
	if err != nil {
		t.Fatalf("List() failed: %v", err)
	}
	wantTotal := len(BuiltinPresets()) + 1
	if len(list) != wantTotal {
		t.Fatalf("reopened List() len = %d, want %d", len(list), wantTotal)
	}
	last := list[len(list)-1]
	if last.ID != saved.ID || last.Viewmodel != updatedVM || last.Note != "更新备注" {
		t.Errorf("reopened user preset mismatch: %+v", last)
	}
}

func TestPresetStoreDeleteUserPreset(t *testing.T) {
	store, path := newTestPresetStore(t)

	// 拒绝删除内置预设。
	if err := store.DeleteUserPreset("official-classic"); !errors.Is(err, ErrCannotDeleteBuiltin) {
		t.Fatalf("DeleteUserPreset(builtin) error = %v, want ErrCannotDeleteBuiltin", err)
	}
	if err := store.DeleteUserPreset("pro-donk"); !errors.Is(err, ErrCannotDeleteBuiltin) {
		t.Fatalf("DeleteUserPreset(pro builtin) error = %v, want ErrCannotDeleteBuiltin", err)
	}

	// 不存在的预设应报错。
	if err := store.DeleteUserPreset("user-nonexistent"); !errors.Is(err, ErrPresetNotFound) {
		t.Fatalf("DeleteUserPreset(missing) error = %v, want ErrPresetNotFound", err)
	}

	// 保存两个用户预设后删除其中一个。
	p1, err := store.SaveUserPreset("预设A", Default(), "A")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := store.SaveUserPreset("预设B", Default(), "B")
	if err != nil {
		t.Fatal(err)
	}

	if err := store.DeleteUserPreset(p1.ID); err != nil {
		t.Fatalf("DeleteUserPreset(%q) failed: %v", p1.ID, err)
	}
	if err := store.DeleteUserPreset(p1.ID); !errors.Is(err, ErrPresetNotFound) {
		t.Fatalf("second DeleteUserPreset(%q) error = %v, want ErrPresetNotFound", p1.ID, err)
	}

	// 验证重开后 p1 已删除、p2 仍在。
	reopened, err := NewPresetStore(path)
	if err != nil {
		t.Fatal(err)
	}
	list, err := reopened.List()
	if err != nil {
		t.Fatal(err)
	}
	wantTotal := len(BuiltinPresets()) + 1
	if len(list) != wantTotal {
		t.Fatalf("List() len = %d, want %d", len(list), wantTotal)
	}
	if list[len(list)-1].ID != p2.ID {
		t.Errorf("remaining user preset ID = %q, want %q", list[len(list)-1].ID, p2.ID)
	}
}

func TestPresetStoreHideAndRestoreBuiltinPresets(t *testing.T) {
	store, path := newTestPresetStore(t)
	totalBuiltins := len(BuiltinPresets())

	// 保存一个用户预设，验证隐藏/恢复内置预设不会影响它。
	userPreset, err := store.SaveUserPreset("我的配置", Default(), "保留项")
	if err != nil {
		t.Fatal(err)
	}

	// 仅允许隐藏内置预设：拒绝用户预设和未知 ID。
	if err := store.HideBuiltinPreset(userPreset.ID); !errors.Is(err, ErrNotBuiltinPreset) {
		t.Fatalf("HideBuiltinPreset(user) error = %v, want ErrNotBuiltinPreset", err)
	}
	if err := store.HideBuiltinPreset("pro-nonexistent"); !errors.Is(err, ErrNotBuiltinPreset) {
		t.Fatalf("HideBuiltinPreset(unknown) error = %v, want ErrNotBuiltinPreset", err)
	}

	// 隐藏两个内置预设（含重复隐藏幂等性验证）。
	if err := store.HideBuiltinPreset("pro-donk"); err != nil {
		t.Fatalf("HideBuiltinPreset(pro-donk) failed: %v", err)
	}
	if err := store.HideBuiltinPreset("pro-donk"); err != nil {
		t.Fatalf("idempotent HideBuiltinPreset(pro-donk) failed: %v", err)
	}
	if err := store.HideBuiltinPreset("official-couch"); err != nil {
		t.Fatalf("HideBuiltinPreset(official-couch) failed: %v", err)
	}

	// 重开后隐藏状态与用户预设均持久生效。
	reopened, err := NewPresetStore(path)
	if err != nil {
		t.Fatal(err)
	}
	list, err := reopened.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != totalBuiltins-2+1 {
		t.Fatalf("List() len = %d, want %d", len(list), totalBuiltins-2+1)
	}
	for _, p := range list {
		if p.ID == "pro-donk" || p.ID == "official-couch" {
			t.Errorf("hidden preset %q should not appear in List()", p.ID)
		}
	}
	hidden := reopened.HiddenBuiltinPresets()
	if len(hidden) != 2 {
		t.Fatalf("HiddenBuiltinPresets() len = %d, want 2", len(hidden))
	}

	// 一键恢复全部内置预设并验证持久化。
	if err := reopened.RestoreBuiltinPresets(); err != nil {
		t.Fatalf("RestoreBuiltinPresets() failed: %v", err)
	}
	reopenedAgain, err := NewPresetStore(path)
	if err != nil {
		t.Fatal(err)
	}
	restoredList, err := reopenedAgain.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(restoredList) != totalBuiltins+1 {
		t.Fatalf("after restore List() len = %d, want %d", len(restoredList), totalBuiltins+1)
	}
	if gotHidden := reopenedAgain.HiddenBuiltinPresets(); gotHidden == nil || len(gotHidden) != 0 {
		t.Errorf("HiddenBuiltinPresets() after restore = %#v, want non-nil empty slice", gotHidden)
	}
}

func TestPresetStoreListReturnsNonNilEmptySliceWhenAllHidden(t *testing.T) {
	store, _ := newTestPresetStore(t)
	for _, p := range BuiltinPresets() {
		if err := store.HideBuiltinPreset(p.ID); err != nil {
			t.Fatalf("HideBuiltinPreset(%q) failed: %v", p.ID, err)
		}
	}
	got, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if got == nil {
		t.Fatal("List() returned nil when all builtins hidden, want non-nil empty slice")
	}
	if len(got) != 0 {
		t.Fatalf("List() len = %d, want 0", len(got))
	}
}
