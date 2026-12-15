package hostfs

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/shinerio/skillflow/core/platform/fscopy"
	"github.com/shinerio/skillflow/core/shared/targetkey"
)

// LocalFS implements FS on the local machine.
type LocalFS struct {
	homeDir string
}

func NewLocalFS() *LocalFS {
	home, _ := os.UserHomeDir()
	return &LocalFS{homeDir: home}
}

func (l *LocalFS) HostID() string        { return targetkey.LocalHostID }
func (l *LocalFS) RemoteOS() string      { return runtime.GOOS }
func (l *LocalFS) HomeDir() string       { return l.homeDir }
func (l *LocalFS) SupportsSymlink() bool { return true }

func (l *LocalFS) Join(elem ...string) string {
	return filepath.Join(elem...)
}

func (l *LocalFS) Dir(p string) string {
	return filepath.Dir(p)
}

func (l *LocalFS) Base(p string) string {
	return filepath.Base(p)
}

func (l *LocalFS) ExpandPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if trimmed == "~" && l.homeDir != "" {
		return filepath.Clean(l.homeDir)
	}
	if (strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, `~\`)) && l.homeDir != "" {
		return filepath.Clean(filepath.Join(l.homeDir, trimmed[2:]))
	}
	return filepath.Clean(trimmed)
}

func (l *LocalFS) Stat(_ context.Context, p string) (FileInfo, error) {
	linfo, err := os.Lstat(p)
	if err != nil {
		return FileInfo{}, err
	}
	isLink := linfo.Mode()&os.ModeSymlink != 0 || linfo.Mode()&os.ModeIrregular != 0
	info := linfo
	if isLink {
		if resolved, statErr := os.Stat(p); statErr == nil {
			info = resolved
		}
	}
	return FileInfo{
		Name:    linfo.Name(),
		Size:    info.Size(),
		Mode:    info.Mode(),
		ModTime: info.ModTime(),
		IsDir:   info.IsDir(),
		IsLink:  isLink,
	}, nil
}

func (l *LocalFS) ReadDir(_ context.Context, dir string) ([]FileInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]FileInfo, 0, len(entries))
	for _, entry := range entries {
		full := filepath.Join(dir, entry.Name())
		fi, err := l.Stat(context.Background(), full)
		if err != nil {
			// Fallback to DirEntry info if dangling symlink
			info, infoErr := entry.Info()
			if infoErr != nil {
				continue
			}
			out = append(out, FileInfo{
				Name:    entry.Name(),
				Size:    info.Size(),
				Mode:    info.Mode(),
				ModTime: info.ModTime(),
				IsDir:   entry.IsDir(),
				IsLink:  entry.Type()&os.ModeSymlink != 0 || entry.Type()&os.ModeIrregular != 0,
			})
			continue
		}
		out = append(out, fi)
	}
	return out, nil
}

func (l *LocalFS) ReadFile(_ context.Context, p string) ([]byte, error) {
	return os.ReadFile(p)
}

func (l *LocalFS) WriteFileAtomic(_ context.Context, p string, data []byte, perm fs.FileMode) error {
	if perm == 0 {
		perm = 0644
	}
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.sf-tmp-%d", p, os.Getpid())
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (l *LocalFS) MkdirAll(_ context.Context, dir string, perm fs.FileMode) error {
	if perm == 0 {
		perm = 0755
	}
	return os.MkdirAll(dir, perm)
}

func (l *LocalFS) Remove(_ context.Context, p string) error {
	return os.Remove(p)
}

func (l *LocalFS) RemoveAll(_ context.Context, p string) error {
	return os.RemoveAll(p)
}

func (l *LocalFS) SyncLocalDirToRemote(_ context.Context, localSrcDir, targetDstDir string) error {
	if err := os.RemoveAll(targetDstDir); err != nil {
		return err
	}
	return fscopy.Dir(localSrcDir, targetDstDir)
}

func (l *LocalFS) PullRemoteDirToLocal(_ context.Context, targetSrcDir, localDstDir string) error {
	if err := os.RemoveAll(localDstDir); err != nil {
		return err
	}
	return fscopy.Dir(targetSrcDir, localDstDir)
}

func (l *LocalFS) HashTree(_ context.Context, rootDir string, relPaths []string) (map[string]string, error) {
	hashes := make(map[string]string, len(relPaths))
	for _, rel := range relPaths {
		full := ToLocalFilePath(rootDir, rel)
		data, err := os.ReadFile(full)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		hashes[rel] = SHA256Hex(data)
	}
	return hashes, nil
}
