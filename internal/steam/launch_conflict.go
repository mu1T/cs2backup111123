package steam

import (
	"fmt"
	"strings"
)

// SwitchLaunchConflict describes whether an account's existing CS2 LaunchOptions
// already contains a server flag that conflicts with the requested launch server mode.
type SwitchLaunchConflict struct {
	AccountID     string `json:"account_id"`
	RequestedMode string `json:"requested_mode"`
	ExistingFlag  string `json:"existing_flag"`
	ExistingMode  string `json:"existing_mode"`
	HasConflict   bool   `json:"has_conflict"`
	LaunchOptions string `json:"launch_options"`
	Message       string `json:"message"`
}

type launchOptionToken struct {
	text   string
	quoted bool
}

func tokenizeLaunchOptions(raw string) []launchOptionToken {
	var tokens []launchOptionToken
	var cur strings.Builder
	inQuotes := false
	hasToken := false
	wasQuoted := false

	flush := func() {
		if hasToken {
			tokens = append(tokens, launchOptionToken{text: cur.String(), quoted: wasQuoted})
			cur.Reset()
			hasToken = false
			wasQuoted = false
		}
	}

	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '"' {
			inQuotes = !inQuotes
			hasToken = true
			wasQuoted = true
			continue
		}
		if !inQuotes && (ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n') {
			flush()
			continue
		}
		cur.WriteByte(ch)
		hasToken = true
	}
	flush()
	return tokens
}

// DetectLaunchServerFlags reports whether standalone -perfectworld or -worldwide flags
// appear in a CS2 LaunchOptions string (case-insensitive, skipping quoted arguments).
func DetectLaunchServerFlags(launchOptions string) (hasPerfectWorld, hasWorldwide bool) {
	for _, tok := range tokenizeLaunchOptions(launchOptions) {
		if tok.quoted {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(tok.text)) {
		case "-perfectworld":
			hasPerfectWorld = true
		case "-worldwide":
			hasWorldwide = true
		}
	}
	return hasPerfectWorld, hasWorldwide
}

// CheckLaunchServerConflict checks whether requestedMode ("perfectworld" | "worldwide" | "")
// conflicts with server flags already present in launchOptions.
func CheckLaunchServerConflict(accountID, launchOptions, requestedMode string) *SwitchLaunchConflict {
	mode := strings.ToLower(strings.TrimSpace(requestedMode))
	hasPW, hasWW := DetectLaunchServerFlags(launchOptions)

	res := &SwitchLaunchConflict{
		AccountID:     strings.TrimSpace(accountID),
		RequestedMode: mode,
		LaunchOptions: launchOptions,
	}

	switch {
	case hasPW && hasWW:
		res.ExistingFlag = "-perfectworld / -worldwide"
		res.ExistingMode = "both"
	case hasPW:
		res.ExistingFlag = "-perfectworld"
		res.ExistingMode = "perfectworld"
	case hasWW:
		res.ExistingFlag = "-worldwide"
		res.ExistingMode = "worldwide"
	}

	switch mode {
	case "perfectworld":
		if hasWW {
			res.HasConflict = true
			res.ExistingFlag = "-worldwide"
			res.ExistingMode = "worldwide"
			res.Message = fmt.Sprintf("该账号启动项已包含 -worldwide（国际服），与本次请求的国服启动参数冲突，可能导致实际进入的区服与预期不一致。")
		}
	case "worldwide":
		if hasPW {
			res.HasConflict = true
			res.ExistingFlag = "-perfectworld"
			res.ExistingMode = "perfectworld"
			res.Message = fmt.Sprintf("该账号启动项已包含 -perfectworld（国服），与本次请求的国际服启动参数冲突，可能导致实际进入的区服与预期不一致。")
		}
	}

	return res
}

// CheckSwitchLaunchConflict reads the target account's localconfig.vdf LaunchOptions (strictly read-only)
// and detects any server-flag conflict against requestedMode ("perfectworld", "worldwide", or "").
func (s *Service) CheckSwitchLaunchConflict(accountID, requestedMode string) (*SwitchLaunchConflict, error) {
	acctID := strings.TrimSpace(accountID)
	if acctID == "" {
		return nil, fmt.Errorf("account ID cannot be empty")
	}
	opts, err := s.GetLaunchOptions(acctID)
	if err != nil {
		return nil, err
	}
	return CheckLaunchServerConflict(acctID, opts, requestedMode), nil
}
