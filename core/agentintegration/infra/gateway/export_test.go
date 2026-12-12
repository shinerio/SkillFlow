package gateway

// TestSetCodexConfigPath is a test-only hook for overriding the codex config
// path; it lives here so production builds never carry it.
func (f *FilesystemAdapter) TestSetCodexConfigPath(path string) {
	f.codexConfigPath = path
}