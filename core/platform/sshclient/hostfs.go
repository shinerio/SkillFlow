package sshclient

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pkg/sftp"
	"github.com/shinerio/skillflow/core/platform/hostfs"
)

// SSHFS implements hostfs.FS over an active SSH/SFTP Conn.
type SSHFS struct {
	conn *Conn
}

func NewSSHFS(conn *Conn) *SSHFS {
	return &SSHFS{conn: conn}
}

func (s *SSHFS) HostID() string        { return s.conn.HostID }
func (s *SSHFS) RemoteOS() string      { return s.conn.RemoteOS }
func (s *SSHFS) HomeDir() string       { return s.conn.HomeDir }
func (s *SSHFS) SupportsSymlink() bool { return false }

func (s *SSHFS) Join(elem ...string) string {
	return hostfs.JoinForOS(s.conn.RemoteOS, elem...)
}

func (s *SSHFS) Dir(p string) string {
	return hostfs.DirForOS(s.conn.RemoteOS, p)
}

func (s *SSHFS) Base(p string) string {
	return hostfs.BaseForOS(s.conn.RemoteOS, p)
}

func (s *SSHFS) ExpandPath(raw string) string {
	return hostfs.ExpandPathForOS(s.conn.RemoteOS, s.conn.HomeDir, raw)
}

// wirePath converts a logical expanded remote path into the exact wire path
// expected by the remote SFTP server (notably preserving "/C:/..." on Windows
// OpenSSH SFTP servers whose Getwd() returns a leading slash before drive letters).
func (s *SSHFS) wirePath(raw string) string {
	expanded := s.ExpandPath(raw)
	if s.conn == nil || s.conn.RemoteOS != "windows" {
		return expanded
	}
	if s.conn.SFTPLeadingSlash {
		if len(expanded) >= 2 && expanded[1] == ':' {
			return "/" + expanded
		}
		return expanded
	}
	if len(expanded) >= 3 && expanded[0] == '/' && expanded[2] == ':' {
		return expanded[1:]
	}
	return expanded
}

// isWindowsDriveRoot returns true for "C:", "C:/", "/C:", "/C:/".
func isWindowsDriveRoot(p string) bool {
	trimmed := strings.TrimSuffix(p, "/")
	return (len(trimmed) == 2 && trimmed[1] == ':') || (len(trimmed) == 3 && trimmed[0] == '/' && trimmed[2] == ':')
}

// mkdirAllRemote creates remote directories while avoiding invalid Mkdir calls
// against Windows drive roots (e.g. "C:" or "/C:").
func (s *SSHFS) mkdirAllRemote(cli *sftp.Client, wp string) error {
	wp = strings.TrimRight(wp, "/")
	if wp == "" || wp == "." || wp == "/" || isWindowsDriveRoot(wp) {
		return nil
	}
	if info, err := cli.Stat(wp); err == nil {
		if info.IsDir() {
			return nil
		}
		return fmt.Errorf("remote path %s exists and is not a directory", wp)
	}
	parent := path.Dir(wp)
	if parent != wp && parent != "" && parent != "." && parent != "/" && !isWindowsDriveRoot(parent) {
		if err := s.mkdirAllRemote(cli, parent); err != nil {
			return err
		}
	}
	if err := cli.Mkdir(wp); err != nil {
		if info, statErr := cli.Lstat(wp); statErr == nil && info.IsDir() {
			return nil
		}
		return err
	}
	return nil
}

func (s *SSHFS) client() (*sftp.Client, error) {
	if s.conn == nil || s.conn.SFTP == nil {
		return nil, errors.New("sftp client not connected")
	}
	s.conn.Touch()
	return s.conn.SFTP, nil
}

func (s *SSHFS) Stat(ctx context.Context, p string) (hostfs.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return hostfs.FileInfo{}, err
	}
	cli, err := s.client()
	if err != nil {
		return hostfs.FileInfo{}, err
	}
	rp := s.wirePath(p)
	linfo, err := cli.Lstat(rp)
	if err != nil {
		return hostfs.FileInfo{}, mapSFTPError(err)
	}
	isLink := linfo.Mode()&os.ModeSymlink != 0
	info := linfo
	if isLink {
		if resolved, statErr := cli.Stat(rp); statErr == nil {
			info = resolved
		}
	}
	return hostfs.FileInfo{
		Name:    linfo.Name(),
		Size:    info.Size(),
		Mode:    info.Mode(),
		ModTime: info.ModTime(),
		IsDir:   info.IsDir(),
		IsLink:  isLink,
	}, nil
}

func (s *SSHFS) ReadDir(ctx context.Context, dir string) ([]hostfs.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cli, err := s.client()
	if err != nil {
		return nil, err
	}
	rdir := s.wirePath(dir)
	entries, err := cli.ReadDir(rdir)
	if err != nil {
		return nil, mapSFTPError(err)
	}
	out := make([]hostfs.FileInfo, 0, len(entries))
	for _, entry := range entries {
		isLink := entry.Mode()&os.ModeSymlink != 0
		isDir := entry.IsDir()
		size := entry.Size()
		if isLink {
			if resolved, statErr := cli.Stat(path.Join(rdir, entry.Name())); statErr == nil {
				isDir = resolved.IsDir()
				size = resolved.Size()
			}
		}
		out = append(out, hostfs.FileInfo{
			Name:    entry.Name(),
			Size:    size,
			Mode:    entry.Mode(),
			ModTime: entry.ModTime(),
			IsDir:   isDir,
			IsLink:  isLink,
		})
	}
	return out, nil
}

func (s *SSHFS) ReadFile(ctx context.Context, p string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cli, err := s.client()
	if err != nil {
		return nil, err
	}
	f, err := cli.Open(s.wirePath(p))
	if err != nil {
		return nil, mapSFTPError(err)
	}
	defer f.Close()
	return io.ReadAll(f)
}

func (s *SSHFS) WriteFileAtomic(ctx context.Context, p string, data []byte, perm fs.FileMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cli, err := s.client()
	if err != nil {
		return err
	}
	rp := s.wirePath(p)
	parent := path.Dir(rp)
	if parent != "" && parent != "." && parent != "/" {
		if err := s.mkdirAllRemote(cli, parent); err != nil {
			return fmt.Errorf("remote mkdir %s: %w", parent, err)
		}
	}
	tmp := path.Join(parent, ".sf-tmp-"+randomSuffix())
	f, err := cli.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("create remote temp file: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = cli.Remove(tmp)
		return fmt.Errorf("write remote temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = cli.Remove(tmp)
		return fmt.Errorf("close remote temp file: %w", err)
	}
	if perm != 0 {
		_ = cli.Chmod(tmp, perm)
	}
	if err := cli.PosixRename(tmp, rp); err != nil {
		// Fallback for SFTP servers without posix-rename@openssh.com (e.g. older Windows OpenSSH)
		_ = cli.Remove(rp)
		if renErr := cli.Rename(tmp, rp); renErr != nil {
			_ = cli.Remove(tmp)
			return fmt.Errorf("rename remote temp file: %w", renErr)
		}
	}
	return nil
}

func (s *SSHFS) MkdirAll(ctx context.Context, dir string, _ fs.FileMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cli, err := s.client()
	if err != nil {
		return err
	}
	return s.mkdirAllRemote(cli, s.wirePath(dir))
}

func (s *SSHFS) Remove(ctx context.Context, p string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cli, err := s.client()
	if err != nil {
		return err
	}
	return mapSFTPError(cli.Remove(s.wirePath(p)))
}

func (s *SSHFS) RemoveAll(ctx context.Context, p string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cli, err := s.client()
	if err != nil {
		return err
	}
	rp := s.wirePath(p)
	info, err := cli.Lstat(rp)
	if err != nil {
		if hostfs.IsNotExist(mapSFTPError(err)) {
			return nil
		}
		return mapSFTPError(err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return mapSFTPError(cli.Remove(rp))
	}
	return s.removeDirRecursive(ctx, cli, rp)
}

func (s *SSHFS) removeDirRecursive(ctx context.Context, cli *sftp.Client, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := cli.ReadDir(dir)
	if err != nil {
		if hostfs.IsNotExist(mapSFTPError(err)) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		child := path.Join(dir, entry.Name())
		if entry.IsDir() && entry.Mode()&os.ModeSymlink == 0 {
			if err := s.removeDirRecursive(ctx, cli, child); err != nil {
				return err
			}
		} else {
			if err := cli.Remove(child); err != nil && !hostfs.IsNotExist(mapSFTPError(err)) {
				return err
			}
		}
	}
	return cli.RemoveDirectory(dir)
}

// SyncLocalDirToRemote uploads localSrcDir into a remote sibling staging directory
// and swaps it into targetDstDir so partial uploads never corrupt the target.
func (s *SSHFS) SyncLocalDirToRemote(ctx context.Context, localSrcDir, targetDstDir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cli, err := s.client()
	if err != nil {
		return err
	}
	resolvedSrc, err := filepath.EvalSymlinks(localSrcDir)
	if err != nil {
		resolvedSrc = localSrcDir
	}
	dst := s.wirePath(targetDstDir)
	parent := path.Dir(dst)
	if err := s.mkdirAllRemote(cli, parent); err != nil {
		return fmt.Errorf("create remote parent dir: %w", err)
	}

	stage := path.Join(parent, ".sf-stage-"+randomSuffix())
	if err := s.mkdirAllRemote(cli, stage); err != nil {
		return fmt.Errorf("create remote staging dir: %w", err)
	}

	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = s.removeDirRecursive(context.Background(), cli, stage)
		}
	}()

	type uploadJob struct {
		localPath  string
		remotePath string
		perm       fs.FileMode
	}
	var jobs []uploadJob

	err = filepath.WalkDir(resolvedSrc, func(localPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(resolvedSrc, localPath)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		remoteRel := filepath.ToSlash(rel)
		remotePath := path.Join(stage, remoteRel)
		if d.IsDir() {
			return s.mkdirAllRemote(cli, remotePath)
		}
		info, err := os.Stat(localPath)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return s.mkdirAllRemote(cli, remotePath)
		}
		jobs = append(jobs, uploadJob{
			localPath:  localPath,
			remotePath: remotePath,
			perm:       info.Mode().Perm(),
		})
		return nil
	})
	if err != nil {
		return err
	}

	// Upload files with bounded concurrency over the multiplexed SFTP channel.
	if err := runBounded(ctx, 6, len(jobs), func(i int) error {
		job := jobs[i]
		data, readErr := os.ReadFile(job.localPath)
		if readErr != nil {
			return readErr
		}
		if mkErr := s.mkdirAllRemote(cli, path.Dir(job.remotePath)); mkErr != nil {
			return mkErr
		}
		rf, openErr := cli.OpenFile(job.remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
		if openErr != nil {
			return openErr
		}
		if _, wErr := rf.Write(data); wErr != nil {
			_ = rf.Close()
			return wErr
		}
		if cErr := rf.Close(); cErr != nil {
			return cErr
		}
		if job.perm != 0 {
			_ = cli.Chmod(job.remotePath, job.perm)
		}
		return nil
	}); err != nil {
		return err
	}

	// Swap stage -> dst cleanly.
	oldBackup := ""
	if _, statErr := cli.Lstat(dst); statErr == nil {
		oldBackup = path.Join(parent, ".sf-old-"+randomSuffix())
		if renErr := cli.Rename(dst, oldBackup); renErr != nil {
			if rmErr := s.removeDirRecursive(ctx, cli, dst); rmErr != nil {
				return fmt.Errorf("clear existing remote target: %w", rmErr)
			}
			oldBackup = ""
		}
	}
	if err := cli.Rename(stage, dst); err != nil {
		if oldBackup != "" {
			_ = cli.Rename(oldBackup, dst)
		}
		return fmt.Errorf("swap remote dir: %w", err)
	}
	cleanupStage = false
	if oldBackup != "" {
		_ = s.removeDirRecursive(context.Background(), cli, oldBackup)
	}
	return nil
}

// PullRemoteDirToLocal copies targetSrcDir from the remote host into localDstDir.
func (s *SSHFS) PullRemoteDirToLocal(ctx context.Context, targetSrcDir, localDstDir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cli, err := s.client()
	if err != nil {
		return err
	}
	src := s.wirePath(targetSrcDir)
	if err := os.MkdirAll(filepath.Dir(localDstDir), 0755); err != nil {
		return err
	}
	stageLocal := localDstDir + ".sf-pull-" + randomSuffix()
	if err := os.MkdirAll(stageLocal, 0755); err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(stageLocal)
		}
	}()

	type dlJob struct {
		remotePath string
		localPath  string
		perm       fs.FileMode
	}
	var jobs []dlJob

	var walk func(rDir, relPrefix string) error
	walk = func(rDir, relPrefix string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := cli.ReadDir(rDir)
		if err != nil {
			return mapSFTPError(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			rChild := path.Join(rDir, name)
			rel := name
			if relPrefix != "" {
				rel = path.Join(relPrefix, name)
			}
			lChild := hostfs.ToLocalFilePath(stageLocal, rel)

			isDir := entry.IsDir()
			if entry.Mode()&os.ModeSymlink != 0 {
				if resolved, statErr := cli.Stat(rChild); statErr == nil {
					isDir = resolved.IsDir()
				}
			}
			if isDir {
				if err := os.MkdirAll(lChild, 0755); err != nil {
					return err
				}
				if err := walk(rChild, rel); err != nil {
					return err
				}
				continue
			}
			jobs = append(jobs, dlJob{
				remotePath: rChild,
				localPath:  lChild,
				perm:       entry.Mode().Perm(),
			})
		}
		return nil
	}
	if err := walk(src, ""); err != nil {
		return err
	}

	if err := runBounded(ctx, 6, len(jobs), func(i int) error {
		job := jobs[i]
		rf, err := cli.Open(job.remotePath)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rf)
		_ = rf.Close()
		if err != nil {
			return err
		}
		perm := job.perm
		if perm == 0 {
			perm = 0644
		}
		if err := os.MkdirAll(filepath.Dir(job.localPath), 0755); err != nil {
			return err
		}
		return os.WriteFile(job.localPath, data, perm)
	}); err != nil {
		return err
	}

	_ = os.RemoveAll(localDstDir)
	if err := os.Rename(stageLocal, localDstDir); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// HashTree computes SHA-256 digests of the listed relative paths under rootDir
// using bounded concurrent SFTP reads.
func (s *SSHFS) HashTree(ctx context.Context, rootDir string, relPaths []string) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cli, err := s.client()
	if err != nil {
		return nil, err
	}
	base := s.wirePath(rootDir)
	var mu sync.Mutex
	hashes := make(map[string]string, len(relPaths))

	err = runBounded(ctx, 8, len(relPaths), func(i int) error {
		rel := relPaths[i]
		rp := path.Join(base, rel)
		rf, openErr := cli.Open(rp)
		if openErr != nil {
			if hostfs.IsNotExist(mapSFTPError(openErr)) {
				return nil
			}
			return mapSFTPError(openErr)
		}
		data, readErr := io.ReadAll(rf)
		_ = rf.Close()
		if readErr != nil {
			return readErr
		}
		mu.Lock()
		hashes[rel] = hostfs.SHA256Hex(data)
		mu.Unlock()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return hashes, nil
}

func mapSFTPError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %v", hostfs.ErrNotFound, err)
	}
	var statusErr *sftp.StatusError
	if errors.As(err, &statusErr) && statusErr.Code == uint32(sftp.ErrSSHFxNoSuchFile) {
		return fmt.Errorf("%w: %v", hostfs.ErrNotFound, err)
	}
	if strings.Contains(strings.ToLower(err.Error()), "file does not exist") {
		return fmt.Errorf("%w: %v", hostfs.ErrNotFound, err)
	}
	return err
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func runBounded(ctx context.Context, workers, total int, fn func(i int) error) error {
	if total == 0 {
		return nil
	}
	if workers <= 0 || workers > total {
		workers = total
	}
	if workers == 1 {
		for i := 0; i < total; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := fn(i); err != nil {
				return err
			}
		}
		return nil
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	ch := make(chan int, total)
	for i := 0; i < total; i++ {
		ch <- i
	}
	close(ch)

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range ch {
				if ctx.Err() != nil {
					return
				}
				if err := fn(idx); err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
						cancel()
					}
					errMu.Unlock()
					return
				}
			}
		}()
	}
	wg.Wait()
	return firstErr
}
