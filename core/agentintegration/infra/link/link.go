// Package link provides cross-platform directory link creation and detection
// for skill installs. On Windows the preferred form is a directory junction
// (mount point), which needs no privileges; Go 1.23+ reports junctions as
// ModeIrregular (not ModeSymlink), so detection must cover both bits.
package link

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// IsLinkInfo reports whether file info describes a symlink or a Windows
// junction/mount point (ModeIrregular for surrogate reparse points).
func IsLinkInfo(info os.FileInfo) bool {
	return info != nil && info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0
}

// IsLink reports whether path itself is a symlink or junction (no following).
func IsLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && IsLinkInfo(info)
}

// Resolve reads the link target and returns it as a cleaned absolute path.
// It works for both symlinks and Windows junctions.
func Resolve(linkPath string) (string, error) {
	target, err := os.Readlink(linkPath)
	if err != nil {
		return "", err
	}
	target = strings.TrimPrefix(target, `\??\`)
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(linkPath), target)
	}
	return filepath.Clean(target), nil
}

// PointsTo reports whether the link at linkPath resolves to target.
func PointsTo(linkPath, target string) bool {
	resolved, err := Resolve(linkPath)
	if err != nil {
		return false
	}
	return SamePath(resolved, target)
}

// SamePath compares two filesystem paths, case-insensitively on Windows.
func SamePath(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Remove deletes the link itself without touching its target content.
func Remove(linkPath string) error {
	return os.Remove(linkPath)
}

// EntryIsDirLike reports whether a directory entry should be treated as a
// directory while scanning: real directories plus links/junctions that
// resolve to directories. DirEntry.IsDir() alone misses linked skill dirs.
func EntryIsDirLike(dir string, entry fs.DirEntry) bool {
	if entry.IsDir() {
		return true
	}
	if entry.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, entry.Name()))
	return err == nil && info.IsDir()
}