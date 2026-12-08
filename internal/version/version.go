package version

import "strings"

// Version is the application version, injected at build time via:
// -ldflags "-X cs2backup/internal/version.Version=<version>"
var Version = "dev"

// Normalize trims whitespace and strips a leading "v" or "V" prefix.
// If the result is empty, it returns "dev".
func Normalize(raw string) string {
	v := strings.TrimSpace(raw)
	v = strings.TrimLeft(v, "vV")
	if v == "" {
		return "dev"
	}
	return v
}
