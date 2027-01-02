package viewmodel

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestParseVCFGConvars(t *testing.T) {
	vcfg := `// CS2 machine convars sample
"config"
{
	"bindings"
	{
		"w"		"+forward"
	}
	"convars"
	{
		"viewmodel_presetpos"		"0"
		"viewmodel_fov"				"60.000000"
		"viewmodel_fov$3"			"68.000000"
		"viewmodel_fov$1"			"54.000000"
		"ViewModel_Offset_X$2"		"2.500000"
		"cl_prefer_lefthanded"		"true"
		"weird_key$beta"			"keep"
	}
}
`
	got, err := ParseVCFGConvars(strings.NewReader(vcfg))
	if err != nil {
		t.Fatalf("ParseVCFGConvars returned error: %v", err)
	}

	checks := map[string]string{
		"viewmodel_presetpos":  "0",
		"viewmodel_fov":        "68.000000", // $3 wins over unsuffixed and $1 even when $1 appears later
		"viewmodel_offset_x":   "2.500000",
		"cl_prefer_lefthanded": "true",
		"weird_key$beta":       "keep", // non-digit suffix preserved
	}
	for k, want := range checks {
		if got[k] != want {
			t.Errorf("convars[%q] = %q, want %q", k, got[k], want)
		}
	}
	if _, exists := got["w"]; exists {
		t.Errorf("bindings key %q should not leak into convars", "w")
	}
}

func TestParseAutoexecOrderAndSyntax(t *testing.T) {
	t.Run("presetpos before custom overrides keeps custom offsets", func(t *testing.T) {
		cfg := "\ufeff// autoexec with BOM and comments\r\n" +
			"viewmodel_presetpos 1 // Desktop preset: fov=60, x=1, y=1, z=-1.5\r\n" +
			`viewmodel_offset_x "2.25"` + " // inline comment\r\n" +
			"viewmodel_offset_y -1.5; cl_prefer_lefthanded true\r\n"

		base := Default()
		got, found := applyAutoexec(base, cfg)
		got.Normalize()

		want := Viewmodel{
			FOV:        60,
			OffsetX:    2.25,
			OffsetY:    -1.5,
			OffsetZ:    -1.5,
			PresetPos:  1,
			LeftHanded: true,
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
		for _, k := range []string{KeyPresetPos, KeyOffsetX, KeyOffsetY, KeyLeftHanded} {
			if !found[k] {
				t.Errorf("expected key %q to be recorded as found in autoexec", k)
			}
		}
	})

	t.Run("presetpos 2 after custom overrides overwrites fov and offsets per CS2 semantics", func(t *testing.T) {
		cfg := `
viewmodel_fov 68
viewmodel_offset_x 2.5
viewmodel_offset_y 2.0
viewmodel_offset_z -1.0
cl_prefer_lefthanded 1
viewmodel_presetpos 2
`
		base := Default()
		got, _ := applyAutoexec(base, cfg)
		got.Normalize()

		// Couch preset (2): fov=54, x=0, y=0, z=-2; left_handed stays true
		want := Viewmodel{
			FOV:        54,
			OffsetX:    0,
			OffsetY:    0,
			OffsetZ:    -2,
			PresetPos:  2,
			LeftHanded: true,
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("presetpos 0 after custom overrides preserves custom values and supports false/0", func(t *testing.T) {
		cfg := `
viewmodel_fov "65"
viewmodel_offset_x "-2.5"
cl_prefer_lefthanded "false"
viewmodel_presetpos 0
`
		base := Default()
		base.LeftHanded = true
		got, _ := applyAutoexec(base, cfg)
		got.Normalize()

		want := Viewmodel{
			FOV:        65,
			OffsetX:    -2.0, // clamped from -2.5 to real limit -2.0
			OffsetY:    0,
			OffsetZ:    -1.5,
			PresetPos:  0,
			LeftHanded: false,
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestLoadEffectiveMissingAllFilesFallsBackToDefault(t *testing.T) {
	tmp := testutil.TempDir(t)
	res, err := LoadEffective(tmp, tmp, "123456")
	if err != nil {
		t.Fatalf("LoadEffective returned unexpected error: %v", err)
	}
	if res.Viewmodel != Default() {
		t.Errorf("Viewmodel = %+v, want Default %+v", res.Viewmodel, Default())
	}
	if res.FromAutoexec {
		t.Errorf("FromAutoexec = true, want false")
	}
	if res.AutoexecFoundKeys == nil || len(res.AutoexecFoundKeys) != 0 {
		t.Errorf("AutoexecFoundKeys = %#v, want empty non-nil slice", res.AutoexecFoundKeys)
	}
	for _, k := range AllKeys {
		if res.Sources[k] != SourceDefault {
			t.Errorf("Sources[%q] = %q, want %q", k, res.Sources[k], SourceDefault)
		}
	}
}

func TestLoadEffectiveFourLayerPrecedence(t *testing.T) {
	steamDir := testutil.TempDir(t)
	cs2Dir := testutil.TempDir(t)
	accountID := "987654321"
	localCfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")

	writeTestFile(t, filepath.Join(localCfgDir, "cs2_machine_convars.vcfg"), `"config"
{
	"convars"
	{
		"viewmodel_presetpos"	"0"
		"viewmodel_fov"			"60"
		"viewmodel_offset_x"	"1.0"
		"viewmodel_offset_y"	"1.0"
	}
}
`)
	writeTestFile(t, filepath.Join(localCfgDir, "cs2_user_convars_0_slot0.vcfg"), `"config"
{
	"convars"
	{
		"viewmodel_fov$2"		"65"
		"viewmodel_offset_x"	"-2.5"
		"cl_prefer_lefthanded"	"true"
	}
}
`)
	writeTestFile(t, filepath.Join(cs2Dir, "game", "csgo", "cfg", "autoexec.cfg"), `// player autoexec
viewmodel_offset_x "2.0"
`)

	res, err := LoadEffective(steamDir, cs2Dir, accountID)
	if err != nil {
		t.Fatalf("LoadEffective returned error: %v", err)
	}

	wantVM := Viewmodel{
		FOV:        65,
		OffsetX:    2.0,
		OffsetY:    1.0,
		OffsetZ:    -1.5,
		PresetPos:  0,
		LeftHanded: true,
	}
	if res.Viewmodel != wantVM {
		t.Errorf("Viewmodel = %+v, want %+v", res.Viewmodel, wantVM)
	}

	wantSources := map[string]string{
		KeyFOV:        SourceUserConvars,
		KeyOffsetX:    SourceAutoexec,
		KeyOffsetY:    SourceMachineConvars,
		KeyOffsetZ:    SourceDefault,
		KeyPresetPos:  SourceMachineConvars,
		KeyLeftHanded: SourceUserConvars,
	}
	if !reflect.DeepEqual(res.Sources, wantSources) {
		t.Errorf("Sources = %+v, want %+v", res.Sources, wantSources)
	}
	if !res.FromAutoexec {
		t.Errorf("FromAutoexec = false, want true")
	}
	wantFound := []string{KeyOffsetX}
	if !reflect.DeepEqual(res.AutoexecFoundKeys, wantFound) {
		t.Errorf("AutoexecFoundKeys = %v, want %v", res.AutoexecFoundKeys, wantFound)
	}
}

func TestLoadEffectiveMachineOnlyAndPresetPosExpansion(t *testing.T) {
	steamDir := testutil.TempDir(t)
	accountID := "555"
	localCfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")

	writeTestFile(t, filepath.Join(localCfgDir, "cs2_machine_convars.vcfg"), `"config"
{
	"convars"
	{
		"viewmodel_presetpos"	"2"
	}
}
`)

	res, err := LoadEffective(steamDir, "", accountID)
	if err != nil {
		t.Fatalf("LoadEffective returned error: %v", err)
	}

	wantVM := Viewmodel{
		FOV:        54,
		OffsetX:    0,
		OffsetY:    0,
		OffsetZ:    -2,
		PresetPos:  2,
		LeftHanded: false,
	}
	if res.Viewmodel != wantVM {
		t.Errorf("Viewmodel = %+v, want %+v", res.Viewmodel, wantVM)
	}
	for _, k := range []string{KeyPresetPos, KeyFOV, KeyOffsetX, KeyOffsetY, KeyOffsetZ} {
		if res.Sources[k] != SourceMachineConvars {
			t.Errorf("Sources[%q] = %q, want %q", k, res.Sources[k], SourceMachineConvars)
		}
	}
	if res.Sources[KeyLeftHanded] != SourceDefault {
		t.Errorf("Sources[%q] = %q, want %q", KeyLeftHanded, res.Sources[KeyLeftHanded], SourceDefault)
	}
}

func TestLoadEffectiveAutoexecPresetPosOverridesUserConvarsAndAcceptsDirectCFGDir(t *testing.T) {
	steamDir := testutil.TempDir(t)
	cfgDir := filepath.Join(testutil.TempDir(t), "game", "csgo", "cfg")
	accountID := "777"
	localCfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")

	writeTestFile(t, filepath.Join(localCfgDir, "cs2_user_convars_0_slot0.vcfg"), `"config"
{
	"convars"
	{
		"viewmodel_fov"			"68"
		"viewmodel_offset_x"	"2.5"
		"cl_prefer_lefthanded"	"1"
	}
}
`)
	writeTestFile(t, filepath.Join(cfgDir, "autoexec.cfg"), `viewmodel_presetpos 1`)

	// Pass cfgDir directly as cs2Path (e.g. from GetCS2CFGPath())
	res, err := LoadEffective(steamDir, cfgDir, accountID)
	if err != nil {
		t.Fatalf("LoadEffective returned error: %v", err)
	}

	wantVM := Viewmodel{
		FOV:        60,
		OffsetX:    1,
		OffsetY:    1,
		OffsetZ:    -1.5,
		PresetPos:  1,
		LeftHanded: true,
	}
	if res.Viewmodel != wantVM {
		t.Errorf("Viewmodel = %+v, want %+v", res.Viewmodel, wantVM)
	}
	for _, k := range []string{KeyPresetPos, KeyFOV, KeyOffsetX, KeyOffsetY, KeyOffsetZ} {
		if res.Sources[k] != SourceAutoexec {
			t.Errorf("Sources[%q] = %q, want %q", k, res.Sources[k], SourceAutoexec)
		}
	}
	if res.Sources[KeyLeftHanded] != SourceUserConvars {
		t.Errorf("Sources[%q] = %q, want %q", KeyLeftHanded, res.Sources[KeyLeftHanded], SourceUserConvars)
	}
	if !res.FromAutoexec {
		t.Errorf("FromAutoexec = false, want true")
	}
	if !reflect.DeepEqual(res.AutoexecFoundKeys, []string{KeyPresetPos}) {
		t.Errorf("AutoexecFoundKeys = %v, want [%s]", res.AutoexecFoundKeys, KeyPresetPos)
	}
}
