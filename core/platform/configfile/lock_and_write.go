package configfile

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var (
	pathMutexRegistry sync.Mutex
	pathMutexes       = map[string]*sync.Mutex{}
)

func normalizeLockKey(path string) string {
	cleaned := filepath.Clean(strings.TrimSpace(path))
	if abs, err := filepath.Abs(cleaned); err == nil {
		cleaned = abs
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		cleaned = strings.ToLower(cleaned)
	}
	return cleaned
}

func acquirePathMutex(path string) *sync.Mutex {
	key := normalizeLockKey(path)
	pathMutexRegistry.Lock()
	defer pathMutexRegistry.Unlock()
	mu, ok := pathMutexes[key]
	if !ok {
		mu = &sync.Mutex{}
		pathMutexes[key] = mu
	}
	return mu
}

// WithPathLock serializes in-process reads and writes to the same normalized file path.
func WithPathLock(path string, fn func() error) error {
	mu := acquirePathMutex(path)
	mu.Lock()
	defer mu.Unlock()
	return fn()
}

// WriteAtomicWithBackup snapshots an existing file into backupDir (when non-empty)
// and atomically replaces targetPath via a temporary sibling file.
func WriteAtomicWithBackup(targetPath string, content []byte, backupDir string, backupPrefix string, defaultPerm os.FileMode) error {
	if strings.TrimSpace(targetPath) == "" {
		return fmt.Errorf("target path is empty")
	}
	if defaultPerm == 0 {
		defaultPerm = 0o600
	}

	perm := defaultPerm
	existingData, readErr := os.ReadFile(targetPath)
	if readErr != nil && !os.IsNotExist(readErr) {
		return fmt.Errorf("read existing %s: %w", targetPath, readErr)
	}
	if info, statErr := os.Stat(targetPath); statErr == nil {
		perm = info.Mode().Perm()
		if perm == 0 {
			perm = defaultPerm
		}
		if strings.TrimSpace(backupDir) != "" {
			if err := os.MkdirAll(backupDir, 0o700); err != nil {
				return fmt.Errorf("mkdir backup dir %s: %w", backupDir, err)
			}
			prefix := sanitizeBackupPrefix(strings.TrimSpace(backupPrefix))
			baseName := filepath.Base(targetPath)
			backupName := baseName + ".bak"
			if prefix != "" {
				backupName = prefix + "-" + backupName
			}
			backupPath := filepath.Join(backupDir, backupName)
			if err := os.WriteFile(backupPath, existingData, 0o600); err != nil {
				return fmt.Errorf("write backup %s: %w", backupPath, err)
			}
		}
	}

	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".skillflow-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file %s: %w", tmpPath, err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file %s: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file %s: %w", tmpPath, err)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("replace %s: %w", targetPath, err)
	}
	cleanupTmp = false
	return nil
}

func sanitizeBackupPrefix(prefix string) string {
	if prefix == "" {
		return ""
	}
	replacer := strings.NewReplacer(":", "_", "/", "_", `\`, "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_")
	cleaned := replacer.Replace(prefix)
	if cleaned != prefix {
		sum := sha256.Sum256([]byte(prefix))
		cleaned = cleaned + "-" + hex.EncodeToString(sum[:4])
	}
	return cleaned
}
