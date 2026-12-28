package vcfg

import (
	"path"
	"strings"
)

// LaunchFlag represents a `-flag` option parsed from Steam LaunchOptions.
type LaunchFlag struct {
	Name  string `json:"name"`
	Raw   string `json:"raw"`
	Value string `json:"value"`
}

// LaunchExec represents a `+exec <file>` or `+execifexists <file>` option from Steam LaunchOptions.
type LaunchExec struct {
	Target   string `json:"target"`
	Optional bool   `json:"optional,omitempty"`
}

// LaunchConvar represents a direct `+cvar [value]` override from Steam LaunchOptions.
type LaunchConvar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ParsedLaunchOptions holds structured flags, +exec targets, and +cvar overrides parsed from LaunchOptions.
type ParsedLaunchOptions struct {
	Raw         string         `json:"raw"`
	Flags       []LaunchFlag   `json:"flags"`
	Execs       []LaunchExec   `json:"execs"`
	Convars     []LaunchConvar `json:"convars"`
	HasAutoexec bool           `json:"has_autoexec"`
}

// ParseLaunchOptions parses a Steam AppID 730 LaunchOptions string into structured flags, +execs, and +convars.
func ParseLaunchOptions(raw string) ParsedLaunchOptions {
	out := ParsedLaunchOptions{
		Raw:     raw,
		Flags:   []LaunchFlag{},
		Execs:   []LaunchExec{},
		Convars: []LaunchConvar{},
	}
	tokens := tokenizeLaunchOptions(raw)
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if len(tok) < 2 {
			continue
		}
		prefix := tok[0]
		if prefix != '-' && prefix != '+' {
			continue
		}

		val := ""
		if i+1 < len(tokens) && !isLaunchDirectiveToken(tokens[i+1]) {
			val = tokens[i+1]
			i++
		}

		name := strings.ToLower(strings.TrimSpace(tok[1:]))
		if name == "" {
			continue
		}

		if prefix == '-' {
			out.Flags = append(out.Flags, LaunchFlag{
				Name:  name,
				Raw:   tok,
				Value: val,
			})
			continue
		}

		if name == "exec" || name == "execifexists" {
			target := strings.TrimSpace(val)
			if target != "" {
				out.Execs = append(out.Execs, LaunchExec{
					Target:   target,
					Optional: name == "execifexists",
				})
				if isAutoexecTarget(target) {
					out.HasAutoexec = true
				}
			}
			continue
		}

		out.Convars = append(out.Convars, LaunchConvar{
			Name:  name,
			Value: val,
		})
	}
	return out
}

// isLaunchDirectiveToken reports whether tok starts a new `-flag` or `+command` rather than being a value
// (so negative numeric values like `-1.5` or `-.5` are kept as values for the preceding directive).
func isLaunchDirectiveToken(tok string) bool {
	if len(tok) < 2 {
		return false
	}
	if tok[0] == '+' {
		return true
	}
	if tok[0] == '-' {
		c := tok[1]
		if (c >= '0' && c <= '9') || c == '.' {
			return false
		}
		return true
	}
	return false
}

func isAutoexecTarget(target string) bool {
	cleaned := strings.ReplaceAll(strings.TrimSpace(target), "\\", "/")
	cleaned = path.Clean(cleaned)
	cleaned = strings.TrimPrefix(cleaned, "./")
	lower := strings.ToLower(cleaned)
	return lower == "autoexec" || lower == "autoexec.cfg"
}

func tokenizeLaunchOptions(raw string) []string {
	var tokens []string
	var cur strings.Builder
	inQuote := false
	hasToken := false

	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if b == '"' {
			inQuote = !inQuote
			hasToken = true
			continue
		}
		if !inQuote && (b == ' ' || b == '\t' || b == '\r' || b == '\n') {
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
