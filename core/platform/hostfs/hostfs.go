package hostfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrNotFound = fs.ErrNotExist
)

// FileInfo is a minimal host-agnostic file metadata view.
type FileInfo struct {
	Name    string
	Size    int64
	Mode    fs.FileMode
	ModTime time.Time
	IsDir   bool
	IsLink  bool
}

// FS abstracts file and directory operations on a target host (either the
// local machine or a remote machine reached over SSH/SFTP).
type FS interface {
	HostID() string
	RemoteOS() string      // "linux" | "darwin" | "windows"
	HomeDir() string
	SupportsSymlink() bool // true for local, false for remote SSH hosts

	Join(elem ...string) string
	Dir(p string) string
	Base(p string) string
	ExpandPath(raw string) string

	Stat(ctx context.Context, p string) (FileInfo, error)
	ReadDir(ctx context.Context, dir string) ([]FileInfo, error)
	ReadFile(ctx context.Context, p string) ([]byte, error)
	WriteFileAtomic(ctx context.Context, p string, data []byte, perm fs.FileMode) error
	MkdirAll(ctx context.Context, dir string, perm fs.FileMode) error
	Remove(ctx context.Context, p string) error
	RemoveAll(ctx context.Context, p string) error

	// SyncLocalDirToRemote mirrors a local directory into a target directory on
	// this host, replacing the target directory atomically when possible.
	SyncLocalDirToRemote(ctx context.Context, localSrcDir, targetDstDir string) error
	// PullRemoteDirToLocal copies a directory from this host into a local
	// directory on the controller machine.
	PullRemoteDirToLocal(ctx context.Context, targetSrcDir, localDstDir string) error
	// HashTree computes lowercase hex SHA-256 hashes for relPaths (forward-slash
	// relative paths under rootDir) that exist as regular files. Missing files
	// are omitted from the returned map.
	HashTree(ctx context.Context, rootDir string, relPaths []string) (map[string]string, error)
}

// IsNotExist reports whether err represents a missing file or directory across
// both local os errors and remote SFTP errors.
func IsNotExist(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, fs.ErrNotExist)
}

// JoinForOS joins path segments using POSIX forward slashes for remote
// Unix/Windows-OpenSSH compatibility.
func JoinForOS(remoteOS string, elem ...string) string {
	cleaned := make([]string, 0, len(elem))
	for _, e := range elem {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if remoteOS == "windows" {
			e = strings.ReplaceAll(e, "\\", "/")
		}
		cleaned = append(cleaned, e)
	}
	if len(cleaned) == 0 {
		return ""
	}
	joined := path.Join(cleaned...)
	if remoteOS == "windows" && strings.HasPrefix(cleaned[0], "/") && !strings.HasPrefix(joined, "/") {
		joined = "/" + joined
	}
	return joined
}

// DirForOS returns the parent directory for a host path.
func DirForOS(remoteOS, p string) string {
	if remoteOS == "windows" {
		p = strings.ReplaceAll(p, "\\", "/")
	}
	return path.Dir(p)
}

// BaseForOS returns the final element of a host path.
func BaseForOS(remoteOS, p string) string {
	if remoteOS == "windows" {
		p = strings.ReplaceAll(p, "\\", "/")
	}
	return path.Base(p)
}

// ExpandPathForOS expands leading "~" / "~/" using the host's home directory
// and cleans slashes for the target OS.
func ExpandPathForOS(remoteOS, homeDir, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	normHome := strings.TrimSpace(homeDir)
	if remoteOS == "windows" {
		trimmed = strings.ReplaceAll(trimmed, "\\", "/")
		normHome = strings.ReplaceAll(normHome, "\\", "/")
	}
	if trimmed == "~" && normHome != "" {
		return path.Clean(normHome)
	}
	if strings.HasPrefix(trimmed, "~/") && normHome != "" {
		return path.Clean(normHome + "/" + strings.TrimPrefix(trimmed, "~/"))
	}
	return path.Clean(trimmed)
}

// SHA256Hex returns the lowercase SHA-256 hex digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ToLocalFilePath converts a forward-slash relative path into a local OS path.
func ToLocalFilePath(baseDir, rel string) string {
	return filepath.Join(baseDir, filepath.FromSlash(rel))
}
