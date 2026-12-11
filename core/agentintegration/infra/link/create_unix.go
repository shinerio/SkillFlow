//go:build !windows

package link

import "os"

// Create creates a directory symlink at linkPath pointing to target.
func Create(target, linkPath string) error {
	return os.Symlink(target, linkPath)
}