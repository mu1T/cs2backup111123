package version

// Version is the application version, injected at build time via:
// -ldflags "-X cs2backup/internal/version.Version=<version>"
var Version = "dev"
