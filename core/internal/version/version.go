package version

// Version is the application/API version reported by the server. Release builds
// may override it with -ldflags "-X apsu/core/internal/version.Version=<version>".
var Version = "1.6.0"
