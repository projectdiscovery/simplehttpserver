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
			// The target is inside the served folder, always: an upload is the one
			// place where the client chooses a path, and -sandbox is about what may
			// be READ, not about whether a write is bounded.
			absPath, err := filepath.Abs(filepath.Join(t.options.Folder, r.URL.Path))
			if err != nil {
				gologger.Print().Msgf("%s\n", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !withinFolder(t.options.Folder, absPath) {
				gologger.Print().Msg("pointing to unauthorized directory")
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			var data []byte
			// The body is read whole, so -max-file-size bounds it whether or not
			// -sandbox is set: without the limit any client can push the process's
			// memory to the size of the upload (measured: a 200 MB PUT took the
			// server to 435 MB RSS with the default 50 MB limit in place but not
			// applied).
			maxFileSize := unit.ToMb(t.options.MaxFileSize)
			if maxFileSize > 0 {
				if r.ContentLength > maxFileSize {
					gologger.Print().Msg("request too large")
					w.WriteHeader(http.StatusRequestEntityTooLarge)
					return
				}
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

// withinFolder reports whether target is base or below it, comparing path
// components rather than a string prefix.
func withinFolder(base, target string) bool {
	baseAbs, err := filepath.Abs(base)
	if err != nil {
		return false
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(baseAbs, targetAbs)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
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
	// A prefix check is not a containment check: "/srv/www-evil/x" starts with
	// "/srv/www" and is outside the folder the server was pointed at.
	if !withinFolder(base, untrustedPath) {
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
