//go:build server

package main

// Headless server builds are managed by host service supervisors (systemd,
// Docker, etc.) rather than desktop login-item mechanisms. Keep desktop
// autostart entries untouched even when a server process runs on a desktop OS
// sharing the same DataDir as a desktop client.
func launchAtLoginSupported() bool {
	return false
}

type noopLaunchAtLoginController struct{}

func newLaunchAtLoginController(_ string) (launchAtLoginController, error) {
	return noopLaunchAtLoginController{}, nil
}

func (noopLaunchAtLoginController) IsEnabled() bool { return false }
func (noopLaunchAtLoginController) Enable() error   { return nil }
func (noopLaunchAtLoginController) Disable() error  { return nil }
