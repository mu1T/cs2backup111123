package tray

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func buildTestICO(entries []struct {
	dim  byte
	data []byte
}) []byte {
	headerLen := 6 + len(entries)*16
	out := make([]byte, headerLen)
	binary.LittleEndian.PutUint16(out[0:2], 0)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint16(out[4:6], uint16(len(entries)))

	offset := uint32(headerLen)
	for i, e := range entries {
		pos := 6 + i*16
		out[pos] = e.dim
		out[pos+1] = e.dim
		binary.LittleEndian.PutUint32(out[pos+8:pos+12], uint32(len(e.data)))
		binary.LittleEndian.PutUint32(out[pos+12:pos+16], offset)
		out = append(out, e.data...)
		offset += uint32(len(e.data))
	}
	return out
}

func TestExtractBestICOEntry(t *testing.T) {
	ico := buildTestICO([]struct {
		dim  byte
		data []byte
	}{
		{dim: 16, data: []byte("icon16")},
		{dim: 32, data: []byte("icon32")},
		{dim: 128, data: []byte("icon128")},
	})

	if got := string(extractBestICOEntry(ico, 16)); got != "icon16" {
		t.Errorf("desired 16 => %q, want icon16", got)
	}
	if got := string(extractBestICOEntry(ico, 24)); got != "icon32" {
		t.Errorf("desired 24 => %q, want icon32 (prefer downscale over upscale)", got)
	}
	if got := extractBestICOEntry([]byte("not-an-ico"), 16); got != nil {
		t.Errorf("expected nil for invalid ico, got %v", got)
	}
}

func TestExtractBestICOEntry_RealAppIcon(t *testing.T) {
	icoPath := filepath.Join("..", "..", "img", "app_icon.ico")
	data, err := os.ReadFile(icoPath)
	if err != nil {
		t.Skipf("app_icon.ico not present at %s: %v", icoPath, err)
	}
	payload := extractBestICOEntry(data, 16)
	if len(payload) == 0 {
		t.Fatalf("expected non-empty payload extracted from app_icon.ico")
	}
}

func TestResolveMenuItems_BackwardCompatibility(t *testing.T) {
	showCalled := false
	quitCalled := false

	items := resolveMenuItems(Options{
		OnShow: func() { showCalled = true },
		OnQuit: func() { quitCalled = true },
	})

	if len(items) != 3 {
		t.Fatalf("expected 3 legacy menu items, got %d", len(items))
	}
	if items[0].Label != "显示主窗口" || items[0].Separator || items[0].Disabled {
		t.Fatalf("unexpected first legacy item: %+v", items[0])
	}
	if !items[1].Separator {
		t.Fatalf("expected separator at index 1, got %+v", items[1])
	}
	if items[2].Label != "退出程序" || items[2].Separator || items[2].Disabled {
		t.Fatalf("unexpected third legacy item: %+v", items[2])
	}

	dispatch := newMenuDispatchTable()
	showID := dispatch.register(items[0])
	quitID := dispatch.register(items[2])

	if fn := dispatch.lookup(showID); fn == nil {
		t.Fatal("expected callback for show item")
	} else {
		fn()
	}
	if fn := dispatch.lookup(quitID); fn == nil {
		t.Fatal("expected callback for quit item")
	} else {
		fn()
	}

	if !showCalled || !quitCalled {
		t.Fatalf("expected showCalled=%v quitCalled=%v both true", showCalled, quitCalled)
	}
}

func TestResolveMenuItems_DynamicProviderAndFallback(t *testing.T) {
	// Empty dynamic provider falls back to legacy menu so user is never stranded.
	fallback := resolveMenuItems(Options{
		MenuProvider: func() []MenuItem { return nil },
	})
	if len(fallback) != 3 || fallback[0].Label != "显示主窗口" || fallback[2].Label != "退出程序" {
		t.Fatalf("expected fallback to legacy menu when provider returns empty, got %+v", fallback)
	}

	subClicked := false
	items := resolveMenuItems(Options{
		MenuProvider: func() []MenuItem {
			return []MenuItem{
				{Label: "显示主窗口"},
				{
					Label: "快捷切换账号",
					SubMenu: []MenuItem{
						{Label: "Active", Checked: true, Disabled: true, OnClick: func() { t.Error("disabled item must not run") }},
						{Label: "Alt & 2", OnClick: func() { subClicked = true }},
					},
				},
			}
		},
	})
	if len(items) != 2 || len(items[1].SubMenu) != 2 {
		t.Fatalf("unexpected dynamic menu structure: %+v", items)
	}

	dispatch := newMenuDispatchTable()
	disabledID := dispatch.register(items[1].SubMenu[0])
	enabledID := dispatch.register(items[1].SubMenu[1])

	if dispatch.lookup(0) != nil {
		t.Error("cmdID 0 must resolve to nil")
	}
	if dispatch.lookup(disabledID) != nil {
		t.Error("disabled menu item must not register clickable callback")
	}
	if fn := dispatch.lookup(enabledID); fn == nil {
		t.Fatal("expected callback for enabled submenu item")
	} else {
		fn()
	}
	if !subClicked {
		t.Error("expected submenu callback to execute")
	}
}

func TestMenuItemFlagsAndLabelEscaping(t *testing.T) {
	if got := menuItemFlags(MenuItem{Separator: true}); got != mfSeparator {
		t.Errorf("separator flags = 0x%x, want 0x%x", got, mfSeparator)
	}
	if got := menuItemFlags(MenuItem{Label: "Normal"}); got != mfString {
		t.Errorf("normal flags = 0x%x, want 0x%x", got, mfString)
	}
	wantActive := uintptr(mfString | mfGrayed | mfChecked)
	if got := menuItemFlags(MenuItem{Label: "Active", Disabled: true, Checked: true}); got != wantActive {
		t.Errorf("disabled+checked flags = 0x%x, want 0x%x", got, wantActive)
	}
	wantSub := uintptr(mfPopup)
	if got := menuItemFlags(MenuItem{Label: "Sub", SubMenu: []MenuItem{{Label: "Child"}}}); got != wantSub {
		t.Errorf("submenu flags = 0x%x, want 0x%x", got, wantSub)
	}
	wantDisabledSub := uintptr(mfPopup | mfGrayed)
	if got := menuItemFlags(MenuItem{Label: "Sub", Disabled: true, SubMenu: []MenuItem{{Label: "Child"}}}); got != wantDisabledSub {
		t.Errorf("disabled submenu flags = 0x%x, want 0x%x", got, wantDisabledSub)
	}
	if got := escapeWin32MenuLabel("Tom & Jerry & Co"); got != "Tom && Jerry && Co" {
		t.Errorf("escapeWin32MenuLabel = %q, want %q", got, "Tom && Jerry && Co")
	}
}

func TestBuildPopupMenu_RecursiveSubMenuAndDisabledPropagation(t *testing.T) {
	var calls []string
	items := []MenuItem{
		{Label: "显示主窗口", OnClick: func() { calls = append(calls, "show") }},
		{Separator: true},
		{
			Label: "快捷切换账号",
			SubMenu: []MenuItem{
				{Label: "Main [当前]", Checked: true, Disabled: true, OnClick: func() { calls = append(calls, "active-should-not-run") }},
				{Label: "Smurf & 1", OnClick: func() { calls = append(calls, "smurf1") }},
				{
					Label: "Nested",
					SubMenu: []MenuItem{
						{Label: "Deep", OnClick: func() { calls = append(calls, "deep") }},
					},
				},
			},
		},
		{
			Label:    "Disabled Group",
			Disabled: true,
			SubMenu: []MenuItem{
				{Label: "Child Under Disabled", OnClick: func() { calls = append(calls, "disabled-child") }},
			},
		},
		{Separator: true},
		{Label: "退出程序", OnClick: func() { calls = append(calls, "quit") }},
	}

	dispatch, err := buildPopupMenuForTest(items)
	if err != nil {
		t.Fatalf("buildPopupMenuForTest failed: %v", err)
	}

	// Only 4 enabled clickable leaves should be registered: show, smurf1, deep, quit.
	if len(dispatch.callbacks) != 4 {
		t.Fatalf("expected 4 registered clickable callbacks, got %d", len(dispatch.callbacks))
	}

	for id := dynamicMenuIDStart; id < dispatch.nextID; id++ {
		if fn := dispatch.lookup(id); fn != nil {
			fn()
		}
	}

	want := []string{"show", "smurf1", "deep", "quit"}
	if len(calls) != len(want) {
		t.Fatalf("dispatched calls = %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("calls[%d] = %q, want %q", i, calls[i], want[i])
		}
	}
}
