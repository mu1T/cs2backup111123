package vcfg

import (
	"testing"
)

func TestDiffVCFG_ConvarsVersionSuffixAndBindings(t *testing.T) {
	oldVCFG := []byte(`"config"
{
	"bindings"
	{
		"SPACE"		"+jump"
		"F"		"+lookatweapon"
	}
	"convars"
	{
		"sensitivity"		"1.25"
		"hud_scaling$3"		"0.85"
		"volume"		"0.5"
	}
}`)

	newVCFG := []byte(`"config"
{
	"bindings"
	{
		"SPACE"		"<unbound>"
		"F"		"+lookatweapon"
		"MWHEELDOWN"		"+jump"
	}
	"convars"
	{
		"sensitivity"		"1.50"
		"hud_scaling$3"		"0.95"
		"cl_showloadout"		"1"
	}
}`)

	changes := DiffVCFG(oldVCFG, newVCFG, "local/cfg/cs2_user_convars_0_slot0.vcfg")
	if len(changes) == 0 {
		t.Fatalf("expected changes, got none")
	}

	byKey := make(map[string]struct {
		action string
		oldVal string
		newVal string
		note   string
	})
	for _, c := range changes {
		byKey[c.Key] = struct {
			action string
			oldVal string
			newVal string
			note   string
		}{c.Action, c.OldValue, c.NewValue, c.Note}
	}

	if got, ok := byKey["bind SPACE"]; !ok || got.action != "replace" || got.oldVal != "+jump" || got.newVal != "<unbound>" {
		t.Fatalf("unexpected SPACE bind change: %+v", got)
	}
	if got, ok := byKey["bind MWHEELDOWN"]; !ok || got.action != "add" || got.newVal != "+jump" {
		t.Fatalf("unexpected MWHEELDOWN bind change: %+v", got)
	}
	if got, ok := byKey["sensitivity"]; !ok || got.action != "replace" || got.oldVal != "1.25" || got.newVal != "1.50" {
		t.Fatalf("unexpected sensitivity change: %+v", got)
	}
	if got, ok := byKey["hud_scaling"]; !ok || got.action != "replace" || got.oldVal != "0.85" || got.newVal != "0.95" {
		t.Fatalf("unexpected hud_scaling$3 change: %+v", got)
	}
	if got, ok := byKey["volume"]; !ok || got.action != "remove" || got.oldVal != "0.5" {
		t.Fatalf("unexpected volume removal: %+v", got)
	}
	if got, ok := byKey["cl_showloadout"]; !ok || got.action != "add" || got.newVal != "1" {
		t.Fatalf("unexpected cl_showloadout add: %+v", got)
	}
}

func TestDiffCFGText_BindsAliasesAndConvars(t *testing.T) {
	oldCFG := []byte(`// user autoexec
sensitivity 1.2
bind "c" "+jumpthrow"
alias "+jumpthrow" "+jump; -attack"
exec old_prac.cfg
`)

	newCFG := []byte(`sensitivity 1.35; cl_radar_scale 0.45
bind "c" "+jump; +throwaction"
unbind "h"
alias "+jumpthrow" "+jump"
`)

	changes := DiffCFGText(oldCFG, newCFG, "autoexec.cfg")
	byKey := make(map[string]string)
	for _, c := range changes {
		byKey[c.Action+":"+c.Key] = c.OldValue + "->" + c.NewValue
	}

	if byKey["replace:sensitivity"] != "1.2->1.35" {
		t.Fatalf("expected sensitivity 1.2->1.35, got %v", byKey)
	}
	if byKey["add:cl_radar_scale"] != "->0.45" {
		t.Fatalf("expected cl_radar_scale add, got %v", byKey)
	}
	if byKey["replace:bind c"] != "+jumpthrow->+jump; +throwaction" {
		t.Fatalf("expected bind c change, got %v", byKey)
	}
	if byKey["add:bind h"] != "-><unbound>" {
		t.Fatalf("expected unbind h change, got %v", byKey)
	}
	if byKey["replace:alias +jumpthrow"] != "+jump; -attack->+jump" {
		t.Fatalf("expected alias +jumpthrow change, got %v", byKey)
	}
	if byKey["remove:exec old_prac.cfg"] != "启用->" {
		t.Fatalf("expected exec removal, got %v", byKey)
	}
}

func TestParseVCFG_SkipsUTF8BOM(t *testing.T) {
	bomContent := "\xef\xbb\xbf" + `"config"
{
	"convars"
	{
		"sensitivity" "1.45"
	}
}
`
	parsed := ParseVCFG([]byte(bomContent))
	if got := parsed.Convars["sensitivity"]; got.Value != "1.45" {
		t.Fatalf("sensitivity = %q, want 1.45", got.Value)
	}
}
