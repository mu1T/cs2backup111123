package vcfg

import (
	"testing"
)

func TestParseCFGStatements_AllConstructsAndBOM(t *testing.T) {
	raw := "\xef\xbb\xbf" + `// Leading comment
sensitivity "1.35"; cl_radar_scale 0.45 // trailing comment
bind "c" "+jump; -attack" // semicolon inside quotes stays intact
bindtoggle "k" "cl_radar_scale" "0.4 0.8"
unbind "h"
unbindall
alias "+jt" "+jump; -attack"
alias "clear_me"
exec "sub/prac.cfg"
execifexists optional_cfg
host_writeconfig
`
	stmts, hasBOM := ParseCFGStatements([]byte(raw), "autoexec.cfg")
	if !hasBOM {
		t.Fatalf("hasBOM = false, want true")
	}
	if len(stmts) != 11 {
		t.Fatalf("len(stmts) = %d, want 11: %+v", len(stmts), stmts)
	}

	assertStmt := func(idx int, wantKind CFGStatementKind, wantCmd string, wantLine int, wantArgs ...string) {
		t.Helper()
		s := stmts[idx]
		if s.Kind != wantKind || s.Command != wantCmd || s.Line != wantLine || s.SourceFile != "autoexec.cfg" {
			t.Errorf("stmts[%d] = {Kind:%q Cmd:%q Line:%d File:%q}, want {Kind:%q Cmd:%q Line:%d File:autoexec.cfg}",
				idx, s.Kind, s.Command, s.Line, s.SourceFile, wantKind, wantCmd, wantLine)
		}
		if len(s.Args) != len(wantArgs) {
			t.Errorf("stmts[%d].Args = %#v, want %#v", idx, s.Args, wantArgs)
			return
		}
		for i := range wantArgs {
			if s.Args[i] != wantArgs[i] {
				t.Errorf("stmts[%d].Args[%d] = %q, want %q", idx, i, s.Args[i], wantArgs[i])
			}
		}
	}

	assertStmt(0, StmtConvar, "sensitivity", 2, "1.35")
	assertStmt(1, StmtConvar, "cl_radar_scale", 2, "0.45")
	assertStmt(2, StmtBind, "bind", 3, "c", "+jump; -attack")
	assertStmt(3, StmtBindToggle, "bindtoggle", 4, "k", "cl_radar_scale", "0.4 0.8")
	assertStmt(4, StmtUnbind, "unbind", 5, "h")
	assertStmt(5, StmtUnbindAll, "unbindall", 6)
	assertStmt(6, StmtAlias, "alias", 7, "+jt", "+jump; -attack")
	assertStmt(7, StmtAlias, "alias", 8, "clear_me")
	assertStmt(8, StmtExec, "exec", 9, "sub/prac.cfg")
	assertStmt(9, StmtExec, "execifexists", 10, "optional_cfg")
	assertStmt(10, StmtCommand, "host_writeconfig", 11)
}
