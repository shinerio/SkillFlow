package main

import (
	"embed"
	"os"
)

//go:embed all:frontend/dist
var assets embed.FS

// main is shared by every build flavour. The desktop build (default tags)
// dispatches daemon/UI process roles from main_wails.go; the headless server
// build (-tags server) starts the HTTP server from main_server.go.
func main() {
	os.Exit(runEntry(os.Args))
}
