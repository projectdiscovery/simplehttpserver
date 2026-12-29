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

// defaultMaxFileSize is the upload limit used when Options.MaxFileSize is not
// set, matching the -max-file-size default.
const defaultMaxFileSize = 50

// maxFileSize is the upload limit in bytes. An unset Options.MaxFileSize gets
// the same default as the flag, so a caller that builds Options by hand is not
// left with a limit of zero.
func (t *HTTPServer) maxFileSize() int64 {
	size := t.options.MaxFileSize
	if size <= 0 {
		size = defaultMaxFileSize
	}
	return unit.ToMb(size)
}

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
				// check if the path is within the configured folder
				pattern := t.options.Folder + string(filepath.Separator) + "*"
				matched, err := filepath.Match(pattern, absPath)
				if err != nil {
					gologger.Print().Msgf("%s\n", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				} else if !matched {
					gologger.Print().Msg("pointing to unauthorized directory")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			}

			var (
				data []byte
				err  error
			)
			// The size limit is the upload limit, not part of the sandbox: a body
			// of any size would otherwise be buffered in memory before it reaches
			// disk. The header check avoids reading a body that already declares
			// itself too large, and the reader bounds a body that does not, such
			// as a chunked one.
			maxFileSize := t.maxFileSize()
			if r.ContentLength > maxFileSize {
				gologger.Print().Msg("request too large")
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxFileSize)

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
