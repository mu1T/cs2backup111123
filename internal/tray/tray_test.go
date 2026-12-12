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
