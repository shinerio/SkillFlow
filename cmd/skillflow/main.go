package main

import (
	"embed"
	"os"
	"runtime/debug"
	"strings"
)

const (
	defaultGoMemoryLimitBytes = 64 << 20
	defaultGoGCPercent        = 50
)

//go:embed all:frontend/dist
var assets embed.FS

func tuneRuntimeMemory() {
	if strings.TrimSpace(os.Getenv("GOMEMLIMIT")) == "" {
		debug.SetMemoryLimit(defaultGoMemoryLimitBytes)
	}
	if strings.TrimSpace(os.Getenv("GOGC")) == "" {
		debug.SetGCPercent(defaultGoGCPercent)
	}
}

// main is shared by every build flavour. The desktop build (default tags)
// dispatches daemon/UI process roles from main_wails.go; the headless server
// build (-tags server) starts the HTTP server from main_server.go.
func main() {
	tuneRuntimeMemory()
	os.Exit(runEntry(os.Args))
}
