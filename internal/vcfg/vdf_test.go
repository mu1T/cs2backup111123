package vcfg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestStripVersionSuffix(t *testing.T) {
	tests := []struct {
		raw       string
		canonical string
		ver       int
		hasVer    bool
	}{
		{raw: "sensitivity", canonical: "sensitivity", ver: -1, hasVer: false},
		{raw: "hud_scaling$0", canonical: "hud_scaling", ver: 0, hasVer: true},
		{raw: "hud_scaling$3", canonical: "hud_scaling", ver: 3, hasVer: true},
		{raw: "ViewModel_FOV$12", canonical: "ViewModel_FOV", ver: 12, hasVer: true},
		{raw: "weird_key$beta", canonical: "weird_key$beta", ver: -1, hasVer: false},
		{raw: "$3", canonical: "$3", ver: -1, hasVer: false},
		{raw: "trailing$", canonical: "trailing$", ver: -1, hasVer: false},
	}

	for _, tc := range tests {
		gotCanon, gotVer, gotHas := StripVersionSuffix(tc.raw)
		if gotCanon != tc.canonical || gotVer != tc.ver || gotHas != tc.hasVer {
			t.Errorf("StripVersionSuffix(%q) = (%q, %d, %v), want (%q, %d, %v)",
				tc.raw, gotCanon, gotVer, gotHas, tc.canonical, tc.ver, tc.hasVer)
		}
	}
}

func TestParseVCFG_VersionPrecedenceAndSections(t *testing.T) {
	raw := "\xef\xbb\xbf" + `// CS2 mixed vcfg
"config"
{
	"bindings"
	{
		"SPACE"		"<unbound>"
		"MWHEELDOWN"	"+jump"
	}
	"analogbindings"
	{
		"X_AXIS"	"rightleft"
	}
	"convars"
	{
		"viewmodel_fov"			"60.000000"
		"viewmodel_fov$0"		"62.000000"
		"viewmodel_fov$3"		"68.000000"
		"viewmodel_fov$1"		"54.000000"
		"sensitivity"			"1.0"
		"sensitivity"			"1.25"
		"hud_scaling$2"			"0.85"
		"hud_scaling"			"0.50"
		"weird_key$beta"		"keep"
		"nested_ignored"
		{
			"inner_key"			"should_not_leak"
		}
	}
}
`
	if !HasUTF8BOM([]byte(raw)) {
		t.Fatalf("HasUTF8BOM = false, want true")
	}

	parsed, err := ParseVCFGReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseVCFGReader error: %v", err)
	}

	// $3 beats unsuffixed, $0, and later $1
	fov := parsed.Convars["viewmodel_fov"]
	if fov.Value != "68.000000" || fov.RawKey != "viewmodel_fov$3" || fov.Version != 3 || !fov.HasVersion {
		t.Errorf("viewmodel_fov = %+v, want Value=68.000000 RawKey=viewmodel_fov$3 Version=3 HasVersion=true", fov)
	}

	// Later unversioned beats earlier unversioned
	sens := parsed.Convars["sensitivity"]
	if sens.Value != "1.25" || sens.RawKey != "sensitivity" || sens.Version != -1 || sens.HasVersion {
		t.Errorf("sensitivity = %+v, want Value=1.25 RawKey=sensitivity Version=-1 HasVersion=false", sens)
	}

	// Versioned $2 beats later unversioned
	hud := parsed.Convars["hud_scaling"]
	if hud.Value != "0.85" || hud.RawKey != "hud_scaling$2" || hud.Version != 2 || !hud.HasVersion {
		t.Errorf("hud_scaling = %+v, want Value=0.85 RawKey=hud_scaling$2 Version=2 HasVersion=true", hud)
	}

	// Non-numeric suffix preserved intact
	if got := parsed.Convars["weird_key$beta"].Value; got != "keep" {
		t.Errorf("weird_key$beta = %q, want keep", got)
	}

	// Nested sub-blocks inside convars must not leak
	if _, leaked := parsed.Convars["inner_key"]; leaked {
		t.Errorf("nested block key leaked into convars")
	}

	// Bindings & analogbindings separated
	if parsed.Bindings["SPACE"] != "<unbound>" || parsed.Bindings["MWHEELDOWN"] != "+jump" {
		t.Errorf("unexpected bindings: %+v", parsed.Bindings)
	}
	if parsed.AnalogBindings["X_AXIS"] != "rightleft" {
		t.Errorf("unexpected analogbindings: %+v", parsed.AnalogBindings)
	}
}

func TestParseVCFG_VersionZeroBeatsUnversioned(t *testing.T) {
	raw := `"config"
{
	"convars"
	{
		"volume"	"0.5"
		"volume$0"	"0.8"
	}
}
`
	parsed := ParseVCFG([]byte(raw))
	got := parsed.Convars["volume"]
	if got.Value != "0.8" || got.RawKey != "volume$0" || got.Version != 0 || !got.HasVersion {
		t.Fatalf("volume = %+v, want Value=0.8 RawKey=volume$0 Version=0 HasVersion=true", got)
	}
}

func TestParseVCFGFile_MissingReturnsNotExist(t *testing.T) {
	tmp := testutil.TempDir(t)
	_, err := ParseVCFGFile(filepath.Join(tmp, "missing.vcfg"))
	if !os.IsNotExist(err) {
		t.Fatalf("expected os.IsNotExist, got %v", err)
	}
}
