// Package fscopy provides directory copying that tolerates symlinked source
// roots. filepath.Walk does not follow the root symlink, so the source root is
// resolved first; without this, copying from a linked skill directory fails.
package fscopy

import (
	"io"
	"os"
	"path/filepath"
)

// Dir copies the directory tree at src into dst, creating dst as needed.
// A symlinked src root is resolved before walking. Symlinks inside the tree
// keep the historical behavior: their target content is copied as regular
// files.
func Dir(src, dst string) error {
	resolved, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	return filepath.Walk(resolved, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(resolved, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		return File(path, target)
	})
}

// File copies a single file's content from src to dst.
func File(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}