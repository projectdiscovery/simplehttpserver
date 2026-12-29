package httpserver

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/projectdiscovery/gologger"
	"github.com/projectdiscovery/simplehttpserver/pkg/unit"
)

// uploadlayer handles PUT requests and save the file to disk
func (t *HTTPServer) uploadlayer(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Handles file write if enabled
		if EnableUpload && r.Method == http.MethodPut {
			// sandbox - calcolate absolute path
			if t.options.Sandbox {
				absPath, err := filepath.Abs(filepath.Join(t.options.Folder, r.URL.Path))
				if err != nil {
					gologger.Print().Msgf("%s\n", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				// check if the path is within the configured folder, at any depth
				rel, err := filepath.Rel(t.options.Folder, absPath)
				if err != nil {
					gologger.Print().Msgf("%s\n", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				} else if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					gologger.Print().Msg("pointing to unauthorized directory")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				// handleUpload writes the cleaned path, which can differ from rel
				sanitizedRel := strings.TrimPrefix(path.Clean("/"+strings.Trim(r.URL.Path, "/")), "/")
				if sanitizedRel == "" || !sandboxSubpathAllowed(t.options.Folder, filepath.FromSlash(sanitizedRel)) {
					gologger.Print().Msg("pointing to unauthorized directory")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			}

			var (
				data []byte
				err  error
			)
			if t.options.Sandbox {
				maxFileSize := unit.ToMb(t.options.MaxFileSize)
				// check header content length
				if r.ContentLength > maxFileSize {
					gologger.Print().Msg("request too large")
					w.WriteHeader(http.StatusRequestEntityTooLarge)
					return
				}
				// body max length
				r.Body = http.MaxBytesReader(w, r.Body, maxFileSize)
			}

			data, err = io.ReadAll(r.Body)
			if err != nil {
				gologger.Print().Msgf("%s\n", err)
				var maxBytesErr *http.MaxBytesError
				if errors.As(err, &maxBytesErr) {
					w.WriteHeader(http.StatusRequestEntityTooLarge)
					return
				}
				w.WriteHeader(http.StatusInternalServerError)
				return
			}

			sanitizedPath := filepath.FromSlash(path.Clean("/" + strings.Trim(r.URL.Path, "/")))

			created, err := handleUpload(t.options.Folder, sanitizedPath, data)
			switch {
			case errors.Is(err, errInvalidUploadPath):
				gologger.Print().Msgf("%s\n", err)
				w.WriteHeader(http.StatusBadRequest)
			case errors.Is(err, errMissingUploadDir):
				gologger.Print().Msgf("%s\n", err)
				w.WriteHeader(http.StatusConflict)
			case err != nil:
				gologger.Print().Msgf("%s\n", err)
				w.WriteHeader(http.StatusInternalServerError)
			case created:
				w.WriteHeader(http.StatusCreated)
			default:
				// an existing file was replaced
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}

		handler.ServeHTTP(w, r)
	})
}

// sandboxSubpathAllowed reports whether rel, a path below root, passes the
// sandbox rules for uploads: no symlinks, and no hidden components below the
// top level. Unlike downloads, a top-level dotfile stays writable.
func sandboxSubpathAllowed(root, rel string) bool {
	target := filepath.Join(root, rel)
	if info, err := os.Lstat(target); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	if filepath.Dir(rel) == "." {
		return true
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	realDir, err := filepath.EvalSymlinks(filepath.Dir(target))
	if os.IsNotExist(err) {
		// handleUpload reports the missing parent directory
		return true
	}
	return err == nil && realDir == filepath.Join(realRoot, filepath.Dir(rel))
}

var (
	errInvalidUploadPath = errors.New("invalid path")
	errMissingUploadDir  = errors.New("parent directory does not exist")
)

// handleUpload writes data to file below base and reports whether the file
// was created, as opposed to replaced.
func handleUpload(base, file string, data []byte) (created bool, err error) {
	// rejects all paths containing a non exhaustive list of invalid characters - This is only a best effort as the tool is meant for development
	if strings.ContainsAny(file, "\\`\"':") {
		return false, fmt.Errorf("%w: invalid character", errInvalidUploadPath)
	}

	untrustedPath := filepath.Clean(filepath.Join(base, file))
	if !strings.HasPrefix(untrustedPath, filepath.Clean(base)) {
		return false, errInvalidUploadPath
	}
	trustedPath := untrustedPath

	if _, err := os.Stat(filepath.Dir(trustedPath)); os.IsNotExist(err) {
		return false, errMissingUploadDir
	}

	_, statErr := os.Stat(trustedPath)
	created = os.IsNotExist(statErr)
	return created, os.WriteFile(trustedPath, data, 0644)
}
