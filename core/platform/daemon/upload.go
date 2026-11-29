package daemon

import (
	"archive/zip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// handleUpload accepts a directory tree or a zip archive from the browser and
// materialises it under the server's runtime uploads directory. The caller
// then uses the returned path with the same ImportLocal /
// ImportSubagentsFromDir methods as the desktop client.
func (s *Service) handleUpload() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.writeCORSHeaders(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST, OPTIONS")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !s.authorize(r) {
			s.writeResponse(w, r, http.StatusUnauthorized, ServiceResponse{OK: false, Error: "unauthorized"})
			return
		}
		body := io.Reader(r.Body)
		if s.uploadLimit > 0 {
			body = http.MaxBytesReader(w, r.Body, s.uploadLimit)
		}
		if err := r.ParseMultipartForm(s.uploadLimit); err != nil {
			status := http.StatusBadRequest
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				status = http.StatusRequestEntityTooLarge
			}
			s.writeResponse(w, r, status, ServiceResponse{OK: false, Error: err.Error()})
			return
		}
		_ = body // ParseMultipartForm already enforces the limit.

		kind := strings.TrimSpace(r.FormValue("kind"))
		if kind != "directory" && kind != "zip" {
			s.writeResponse(w, r, http.StatusBadRequest, ServiceResponse{OK: false, Error: "kind must be directory or zip"})
			return
		}
		uploadID, err := randomUploadID()
		if err != nil {
			s.writeResponse(w, r, http.StatusInternalServerError, ServiceResponse{OK: false, Error: "upload id failed"})
			return
		}
		target := filepath.Join(s.uploadDir, uploadID)
		if err := os.MkdirAll(target, 0o755); err != nil {
			s.writeResponse(w, r, http.StatusInternalServerError, ServiceResponse{OK: false, Error: err.Error()})
			return
		}
		if kind == "zip" {
			err = extractUploadZip(r, target)
		} else {
			err = writeUploadFiles(r, target)
		}
		if err != nil {
			_ = os.RemoveAll(target)
			s.writeResponse(w, r, http.StatusBadRequest, ServiceResponse{OK: false, Error: err.Error()})
			return
		}
		result, _ := json.Marshal(map[string]string{"uploadID": uploadID, "dir": target})
		s.writeResponse(w, r, http.StatusOK, ServiceResponse{OK: true, Result: result})
	}
}

// CleanStaleUploads removes uploads left behind by a previous process run.
// It deliberately does not create the directory: a server configured with a
// data directory that is not writable yet must still be able to start.
func CleanStaleUploads(uploadDir string) error {
	if strings.TrimSpace(uploadDir) == "" {
		return nil
	}
	return os.RemoveAll(uploadDir)
}

func randomUploadID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// safeRelativePath normalises browser-supplied relative paths and rejects
// traversal and absolute paths. Both slash and backslash separators are
// accepted because different browsers report webkitRelativePath differently.
func safeRelativePath(value string) (string, error) {
	cleaned := path.Clean(strings.ReplaceAll(strings.TrimSpace(value), "\\", "/"))
	if cleaned == "." || cleaned == "" || strings.HasPrefix(cleaned, "/") || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("unsafe upload path: %q", value)
	}
	return cleaned, nil
}

func writeUploadFiles(r *http.Request, target string) error {
	total := 0
	for field, headers := range r.MultipartForm.File {
		rel, err := safeRelativePath(field)
		if err != nil {
			return err
		}
		for _, header := range headers {
			// Filenames can carry a relative path too. Prefer it when the
			// field name is a generic name such as "files".
			// The form field name carries the browser's webkitRelativePath.
			// Only fall back to the basename for generic field names.
			name := rel
			if !strings.Contains(rel, "/") && header.Filename != "" && header.Filename != "blob" {
				if candidate, err := safeRelativePath(header.Filename); err == nil {
					name = candidate
				}
			}
			destination := filepath.Join(target, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
				return err
			}
			src, err := header.Open()
			if err != nil {
				return err
			}
			dst, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
			if err != nil {
				_ = src.Close()
				return err
			}
			written, err := io.Copy(dst, src)
			closeErr1 := src.Close()
			closeErr2 := dst.Close()
			if err != nil {
				return err
			}
			if closeErr1 != nil {
				return closeErr1
			}
			if closeErr2 != nil {
				return closeErr2
			}
			total += int(written)
		}
	}
	if total == 0 {
		return errors.New("upload contains no files")
	}
	return nil
}

func extractUploadZip(r *http.Request, target string) error {
	for _, headers := range r.MultipartForm.File {
		for _, header := range headers {
			src, err := header.Open()
			if err != nil {
				return err
			}
			tmp := filepath.Join(os.TempDir(), "skillflow-upload-"+randomUploadIDForTemp()+".zip")
			dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				_ = src.Close()
				return err
			}
			_, err = io.Copy(dst, src)
			closeErr1 := src.Close()
			closeErr2 := dst.Close()
			if err != nil || closeErr1 != nil || closeErr2 != nil {
				_ = os.Remove(tmp)
				return errors.New("failed to stage uploaded zip")
			}
			err = extractZipAt(tmp, target)
			_ = os.Remove(tmp)
			if err != nil {
				return err
			}
			return nil
		}
	}
	return errors.New("upload contains no zip file")
}

func randomUploadIDForTemp() string {
	id, err := randomUploadID()
	if err != nil {
		return "fallback"
	}
	return id
}

func extractZipAt(zipPath, target string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()

	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	for _, file := range reader.File {
		rel, err := safeRelativePath(file.Name)
		if err != nil {
			return err
		}
		destination := filepath.Join(targetAbs, filepath.FromSlash(rel))
		destAbs, err := filepath.Abs(destination)
		if err != nil {
			return err
		}
		if destAbs != targetAbs && !strings.HasPrefix(destAbs, targetAbs+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe zip entry: %q", file.Name)
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(destAbs, 0o755); err != nil {
				return err
			}
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink entries are not allowed: %q", file.Name)
		}
		if err := os.MkdirAll(filepath.Dir(destAbs), 0o755); err != nil {
			return err
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		dst, err := os.OpenFile(destAbs, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			_ = src.Close()
			return err
		}
		_, copyErr := io.Copy(dst, src)
		closeErr1 := src.Close()
		closeErr2 := dst.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr1 != nil {
			return closeErr1
		}
		if closeErr2 != nil {
			return closeErr2
		}
	}
	return nil
}
