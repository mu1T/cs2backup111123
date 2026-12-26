package vcfg

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"cs2backup/internal/logger"
)

// ConvarValue stores a parsed convar value alongside its original disk key (e.g. hud_scaling$3).
type ConvarValue struct {
	RawKey  string
	Version int
	Value   string
}

// ParsedVCFG holds the extracted sections from a CS2 .vcfg file.
type ParsedVCFG struct {
	Bindings       map[string]string
	AnalogBindings map[string]string
	Convars        map[string]ConvarValue
}

// StripVersionSuffix splits a Source 2 versioned convar key (e.g. "hud_scaling$3")
// into its canonical name ("hud_scaling"), numeric version (3), and whether a suffix existed.
func StripVersionSuffix(rawKey string) (canonical string, version int, hasVersion bool) {
	idx := strings.LastIndexByte(rawKey, '$')
	if idx <= 0 || idx >= len(rawKey)-1 {
		return rawKey, 0, false
	}
	suffix := rawKey[idx+1:]
	for i := 0; i < len(suffix); i++ {
		if suffix[i] < '0' || suffix[i] > '9' {
			return rawKey, 0, false
		}
	}
	v, err := strconv.Atoi(suffix)
	if err != nil {
		return rawKey, 0, false
	}
	return rawKey[:idx], v, true
}

type tokType int

const (
	tokEOF tokType = iota
	tokString
	tokOpenBrace
	tokCloseBrace
)

type vdfTok struct {
	typ tokType
	val string
}

type tokenizer struct {
	r   *bufio.Reader
	buf bytes.Buffer
}

func newTokenizer(r io.Reader) *tokenizer {
	br := bufio.NewReaderSize(r, 8192)
	// Skip optional UTF-8 BOM (0xEF 0xBB 0xBF) so BOM-prefixed .vcfg files parse cleanly.
	if bom, err := br.Peek(3); err == nil && len(bom) == 3 && bom[0] == 0xEF && bom[1] == 0xBB && bom[2] == 0xBF {
		_, _ = br.Discard(3)
	}
	return &tokenizer{r: br}
}

func (t *tokenizer) next() (vdfTok, error) {
	t.buf.Reset()
	for {
		b, err := t.r.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return vdfTok{typ: tokEOF}, nil
			}
			return vdfTok{}, err
		}

		if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
			continue
		}

		if b == '/' {
			if peek, err := t.r.Peek(1); err == nil && len(peek) > 0 && peek[0] == '/' {
				_, _ = t.r.ReadByte()
				for {
					cb, err := t.r.ReadByte()
					if err != nil || cb == '\n' {
						break
					}
				}
				continue
			}
		}

		if b == '{' {
			return vdfTok{typ: tokOpenBrace, val: "{"}, nil
		}
		if b == '}' {
			return vdfTok{typ: tokCloseBrace, val: "}"}, nil
		}

		if b == '"' {
			for {
				cb, err := t.r.ReadByte()
				if err != nil {
					return vdfTok{typ: tokString, val: t.buf.String()}, nil
				}
				if cb == '\\' {
					esc, err := t.r.ReadByte()
					if err != nil {
						t.buf.WriteByte(cb)
						break
					}
					switch esc {
					case '"':
						t.buf.WriteByte('"')
					case '\\':
						t.buf.WriteByte('\\')
					case 'n':
						t.buf.WriteByte('\n')
					case 't':
						t.buf.WriteByte('\t')
					default:
						t.buf.WriteByte('\\')
						t.buf.WriteByte(esc)
					}
					continue
				}
				if cb == '"' {
					return vdfTok{typ: tokString, val: t.buf.String()}, nil
				}
				t.buf.WriteByte(cb)
			}
		}

		t.buf.WriteByte(b)
		for {
			peek, err := t.r.Peek(1)
			if err != nil {
				break
			}
			pb := peek[0]
			if pb == ' ' || pb == '\t' || pb == '\r' || pb == '\n' || pb == '{' || pb == '}' || pb == '"' {
				break
			}
			_, _ = t.r.ReadByte()
			t.buf.WriteByte(pb)
		}
		return vdfTok{typ: tokString, val: t.buf.String()}, nil
	}
}

// ParseVCFG extracts bindings, analogbindings, and convars from a Source 2 .vcfg byte stream.
func ParseVCFG(data []byte) ParsedVCFG {
	out := ParsedVCFG{
		Bindings:       make(map[string]string),
		AnalogBindings: make(map[string]string),
		Convars:        make(map[string]ConvarValue),
	}
	if len(data) == 0 {
		return out
	}

	tok := newTokenizer(bytes.NewReader(data))
	var stack []string

	for {
		t, err := tok.next()
		if err != nil || t.typ == tokEOF {
			break
		}
		if t.typ == tokCloseBrace {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if t.typ != tokString {
			continue
		}

		key := t.val
		next, err := tok.next()
		if err != nil || next.typ == tokEOF {
			break
		}

		if next.typ == tokOpenBrace {
			stack = append(stack, strings.ToLower(key))
			continue
		}
		if next.typ == tokCloseBrace {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}

		if next.typ == tokString && len(stack) > 0 {
			section := stack[len(stack)-1]
			switch section {
			case "bindings":
				out.Bindings[key] = next.val
			case "analogbindings":
				out.AnalogBindings[key] = next.val
			case "convars":
				canonical, ver, hasVer := StripVersionSuffix(key)
				normKey := strings.ToLower(canonical)
				existing, exists := out.Convars[normKey]
				if !exists || (hasVer && ver >= existing.Version) {
					out.Convars[normKey] = ConvarValue{
						RawKey:  key,
						Version: ver,
						Value:   next.val,
					}
				}
			}
		}
	}

	return out
}

func formatVCFGNote(fileLabel, extra string) string {
	switch {
	case fileLabel != "" && extra != "":
		return fileLabel + " · " + extra
	case fileLabel != "":
		return fileLabel
	default:
		return extra
	}
}

func diffBindingMap(kind, prefix string, oldMap, newMap map[string]string, fileLabel string) []logger.LogChange {
	keySet := make(map[string]struct{}, len(oldMap)+len(newMap))
	for k := range oldMap {
		keySet[k] = struct{}{}
	}
	for k := range newMap {
		keySet[k] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	changes := make([]logger.LogChange, 0)
	for _, k := range keys {
		oldVal, hasOld := oldMap[k]
		newVal, hasNew := newMap[k]
		displayKey := k
		if prefix != "" {
			displayKey = prefix + k
		}

		switch {
		case hasOld && hasNew:
			if oldVal == newVal {
				continue
			}
			extra := ""
			if newVal == "<unbound>" {
				extra = "按键已解绑"
			}
			changes = append(changes, logger.LogChange{
				Kind:     kind,
				Action:   "replace",
				Key:      displayKey,
				OldValue: oldVal,
				NewValue: newVal,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		case !hasOld && hasNew:
			extra := ""
			if newVal == "<unbound>" {
				extra = "显式解绑默认键位"
			}
			changes = append(changes, logger.LogChange{
				Kind:     kind,
				Action:   "add",
				Key:      displayKey,
				NewValue: newVal,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		case hasOld && !hasNew:
			changes = append(changes, logger.LogChange{
				Kind:     kind,
				Action:   "remove",
				Key:      displayKey,
				OldValue: oldVal,
				Note:     fileLabel,
			})
		}
	}
	return changes
}

// DiffVCFG computes semantic changes across bindings, analogbindings, and convars between two .vcfg blobs.
func DiffVCFG(oldBytes, newBytes []byte, fileLabel string) []logger.LogChange {
	oldParsed := ParseVCFG(oldBytes)
	newParsed := ParseVCFG(newBytes)

	var changes []logger.LogChange
	changes = append(changes, diffBindingMap("bind", "bind ", oldParsed.Bindings, newParsed.Bindings, fileLabel)...)
	changes = append(changes, diffBindingMap("bind", "analog ", oldParsed.AnalogBindings, newParsed.AnalogBindings, fileLabel)...)

	convarKeys := make(map[string]struct{}, len(oldParsed.Convars)+len(newParsed.Convars))
	for k := range oldParsed.Convars {
		convarKeys[k] = struct{}{}
	}
	for k := range newParsed.Convars {
		convarKeys[k] = struct{}{}
	}
	sortedKeys := make([]string, 0, len(convarKeys))
	for k := range convarKeys {
		sortedKeys = append(sortedKeys, k)
	}
	sort.Strings(sortedKeys)

	for _, k := range sortedKeys {
		oldEntry, hasOld := oldParsed.Convars[k]
		newEntry, hasNew := newParsed.Convars[k]
		switch {
		case hasOld && hasNew:
			if oldEntry.Value == newEntry.Value {
				continue
			}
			extra := ""
			if newEntry.RawKey != k {
				extra = "磁盘键 " + newEntry.RawKey
			}
			changes = append(changes, logger.LogChange{
				Kind:     "convar",
				Action:   "replace",
				Key:      k,
				OldValue: oldEntry.Value,
				NewValue: newEntry.Value,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		case !hasOld && hasNew:
			extra := ""
			if newEntry.RawKey != k {
				extra = "磁盘键 " + newEntry.RawKey
			}
			changes = append(changes, logger.LogChange{
				Kind:     "convar",
				Action:   "add",
				Key:      k,
				NewValue: newEntry.Value,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		case hasOld && !hasNew:
			extra := ""
			if oldEntry.RawKey != k {
				extra = "磁盘键 " + oldEntry.RawKey
			}
			changes = append(changes, logger.LogChange{
				Kind:     "convar",
				Action:   "remove",
				Key:      k,
				OldValue: oldEntry.Value,
				Note:     formatVCFGNote(fileLabel, extra),
			})
		}
	}

	return changes
}

type parsedCFG struct {
	binds   map[string]string
	aliases map[string]string
	convars map[string]string
	execs   map[string]bool
}

func parseCFG(data []byte) parsedCFG {
	out := parsedCFG{
		binds:   make(map[string]string),
		aliases: make(map[string]string),
		convars: make(map[string]string),
		execs:   make(map[string]bool),
	}
	norm := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")

	for _, rawLine := range strings.Split(norm, "\n") {
		clean := stripCFGLineComment(rawLine)
		if clean == "" {
			continue
		}
		for _, stmt := range splitCFGStatements(clean) {
			tokens := tokenizeCFGStatement(stmt)
			if len(tokens) == 0 {
				continue
			}
			cmd := strings.ToLower(tokens[0])
			switch cmd {
			case "bind":
				if len(tokens) >= 3 {
					out.binds[tokens[1]] = strings.Join(tokens[2:], " ")
				}
			case "unbind":
				if len(tokens) >= 2 {
					out.binds[tokens[1]] = "<unbound>"
				}
			case "unbindall":
				out.execs["unbindall"] = true
			case "alias":
				if len(tokens) >= 2 {
					body := ""
					if len(tokens) >= 3 {
						body = strings.Join(tokens[2:], " ")
					}
					out.aliases[tokens[1]] = body
				}
			case "exec", "execifexists":
				if len(tokens) >= 2 {
					out.execs[cmd+" "+strings.Join(tokens[1:], " ")] = true
				}
			default:
				if len(tokens) >= 2 {
					out.convars[cmd] = strings.Join(tokens[1:], " ")
				} else {
					out.execs[stmt] = true
				}
			}
		}
	}
	return out
}

func stripCFGLineComment(line string) string {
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

func splitCFGStatements(clean string) []string {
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

func tokenizeCFGStatement(stmt string) []string {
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

// DiffCFGText computes semantic command, bind, alias, and convar changes between two .cfg texts.
func DiffCFGText(oldBytes, newBytes []byte, fileLabel string) []logger.LogChange {
	oldParsed := parseCFG(oldBytes)
	newParsed := parseCFG(newBytes)

	var changes []logger.LogChange
	changes = append(changes, diffBindingMap("bind", "bind ", oldParsed.binds, newParsed.binds, fileLabel)...)
	changes = append(changes, diffBindingMap("convar", "alias ", oldParsed.aliases, newParsed.aliases, fileLabel)...)
	changes = append(changes, diffBindingMap("convar", "", oldParsed.convars, newParsed.convars, fileLabel)...)

	// Standalone commands (exec, unbindall, etc.)
	execSet := make(map[string]struct{}, len(oldParsed.execs)+len(newParsed.execs))
	for k := range oldParsed.execs {
		execSet[k] = struct{}{}
	}
	for k := range newParsed.execs {
		execSet[k] = struct{}{}
	}
	execKeys := make([]string, 0, len(execSet))
	for k := range execSet {
		execKeys = append(execKeys, k)
	}
	sort.Strings(execKeys)
	for _, k := range execKeys {
		inOld := oldParsed.execs[k]
		inNew := newParsed.execs[k]
		if !inOld && inNew {
			changes = append(changes, logger.LogChange{
				Kind:     "line",
				Action:   "add",
				Key:      k,
				NewValue: "启用",
				Note:     fileLabel,
			})
		} else if inOld && !inNew {
			changes = append(changes, logger.LogChange{
				Kind:     "line",
				Action:   "remove",
				Key:      k,
				OldValue: "启用",
				Note:     fileLabel,
			})
		}
	}

	return changes
}

// IsSupportedSemanticFile reports whether relPath can be parsed into command/key-value diffs.
func IsSupportedSemanticFile(relPath string) bool {
	lower := strings.ToLower(filepath.Base(relPath))
	if strings.HasSuffix(lower, "_lastclouded") {
		return false
	}
	return strings.HasSuffix(lower, ".vcfg") || strings.HasSuffix(lower, ".cfg")
}
