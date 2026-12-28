package vcfg

import (
	"reflect"
	"testing"
)

func TestParseLaunchOptions_FlagsExecsConvarsAndAutoexecDetection(t *testing.T) {
	raw := `-novid -freq 240 -tickrate 128 +exec "AUTOEXEC.CFG" +exec prac/nades +fps_max 400 +viewmodel_offset_z -1.5 +rate "786432" -high`
	parsed := ParseLaunchOptions(raw)

	if parsed.Raw != raw {
		t.Errorf("Raw = %q, want %q", parsed.Raw, raw)
	}
	if !parsed.HasAutoexec {
		t.Errorf("HasAutoexec = false, want true")
	}

	wantFlags := []LaunchFlag{
		{Name: "novid", Raw: "-novid", Value: ""},
		{Name: "freq", Raw: "-freq", Value: "240"},
		{Name: "tickrate", Raw: "-tickrate", Value: "128"},
		{Name: "high", Raw: "-high", Value: ""},
	}
	if !reflect.DeepEqual(parsed.Flags, wantFlags) {
		t.Errorf("Flags = %+v, want %+v", parsed.Flags, wantFlags)
	}

	wantExecs := []LaunchExec{
		{Target: "AUTOEXEC.CFG"},
		{Target: "prac/nades"},
	}
	if !reflect.DeepEqual(parsed.Execs, wantExecs) {
		t.Errorf("Execs = %+v, want %+v", parsed.Execs, wantExecs)
	}

	wantConvars := []LaunchConvar{
		{Name: "fps_max", Value: "400"},
		{Name: "viewmodel_offset_z", Value: "-1.5"},
		{Name: "rate", Value: "786432"},
	}
	if !reflect.DeepEqual(parsed.Convars, wantConvars) {
		t.Errorf("Convars = %+v, want %+v", parsed.Convars, wantConvars)
	}
}

func TestParseLaunchOptions_AutoexecVariantsAndEmpty(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"", false},
		{"-freq 240 +fps_max 0", false},
		{"+exec autoexec", true},
		{"+exec autoexec.cfg", true},
		{"+exec ./autoexec.cfg", true},
		{"+exec custom_autoexec.cfg", false},
		{"+execifexists autoexec", true},
	}

	for _, tc := range cases {
		got := ParseLaunchOptions(tc.raw)
		if got.HasAutoexec != tc.want {
			t.Errorf("ParseLaunchOptions(%q).HasAutoexec = %v, want %v", tc.raw, got.HasAutoexec, tc.want)
		}
		if got.Flags == nil || got.Execs == nil || got.Convars == nil {
			t.Errorf("ParseLaunchOptions(%q) returned nil slice(s)", tc.raw)
		}
	}
}
