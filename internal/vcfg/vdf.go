package vcfg

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// HasUTF8BOM reports whether data starts with a UTF-8 byte order mark (0xEF 0xBB 0xBF).
func HasUTF8BOM(data []byte) bool {
	return bytes.HasPrefix(data, utf8BOM)
}

// StripUTF8BOM removes a leading UTF-8 BOM from data if present.
func StripUTF8BOM(data []byte) []byte {
	return bytes.TrimPrefix(data, utf8BOM)
}

// ConvarValue stores a parsed convar value alongside its original disk key (e.g. hud_scaling$3).
type ConvarValue struct {
	RawKey     string `json:"raw_key"`
	Version    int    `json:"version"`
	HasVersion bool   `json:"has_version"`
	Value      string `json:"value"`
}

// ParsedVCFG holds the extracted sections from a CS2 .vcfg file.
type ParsedVCFG struct {
	Bindings       map[string]string
	AnalogBindings map[string]string
	Convars        map[string]ConvarValue
	HasBOM         bool
}

// StripVersionSuffix splits a Source 2 versioned convar key (e.g. "hud_scaling$3")
// into its canonical name ("hud_scaling"), numeric version (3), and whether a suffix existed.
// When no valid numeric suffix is present, version is -1 and hasVersion is false so that
// any versioned key (including $0) strictly outranks unversioned duplicates.
func StripVersionSuffix(rawKey string) (canonical string, version int, hasVersion bool) {
	idx := strings.LastIndexByte(rawKey, '$')
	if idx <= 0 || idx >= len(rawKey)-1 {
		return rawKey, -1, false
	}
	suffix := rawKey[idx+1:]
	for i := 0; i < len(suffix); i++ {
		if suffix[i] < '0' || suffix[i] > '9' {
			return rawKey, -1, false
		}
	}
	v, err := strconv.Atoi(suffix)
	if err != nil {
		return rawKey, -1, false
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
	r      *bufio.Reader
	buf    bytes.Buffer
	hasBOM bool
}

func newTokenizer(r io.Reader) *tokenizer {
	br := bufio.NewReaderSize(r, 8192)
	hasBOM := false
	// Skip optional UTF-8 BOM (0xEF 0xBB 0xBF) so BOM-prefixed .vcfg files parse cleanly.
	if bom, err := br.Peek(3); err == nil && len(bom) == 3 && bom[0] == 0xEF && bom[1] == 0xBB && bom[2] == 0xBF {
		_, _ = br.Discard(3)
		hasBOM = true
	}
	return &tokenizer{r: br, hasBOM: hasBOM}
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

func isSectionInScope(stack []string, section string) bool {
	if len(stack) == 1 && stack[0] == section {
		return true
	}
	if len(stack) == 2 && stack[0] == "config" && stack[1] == section {
		return true
	}
	return false
}

// ParseVCFGReader extracts bindings, analogbindings, and convars from a Source 2 .vcfg reader.
func ParseVCFGReader(r io.Reader) (ParsedVCFG, error) {
	out := ParsedVCFG{
		Bindings:       make(map[string]string),
		AnalogBindings: make(map[string]string),
		Convars:        make(map[string]ConvarValue),
	}
	if r == nil {
		return out, nil
	}

	tok := newTokenizer(r)
	out.HasBOM = tok.hasBOM
	var stack []string

	for {
		t, err := tok.next()
		if err != nil {
			return out, err
		}
		if t.typ == tokEOF {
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
		if err != nil {
			return out, err
		}
		if next.typ == tokEOF {
			break
		}

		if next.typ == tokOpenBrace {
			stack = append(stack, strings.ToLower(strings.TrimSpace(key)))
			continue
		}
		if next.typ == tokCloseBrace {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}

		if next.typ == tokString && len(stack) > 0 {
			switch {
			case isSectionInScope(stack, "bindings"):
				out.Bindings[key] = next.val
			case isSectionInScope(stack, "analogbindings"):
				out.AnalogBindings[key] = next.val
			case isSectionInScope(stack, "convars"):
				canonical, ver, hasVer := StripVersionSuffix(strings.TrimSpace(key))
				normKey := strings.ToLower(canonical)
				existing, exists := out.Convars[normKey]
				if !exists || ver >= existing.Version {
					out.Convars[normKey] = ConvarValue{
						RawKey:     key,
						Version:    ver,
						HasVersion: hasVer,
						Value:      next.val,
					}
				}
			}
		}
	}

	return out, nil
}

// ParseVCFG extracts bindings, analogbindings, and convars from a Source 2 .vcfg byte stream.
func ParseVCFG(data []byte) ParsedVCFG {
	if len(data) == 0 {
		return ParsedVCFG{
			Bindings:       make(map[string]string),
			AnalogBindings: make(map[string]string),
			Convars:        make(map[string]ConvarValue),
		}
	}
	parsed, _ := ParseVCFGReader(bytes.NewReader(data))
	return parsed
}

// ParseVCFGFile reads and parses a .vcfg file from disk strictly read-only.
func ParseVCFGFile(path string) (ParsedVCFG, error) {
	f, err := os.Open(path)
	if err != nil {
		return ParsedVCFG{}, err
	}
	defer f.Close()
	return ParseVCFGReader(f)
}
