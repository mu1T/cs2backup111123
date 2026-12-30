package steam

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
)

// ErrLocalConfigNodeNotFound is returned when an existing localconfig.vdf
// does not contain any recognizable Steam/Apps/730 section to update safely.
var ErrLocalConfigNodeNotFound = errors.New("cannot locate Steam/Apps/730 node in existing localconfig.vdf: refusing to overwrite")

// SanitizeLaunchOptions cleans launch options string by removing control characters
// and normalizing multiple spaces, tabs, and newlines.
func SanitizeLaunchOptions(s string) string {
	var buf strings.Builder
	buf.Grow(len(s))
	space := false
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' || r == ' ' {
			if !space && buf.Len() > 0 {
				buf.WriteByte(' ')
				space = true
			}
		} else {
			buf.WriteRune(r)
			space = false
		}
	}
	return strings.TrimSpace(buf.String())
}

// EscapeVDFString escapes backslashes and double quotes for VDF serialization.
func EscapeVDFString(s string) string {
	var buf strings.Builder
	buf.Grow(len(s) + 16)
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch b {
		case '\\':
			buf.WriteString(`\\`)
		case '"':
			buf.WriteString(`\"`)
		default:
			buf.WriteByte(b)
		}
	}
	return buf.String()
}

// UnescapeVDFString unescapes VDF escaped characters (\", \\, \n, \t).
func UnescapeVDFString(s string) string {
	var buf strings.Builder
	buf.Grow(len(s))
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '\\' && i+1 < len(s) {
			escaped := s[i+1]
			switch escaped {
			case '"':
				buf.WriteByte('"')
				i++
			case '\\':
				buf.WriteByte('\\')
				i++
			case 'n':
				buf.WriteByte('\n')
				i++
			case 't':
				buf.WriteByte('\t')
				i++
			default:
				buf.WriteByte(b)
			}
			continue
		}
		buf.WriteByte(b)
	}
	return buf.String()
}

// ParseLaunchOptions reads localconfig.vdf from an io.Reader and locates CS2 AppID 730 LaunchOptions.
func ParseLaunchOptions(r io.Reader) (string, error) {
	tok := newVDFTokenizer(r)
	var stack []string

	for {
		t, err := tok.nextToken()
		if err != nil {
			return "", err
		}
		if t.typ == tokenEOF {
			break
		}

		if t.typ == tokenCloseBrace {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}

		if t.typ == tokenString {
			key := t.val
			next, err := tok.nextToken()
			if err != nil {
				return "", err
			}
			if next.typ == tokenEOF {
				break
			}

			if next.typ == tokenOpenBrace {
				stack = append(stack, strings.ToLower(key))
				continue
			}

			if next.typ == tokenString {
				if strings.EqualFold(key, "LaunchOptions") && isInsideApp730(stack) {
					return next.val, nil
				}
			}
		}
	}

	return "", nil
}

func isInsideApp730(stack []string) bool {
	if len(stack) == 0 {
		return false
	}
	if stack[len(stack)-1] != "730" {
		return false
	}
	for i := 0; i < len(stack)-1; i++ {
		if stack[i] == "apps" {
			return true
		}
	}
	return false
}

// LaunchOptionsManager provides access to reading and writing CS2 launch options for Steam accounts.
type LaunchOptionsManager struct {
	steamPath string
}

// NewLaunchOptionsManager creates a new LaunchOptionsManager with the given Steam installation root.
func NewLaunchOptionsManager(steamPath string) *LaunchOptionsManager {
	return &LaunchOptionsManager{
		steamPath: steamPath,
	}
}

// GetLocalConfigPath returns the absolute path to localconfig.vdf for a specified account.
func (m *LaunchOptionsManager) GetLocalConfigPath(accountID string) string {
	return filepath.Join(m.steamPath, "userdata", accountID, "config", "localconfig.vdf")
}

func (m *LaunchOptionsManager) resolveLocalConfigPath(accountID string) (string, error) {
	if m.steamPath == "" {
		return "", ErrSteamNotFound
	}
	trimmed := strings.TrimSpace(accountID)
	if trimmed == "" {
		return "", errors.New("account ID cannot be empty")
	}
	accDir, rel, err := atomicfile.ResolveSingleChild(filepath.Join(m.steamPath, "userdata"), trimmed)
	if err != nil || rel != trimmed {
		return "", fmt.Errorf("invalid account ID %q: path escapes userdata directory", accountID)
	}
	return filepath.Join(accDir, "config", "localconfig.vdf"), nil
}

// GetLaunchOptions retrieves CS2 launch options from userdata/<accountID>/config/localconfig.vdf.
func (m *LaunchOptionsManager) GetLaunchOptions(accountID string) (string, error) {
	filePath, err := m.resolveLocalConfigPath(accountID)
	if err != nil {
		return "", err
	}

	f, err := os.Open(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("failed to open localconfig.vdf: %w", err)
	}
	defer f.Close()

	return ParseLaunchOptions(f)
}

type offsetToken struct {
	typ   tokenType
	val   string
	start int
	end   int
}

// tokenizeWithOffsets scans a VDF byte slice and emits tokens with their byte slice start and end offsets.
func tokenizeWithOffsets(data []byte) []offsetToken {
	var tokens []offsetToken
	n := len(data)
	i := 0

	for i < n {
		b := data[i]

		// Skip whitespace
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
			i++
			continue
		}

		// Comment
		if b == '/' && i+1 < n && data[i+1] == '/' {
			i += 2
			for i < n && data[i] != '\n' {
				i++
			}
			continue
		}

		// Braces
		if b == '{' {
			tokens = append(tokens, offsetToken{typ: tokenOpenBrace, val: "{", start: i, end: i + 1})
			i++
			continue
		}
		if b == '}' {
			tokens = append(tokens, offsetToken{typ: tokenCloseBrace, val: "}", start: i, end: i + 1})
			i++
			continue
		}

		// Quoted string
		if b == '"' {
			start := i
			i++ // skip opening quote
			var valBuf strings.Builder
			for i < n {
				cb := data[i]
				if cb == '\\' && i+1 < n {
					escaped := data[i+1]
					switch escaped {
					case '"':
						valBuf.WriteByte('"')
					case '\\':
						valBuf.WriteByte('\\')
					case 'n':
						valBuf.WriteByte('\n')
					case 't':
						valBuf.WriteByte('\t')
					default:
						valBuf.WriteByte('\\')
						valBuf.WriteByte(escaped)
					}
					i += 2
					continue
				}
				if cb == '"' {
					i++ // skip closing quote
					break
				}
				valBuf.WriteByte(cb)
				i++
			}
			tokens = append(tokens, offsetToken{
				typ:   tokenString,
				val:   valBuf.String(),
				start: start,
				end:   i,
			})
			continue
		}

		// Unquoted token
		start := i
		for i < n {
			pb := data[i]
			if pb == ' ' || pb == '\t' || pb == '\r' || pb == '\n' || pb == '{' || pb == '}' || pb == '"' {
				break
			}
			i++
		}
		tokens = append(tokens, offsetToken{
			typ:   tokenString,
			val:   string(data[start:i]),
			start: start,
			end:   i,
		})
	}

	return tokens
}

// SetLaunchOptions updates the LaunchOptions key under AppID 730 in localconfig.vdf,
// preserving exact existing formatting, indentation, and structure without regex backtracking.
func (m *LaunchOptionsManager) SetLaunchOptions(accountID, options string) error {
	_, err := m.SetLaunchOptionsWithReport(accountID, options)
	return err
}

// SetLaunchOptionsWithReport updates AppID 730 LaunchOptions and returns exact flag-level changes.
func (m *LaunchOptionsManager) SetLaunchOptionsWithReport(accountID, options string) ([]logger.LogChange, error) {
	filePath, err := m.resolveLocalConfigPath(accountID)
	if err != nil {
		return nil, err
	}
	cfgDir := filepath.Dir(filePath)
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create config directory: %w", err)
	}

	sanitized := SanitizeLaunchOptions(options)
	escapedVal := EscapeVDFString(sanitized)

	data, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// Create new skeleton
			skeleton := fmt.Sprintf("\"UserLocalConfigStore\"\n{\n\t\"Software\"\n\t{\n\t\t\"Valve\"\n\t\t{\n\t\t\t\"Steam\"\n\t\t\t{\n\t\t\t\t\"Apps\"\n\t\t\t\t{\n\t\t\t\t\t\"730\"\n\t\t\t\t\t{\n\t\t\t\t\t\t\"LaunchOptions\"\t\t\"%s\"\n\t\t\t\t\t}\n\t\t\t\t}\n\t\t\t}\n\t\t}\n\t}\n}\n", escapedVal)
			if _, werr := atomicfile.WriteInPlace(filePath, []byte(skeleton), atomicfile.Options{}); werr != nil {
				return nil, werr
			}
			return DiffLaunchOptions("", sanitized), nil
		}
		return nil, fmt.Errorf("failed to read localconfig.vdf: %w", err)
	}

	oldOptions := ""
	if parsedOld, parseErr := ParseLaunchOptions(bytes.NewReader(data)); parseErr == nil {
		oldOptions = SanitizeLaunchOptions(parsedOld)
	}

	// Detect newline style
	nl := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		nl = "\r\n"
	}

	tokens := tokenizeWithOffsets(data)

	var stack []string
	var launchOptionsValToken *offsetToken
	cs2SectionOpen := -1
	appsSectionOpen := -1
	steamSectionOpen := -1

	for idx := 0; idx < len(tokens); idx++ {
		tok := tokens[idx]

		if tok.typ == tokenCloseBrace {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}

		if tok.typ == tokenString {
			key := tok.val
			if idx+1 >= len(tokens) {
				break
			}
			next := tokens[idx+1]
			idx++ // consume next

			if next.typ == tokenOpenBrace {
				stack = append(stack, strings.ToLower(key))
				if strings.EqualFold(key, "Steam") {
					steamSectionOpen = next.end
				} else if strings.EqualFold(key, "Apps") {
					appsSectionOpen = next.end
				} else if strings.EqualFold(key, "730") && isInsideApps(stack) {
					cs2SectionOpen = next.end
				}
				continue
			}

			if next.typ == tokenString {
				if strings.EqualFold(key, "LaunchOptions") && isInsideApp730(stack) {
					tokenCopy := next
					launchOptionsValToken = &tokenCopy
					break
				}
			}
		}
	}

	var newBytes []byte

	if launchOptionsValToken != nil {
		// Case 1: LaunchOptions exists in 730 -> replace value string directly preserving surroundings
		newBytes = make([]byte, 0, len(data)+len(escapedVal)+2)
		newBytes = append(newBytes, data[:launchOptionsValToken.start]...)
		newBytes = append(newBytes, []byte("\""+escapedVal+"\"")...)
		newBytes = append(newBytes, data[launchOptionsValToken.end:]...)
	} else if cs2SectionOpen != -1 {
		// Case 2: 730 exists, but LaunchOptions does not -> insert right after 730's {
		insertStr := nl + "\t\t\t\t\t\t\"LaunchOptions\"\t\t\"" + escapedVal + "\""
		newBytes = make([]byte, 0, len(data)+len(insertStr))
		newBytes = append(newBytes, data[:cs2SectionOpen]...)
		newBytes = append(newBytes, []byte(insertStr)...)
		newBytes = append(newBytes, data[cs2SectionOpen:]...)
	} else if appsSectionOpen != -1 {
		// Case 3: Apps exists, but 730 does not -> insert 730 block right after Apps's {
		insertStr := nl + "\t\t\t\t\t\"730\"" + nl + "\t\t\t\t\t{" + nl + "\t\t\t\t\t\t\"LaunchOptions\"\t\t\"" + escapedVal + "\"" + nl + "\t\t\t\t\t}"
		newBytes = make([]byte, 0, len(data)+len(insertStr))
		newBytes = append(newBytes, data[:appsSectionOpen]...)
		newBytes = append(newBytes, []byte(insertStr)...)
		newBytes = append(newBytes, data[appsSectionOpen:]...)
	} else if steamSectionOpen != -1 {
		// Case 4: Steam exists, but Apps does not -> insert Apps and 730
		insertStr := nl + "\t\t\t\t\"Apps\"" + nl + "\t\t\t\t{" + nl + "\t\t\t\t\t\"730\"" + nl + "\t\t\t\t\t{" + nl + "\t\t\t\t\t\t\"LaunchOptions\"\t\t\"" + escapedVal + "\"" + nl + "\t\t\t\t\t}" + nl + "\t\t\t\t}"
		newBytes = make([]byte, 0, len(data)+len(insertStr))
		newBytes = append(newBytes, data[:steamSectionOpen]...)
		newBytes = append(newBytes, []byte(insertStr)...)
		newBytes = append(newBytes, data[steamSectionOpen:]...)
	} else {
		return nil, fmt.Errorf("%w (%s)", ErrLocalConfigNodeNotFound, filePath)
	}

	if _, err = atomicfile.WriteInPlace(filePath, newBytes, atomicfile.Options{}); err != nil {
		return nil, err
	}
	return DiffLaunchOptions(oldOptions, sanitized), nil
}

type launchFlagItem struct {
	key string
	val string
}

func parseLaunchOptionItems(raw string) []launchFlagItem {
	tokens := splitLaunchTokens(SanitizeLaunchOptions(raw))
	items := make([]launchFlagItem, 0, len(tokens))
	seen := make(map[string]int, len(tokens))

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		key := tok
		val := "启用"
		if (strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "+")) && i+1 < len(tokens) {
			next := tokens[i+1]
			if !strings.HasPrefix(next, "-") && !strings.HasPrefix(next, "+") {
				val = next
				i++
			}
		}
		lowerKey := strings.ToLower(key)
		if idx, exists := seen[lowerKey]; exists {
			items[idx] = launchFlagItem{key: key, val: val}
			continue
		}
		seen[lowerKey] = len(items)
		items = append(items, launchFlagItem{key: key, val: val})
	}
	return items
}

func splitLaunchTokens(s string) []string {
	var tokens []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '"' {
			inQuote = !inQuote
			cur.WriteByte(b)
			continue
		}
		if !inQuote && b == ' ' {
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(b)
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// DiffLaunchOptions compares old and new CS2 launch option strings into structured flag/value changes.
func DiffLaunchOptions(oldOpts, newOpts string) []logger.LogChange {
	oldClean := SanitizeLaunchOptions(oldOpts)
	newClean := SanitizeLaunchOptions(newOpts)
	if oldClean == newClean {
		return nil
	}

	changes := []logger.LogChange{
		{
			Kind:     "kv",
			Action:   "replace",
			Key:      "Apps/730/LaunchOptions",
			OldValue: oldClean,
			NewValue: newClean,
		},
	}

	oldItems := parseLaunchOptionItems(oldClean)
	newItems := parseLaunchOptionItems(newClean)

	oldMap := make(map[string]launchFlagItem, len(oldItems))
	for _, item := range oldItems {
		oldMap[strings.ToLower(item.key)] = item
	}
	newMap := make(map[string]launchFlagItem, len(newItems))
	for _, item := range newItems {
		newMap[strings.ToLower(item.key)] = item
	}

	for _, item := range oldItems {
		lk := strings.ToLower(item.key)
		if _, exists := newMap[lk]; !exists {
			changes = append(changes, logger.LogChange{
				Kind:     "flag",
				Action:   "remove",
				Key:      item.key,
				OldValue: item.val,
			})
		}
	}
	for _, item := range newItems {
		lk := strings.ToLower(item.key)
		if prev, exists := oldMap[lk]; exists {
			if prev.val != item.val {
				changes = append(changes, logger.LogChange{
					Kind:     "flag",
					Action:   "replace",
					Key:      item.key,
					OldValue: prev.val,
					NewValue: item.val,
				})
			}
		} else {
			changes = append(changes, logger.LogChange{
				Kind:     "flag",
				Action:   "add",
				Key:      item.key,
				NewValue: item.val,
			})
		}
	}
	return changes
}

func isInsideApps(stack []string) bool {
	for _, s := range stack {
		if s == "apps" {
			return true
		}
	}
	return false
}

// LaunchOptionsSyncAccountResult reports the per-account outcome of syncing Launch Options.
type LaunchOptionsSyncAccountResult struct {
	AccountID  string             `json:"account_id"`
	Success    bool               `json:"success"`
	Unchanged  bool               `json:"unchanged"`
	OldOptions string             `json:"old_options"`
	NewOptions string             `json:"new_options"`
	Error      string             `json:"error,omitempty"`
	Changes    []logger.LogChange `json:"changes,omitempty"`
}

// LaunchOptionsSyncResult summarizes a cross-account Launch Options sync operation.
type LaunchOptionsSyncResult struct {
	Options      string                           `json:"options"`
	TotalCount   int                              `json:"total_count"`
	SuccessCount int                              `json:"success_count"`
	SkippedCount int                              `json:"skipped_count"`
	FailedCount  int                              `json:"failed_count"`
	Results      []LaunchOptionsSyncAccountResult `json:"results"`
}

// SyncLaunchOptions applies sanitized CS2 Launch Options across multiple target accounts atomically.
// Unchanged accounts are skipped without rewriting localconfig.vdf; per-account write errors are
// recorded in Results without aborting remaining accounts.
func (m *LaunchOptionsManager) SyncLaunchOptions(accountIDs []string, options string) (*LaunchOptionsSyncResult, error) {
	if m.steamPath == "" {
		return nil, ErrSteamNotFound
	}

	seen := make(map[string]struct{}, len(accountIDs))
	targets := make([]string, 0, len(accountIDs))
	for _, raw := range accountIDs {
		id := strings.TrimSpace(raw)
		if id == "" || id == "game_cfg" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		targets = append(targets, id)
	}
	if len(targets) == 0 {
		return nil, errors.New("请至少选择一个目标账号")
	}

	// Validate every target account ID against userdata/ before mutating any file.
	for _, aid := range targets {
		if _, err := m.resolveLocalConfigPath(aid); err != nil {
			return nil, err
		}
	}

	sanitized := SanitizeLaunchOptions(options)
	res := &LaunchOptionsSyncResult{
		Options:    sanitized,
		TotalCount: len(targets),
		Results:    make([]LaunchOptionsSyncAccountResult, 0, len(targets)),
	}

	for _, aid := range targets {
		rawOld, _ := m.GetLaunchOptions(aid)
		oldClean := SanitizeLaunchOptions(rawOld)
		if oldClean == sanitized {
			res.SkippedCount++
			res.Results = append(res.Results, LaunchOptionsSyncAccountResult{
				AccountID:  aid,
				Success:    true,
				Unchanged:  true,
				OldOptions: oldClean,
				NewOptions: sanitized,
			})
			continue
		}

		changes, err := m.SetLaunchOptionsWithReport(aid, sanitized)
		if err != nil {
			res.FailedCount++
			res.Results = append(res.Results, LaunchOptionsSyncAccountResult{
				AccountID:  aid,
				Success:    false,
				OldOptions: oldClean,
				NewOptions: sanitized,
				Error:      err.Error(),
			})
			continue
		}

		res.SuccessCount++
		res.Results = append(res.Results, LaunchOptionsSyncAccountResult{
			AccountID:  aid,
			Success:    true,
			OldOptions: oldClean,
			NewOptions: sanitized,
			Changes:    changes,
		})
	}

	return res, nil
}

