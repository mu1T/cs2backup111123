package vcfg

import "testing"

func TestDetectRestrictedMultiInputValve24Actions(t *testing.T) {
	// Jumpthrow (+jump + -attack) -> flagged
	if got := DetectRestrictedMultiInput(map[string]bool{"+jump": true, "-attack": true}); len(got) != 2 {
		t.Fatalf("expected jumpthrow multi-input hit, got %v", got)
	}
	// Crouch-jump (+duck + +jump) -> flagged under Valve 24-action rule
	if got := DetectRestrictedMultiInput(map[string]bool{"+duck": true, "+jump": true}); len(got) != 2 {
		t.Fatalf("expected crouch-jump multi-input hit, got %v", got)
	}
	// Run-throw (+forward + +jump + -attack) -> 3 distinct base actions
	if got := DetectRestrictedMultiInput(map[string]bool{"+forward": true, "+jump": true, "-attack": true}); len(got) != 3 {
		t.Fatalf("expected 3 restricted actions, got %v", got)
	}

	// Same base action press + release (`+duck; -duck`) -> 1 distinct action, NOT multi-input
	if got := DetectRestrictedMultiInput(map[string]bool{"+duck": true, "-duck": true}); len(got) != 0 {
		t.Fatalf("expected +duck/-duck not to trigger multi-input, got %v", got)
	}
	// Single restricted action + non-restricted UI/slot command -> NOT multi-input
	if got := DetectRestrictedMultiInput(map[string]bool{"+reload": true, "slot3": true, "+lookatweapon": true}); len(got) != 0 {
		t.Fatalf("expected single restricted + slot3/+lookatweapon to pass, got %v", got)
	}
	// Benign QoL commands -> NOT multi-input
	if got := DetectRestrictedMultiInput(map[string]bool{"cl_radar_scale": true, "snd_voipvolume": true, "playvol": true}); len(got) != 0 {
		t.Fatalf("expected QoL commands to pass, got %v", got)
	}
}

func TestCheckActionComplianceCycleSafeAndSOCD(t *testing.T) {
	aliases := map[string]AliasEntry{
		"a":       {Name: "a", Body: "b"},
		"b":       {Name: "b", Body: "a"},
		"+null_l": {Name: "+null_l", Body: "-right; +left"},
		"prac":    {Name: "prac", Body: "exec_async smoke.cfg"},
	}

	// Cyclic alias does not hang
	if issues := CheckActionCompliance("a", aliases); len(issues) != 0 {
		t.Fatalf("expected cyclic benign alias to terminate cleanly with 0 compliance issues, got %+v", issues)
	}

	// SOCD null-bind triggers both SOCD and multi-input
	socdIssues := CheckActionCompliance("+null_l", aliases)
	hasSOCD, hasMulti := false, false
	for _, iss := range socdIssues {
		if iss.Code == ComplianceCodeSOCD {
			hasSOCD = true
		}
		if iss.Code == ComplianceCodeMultiInput {
			hasMulti = true
		}
	}
	if !hasSOCD || !hasMulti {
		t.Fatalf("expected both SOCD and multi-input on +null_l, got %+v", socdIssues)
	}

	// exec_async triggers cheat warning
	cheatIssues := CheckActionCompliance("prac", aliases)
	if len(cheatIssues) != 1 || cheatIssues[0].Code != ComplianceCodeCheatCmd {
		t.Fatalf("expected cheat command warning for exec_async, got %+v", cheatIssues)
	}
}
