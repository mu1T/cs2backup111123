package steam

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"cs2backup/internal/testutil"
)

func TestStartSteamWithOptions_CS2ServerModes(t *testing.T) {
	steamDir := testutil.TempDir(t)
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}

	var gotArgs []string
	restore := SetProcessStarterForTesting(func(_ string, args ...string) error {
		gotArgs = append([]string(nil), args...)
		return nil
	})
	defer restore()

	// 1. Launch CS2 on PerfectWorld (国服)
	if err := StartSteamWithOptions(steamDir, true, "perfectworld"); err != nil {
		t.Fatalf("perfectworld failed: %v", err)
	}
	if !reflect.DeepEqual(gotArgs, []string{"-applaunch", "730", "-perfectworld"}) {
		t.Fatalf("unexpected args for perfectworld: %v", gotArgs)
	}

	// 2. Launch CS2 on Worldwide (国际服)
	if err := StartSteamWithOptions(steamDir, true, "worldwide"); err != nil {
		t.Fatalf("worldwide failed: %v", err)
	}
	if !reflect.DeepEqual(gotArgs, []string{"-applaunch", "730", "-worldwide"}) {
		t.Fatalf("unexpected args for worldwide: %v", gotArgs)
	}

	// 3. Launch CS2 respecting account launch options
	if err := StartSteamWithOptions(steamDir, true, ""); err != nil {
		t.Fatalf("default server mode failed: %v", err)
	}
	if !reflect.DeepEqual(gotArgs, []string{"-applaunch", "730"}) {
		t.Fatalf("unexpected args for default: %v", gotArgs)
	}

	// 4. Reject invalid server mode
	if err := StartSteamWithOptions(steamDir, true, "invalid_server"); err == nil {
		t.Fatalf("expected error for unsupported server mode")
	}
}
