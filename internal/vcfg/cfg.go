package vcfg

import (
	"strings"
)

// CFGStatementKind classifies a parsed Source 2 console CFG statement.
type CFGStatementKind string

const (
	StmtConvar     CFGStatementKind = "convar"
	StmtBind       CFGStatementKind = "bind"
	StmtUnbind     CFGStatementKind = "unbind"
	StmtUnbindAll  CFGStatementKind = "unbindall"
	StmtBindToggle CFGStatementKind = "bindtoggle"
	StmtAlias      CFGStatementKind = "alias"
	StmtExec       CFGStatementKind = "exec"
	StmtCommand    CFGStatementKind = "command"
)

// CFGStatement represents a single semicolon-delimited statement parsed from a .cfg file.
type CFGStatement struct {
	Kind       CFGStatementKind `json:"kind"`
	Command    string           `json:"command"`
	Args       []string         `json:"args"`
	Raw        string           `json:"raw"`
	Line       int              `json:"line"`
	SourceFile string           `json:"source_file,omitempty"`
}

// StripCFGLineComment strips `//` line comments outside double quotes and trims whitespace.
func StripCFGLineComment(line string) string {
	inQuote := false
	for i := 0; i < len(line); i++ {
		if line[i] == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote && line[i] == '/' && i+1 < len(line) && line[i+1] == '/' {
			return strings.TrimSpace(line[:i])
		}
	}
	return strings.TrimSpace(line)
}

// SplitCFGStatements splits a cleaned CFG line into statements delimited by `;` outside quotes.
func SplitCFGStatements(clean string) []string {
	var stmts []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(clean); i++ {
		b := clean[i]
		if b == '"' {
			inQuote = !inQuote
			cur.WriteByte(b)
			continue
		}
		if b == ';' && !inQuote {
			if s := strings.TrimSpace(cur.String()); s != "" {
				stmts = append(stmts, s)
			}
			cur.Reset()
			continue
		}
		cur.WriteByte(b)
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		stmts = append(stmts, s)
	}
	return stmts
}

// TokenizeCFGStatement splits a single CFG statement into tokens, stripping surrounding quotes.
func TokenizeCFGStatement(stmt string) []string {
	var tokens []string
	var cur strings.Builder
	inQuote := false
	hasToken := false

	for i := 0; i < len(stmt); i++ {
		b := stmt[i]
		if b == '"' {
			inQuote = !inQuote
			hasToken = true
			continue
		}
		if !inQuote && (b == ' ' || b == '\t') {
			if hasToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				hasToken = false
			}
			continue
		}
		cur.WriteByte(b)
		hasToken = true
	}
	if hasToken {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// ParseCFGStatements parses a .cfg byte stream into ordered statements and reports UTF-8 BOM presence.
func ParseCFGStatements(data []byte, sourceFile string) ([]CFGStatement, bool) {
	hasBOM := HasUTF8BOM(data)
	norm := strings.ReplaceAll(string(StripUTF8BOM(data)), "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")

	lines := strings.Split(norm, "\n")
	stmts := make([]CFGStatement, 0)

	for i, rawLine := range lines {
		clean := StripCFGLineComment(rawLine)
		if clean == "" {
			continue
		}
		lineNum := i + 1
		for _, stmtText := range SplitCFGStatements(clean) {
			tokens := TokenizeCFGStatement(stmtText)
			if len(tokens) == 0 {
				continue
			}
			cmd := strings.ToLower(strings.TrimSpace(tokens[0]))
			args := make([]string, 0, len(tokens)-1)
			if len(tokens) > 1 {
				args = append(args, tokens[1:]...)
			}

			kind := classifyCFGStatement(cmd, args)
			stmts = append(stmts, CFGStatement{
				Kind:       kind,
				Command:    cmd,
				Args:       args,
				Raw:        stmtText,
				Line:       lineNum,
				SourceFile: sourceFile,
			})
		}
	}

	return stmts, hasBOM
}

func classifyCFGStatement(cmd string, args []string) CFGStatementKind {
	switch cmd {
	case "bind":
		if len(args) >= 2 {
			return StmtBind
		}
		return StmtCommand
	case "bindtoggle":
		if len(args) >= 2 {
			return StmtBindToggle
		}
		return StmtCommand
	case "unbind":
		if len(args) >= 1 {
			return StmtUnbind
		}
		return StmtCommand
	case "unbindall":
		return StmtUnbindAll
	case "alias":
		if len(args) >= 1 {
			return StmtAlias
		}
		return StmtCommand
	case "exec", "execifexists":
		if len(args) >= 1 {
			return StmtExec
		}
		return StmtCommand
	default:
		if len(args) >= 1 {
			return StmtConvar
		}
		return StmtCommand
	}
}

// SplitLinesWithMeta splits CFG text into lines while preserving its EOL style (LF/CRLF),
// trailing newline presence, and leading UTF-8 BOM flag for lossless round-trip edits.
func SplitLinesWithMeta(text string) (lines []string, eol string, trailingNewline, bom bool) {
	eol = "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	bom = strings.HasPrefix(text, "\ufeff")
	if bom {
		text = strings.TrimPrefix(text, "\ufeff")
	}
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	if norm == "" {
		return nil, eol, false, bom
	}
	trailingNewline = strings.HasSuffix(norm, "\n")
	if trailingNewline {
		norm = norm[:len(norm)-1]
	}
	return strings.Split(norm, "\n"), eol, trailingNewline, bom
}

// JoinLinesWithMeta reverses SplitLinesWithMeta, restoring original EOL, trailing newline, and BOM.
func JoinLinesWithMeta(lines []string, eol string, trailingNewline, bom bool) string {
	out := strings.Join(lines, eol)
	if trailingNewline && out != "" {
		out += eol
	}
	if bom {
		out = "\ufeff" + out
	}
	return out
}
