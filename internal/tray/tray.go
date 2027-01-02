package tray

import (
	"encoding/binary"
	"strings"
)

const (
	mfString    = 0x00000000
	mfGrayed    = 0x00000001
	mfChecked   = 0x00000008
	mfPopup     = 0x00000010
	mfSeparator = 0x00000800

	dynamicMenuIDStart uintptr = 2001
)

// MenuItem describes a single entry in the native system tray context menu.
type MenuItem struct {
	Label     string
	Disabled  bool
	Checked   bool
	Separator bool
	SubMenu   []MenuItem
	OnClick   func()
}

// Options configures the native system tray icon and its callbacks.
type Options struct {
	Tooltip      string
	IconBytes    []byte
	OnShow       func()
	OnQuit       func()
	MenuProvider func() []MenuItem
}

// Controller manages an active system tray icon lifecycle.
type Controller interface {
	Stop()
}

func defaultMenuItems(opts Options) []MenuItem {
	return []MenuItem{
		{Label: "显示主窗口", OnClick: opts.OnShow},
		{Separator: true},
		{Label: "退出程序", OnClick: opts.OnQuit},
	}
}

// resolveMenuItems returns dynamic items from opts.MenuProvider when configured
// and non-empty, falling back to the legacy show/quit menu for backward compatibility.
func resolveMenuItems(opts Options) []MenuItem {
	if opts.MenuProvider != nil {
		if items := opts.MenuProvider(); len(items) > 0 {
			return items
		}
	}
	return defaultMenuItems(opts)
}

func menuItemFlags(item MenuItem) uintptr {
	if item.Separator {
		return mfSeparator
	}
	var flags uintptr = mfString
	if len(item.SubMenu) > 0 {
		flags |= mfPopup
	}
	if item.Disabled {
		flags |= mfGrayed
	}
	if item.Checked {
		flags |= mfChecked
	}
	return flags
}

// escapeWin32MenuLabel doubles '&' characters so Win32 AppendMenuW displays them
// literally instead of turning the next character into a mnemonic underline.
func escapeWin32MenuLabel(label string) string {
	return strings.ReplaceAll(label, "&", "&&")
}

type menuDispatchTable struct {
	nextID    uintptr
	callbacks map[uintptr]func()
}

func newMenuDispatchTable() *menuDispatchTable {
	return &menuDispatchTable{
		nextID:    dynamicMenuIDStart,
		callbacks: make(map[uintptr]func()),
	}
}

func (d *menuDispatchTable) register(item MenuItem) uintptr {
	id := d.nextID
	d.nextID++
	if !item.Disabled && item.OnClick != nil {
		d.callbacks[id] = item.OnClick
	}
	return id
}

func (d *menuDispatchTable) lookup(cmd uintptr) func() {
	if d == nil || cmd == 0 {
		return nil
	}
	return d.callbacks[cmd]
}

// extractBestICOEntry parses a standard Windows .ico container and returns the
// raw image payload (BMP DIB or PNG) whose dimension best matches desiredSize.
func extractBestICOEntry(icoBytes []byte, desiredSize int) []byte {
	if len(icoBytes) < 6 {
		return nil
	}
	reserved := binary.LittleEndian.Uint16(icoBytes[0:2])
	imgType := binary.LittleEndian.Uint16(icoBytes[2:4])
	count := int(binary.LittleEndian.Uint16(icoBytes[4:6]))
	if reserved != 0 || imgType != 1 || count <= 0 {
		return nil
	}
	if len(icoBytes) < 6+count*16 {
		return nil
	}
	if desiredSize <= 0 {
		desiredSize = 32
	}

	bestIdx := -1
	bestScore := int(^uint(0) >> 1)

	for i := 0; i < count; i++ {
		off := 6 + i*16
		w := int(icoBytes[off])
		if w == 0 {
			w = 256
		}
		h := int(icoBytes[off+1])
		if h == 0 {
			h = 256
		}
		size := binary.LittleEndian.Uint32(icoBytes[off+8 : off+12])
		imgOffset := binary.LittleEndian.Uint32(icoBytes[off+12 : off+16])
		if size == 0 || uint64(imgOffset)+uint64(size) > uint64(len(icoBytes)) {
			continue
		}

		dim := w
		if h < dim {
			dim = h
		}
		diff := dim - desiredSize
		if diff < 0 {
			// Slightly penalize upscaling compared to downscaling.
			diff = (-diff)*2 + 1
		}
		if diff < bestScore {
			bestScore = diff
			bestIdx = i
		}
	}

	if bestIdx < 0 {
		return nil
	}
	off := 6 + bestIdx*16
	size := binary.LittleEndian.Uint32(icoBytes[off+8 : off+12])
	imgOffset := binary.LittleEndian.Uint32(icoBytes[off+12 : off+16])
	return icoBytes[imgOffset : imgOffset+size]
}
