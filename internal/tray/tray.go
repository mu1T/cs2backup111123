package tray

import "encoding/binary"

// Options configures the native system tray icon and its callbacks.
type Options struct {
	Tooltip   string
	IconBytes []byte
	OnShow    func()
	OnQuit    func()
}

// Controller manages an active system tray icon lifecycle.
type Controller interface {
	Stop()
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
