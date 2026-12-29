package httpserver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/projectdiscovery/simplehttpserver/pkg/unit"
)

// TestLogLayerLogsResponseBodyWhenSizeUnset checks the promise the flag makes:
// with -max-dump-body-size unset, request and response bodies are still kept up
// to 1 MB, so a JSON log entry carries the response the client received.
func TestLogLayerLogsResponseBodyWhenSizeUnset(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "log.json")
	logger, err := NewJSONLogger(logPath)
	if err != nil {
		t.Fatalf("NewJSONLogger: %s", err)
	}
	defer func() { _ = logger.Close() }()

	// the runner passes unit.ToMb(-1) when the flag is not set
	server := &HTTPServer{options: &Options{MaxDumpBodySize: unit.ToMb(-1)}, jsonLogger: logger}
	payload := bytes.Repeat([]byte("response body line\n"), 200)
	handler := server.loglayer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://example.com/file.txt", nil))

	entry := readLogEntry(t, logPath)
	if entry.ResponseBody != string(payload) {
		t.Fatalf("response body logged with %d bytes, want %d", len(entry.ResponseBody), len(payload))
	}
	if entry.Size != len(payload) {
		t.Fatalf("size logged as %d, want %d", entry.Size, len(payload))
	}
}

// TestLogLayerCapsResponseBodyAtConfiguredSize checks that an explicit
// -max-dump-body-size is a bound, not a threshold: the bytes kept never exceed
// it, even when a single write crosses it.
func TestLogLayerCapsResponseBodyAtConfiguredSize(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "log.json")
	logger, err := NewJSONLogger(logPath)
	if err != nil {
		t.Fatalf("NewJSONLogger: %s", err)
	}
	defer func() { _ = logger.Close() }()

	const limit = 16
	server := &HTTPServer{options: &Options{MaxDumpBodySize: limit}, jsonLogger: logger}
	payload := bytes.Repeat([]byte("B"), 4096)
	handler := server.loglayer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// one write larger than the limit, the way http.ServeContent sends a file
		_, _ = w.Write(payload)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://example.com/file.txt", nil))

	entry := readLogEntry(t, logPath)
	if len(entry.ResponseBody) > limit {
		t.Fatalf("response body logged %d bytes with a %d byte limit", len(entry.ResponseBody), limit)
	}
	if len(entry.ResponseBody) != limit {
		t.Fatalf("response body logged %d bytes, want the full %d byte limit", len(entry.ResponseBody), limit)
	}
	if entry.Size != len(payload) {
		t.Fatalf("size logged as %d, want the real %d", entry.Size, len(payload))
	}
}

// TestLoggingResponseWriterCapsAcrossWrites checks the bound holds when the
// body arrives in several writes and the last one crosses it.
func TestLoggingResponseWriterCapsAcrossWrites(t *testing.T) {
	rec := httptest.NewRecorder()
	lrw := newLoggingResponseWriter(rec, 8)
	for _, chunk := range []string{"012345", "6789", "abc"} {
		n, err := lrw.Write([]byte(chunk))
		if err != nil {
			t.Fatalf("Write(%q): %s", chunk, err)
		}
		if n != len(chunk) {
			t.Fatalf("Write(%q) reported %d bytes, want %d", chunk, n, len(chunk))
		}
	}
	if got, want := string(lrw.Data), "01234567"; got != want {
		t.Fatalf("retained %q, want %q", got, want)
	}
	if got, want := lrw.Size, 13; got != want {
		t.Fatalf("size %d, want %d", got, want)
	}
	if got, want := rec.Body.String(), "0123456789abc"; got != want {
		t.Fatalf("client received %q, want %q", got, want)
	}
}

func readLogEntry(t *testing.T, path string) JSONLogEntry {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open log: %s", err)
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	if !scanner.Scan() {
		t.Fatalf("no log entry written: %v", scanner.Err())
	}
	var entry JSONLogEntry
	if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
		t.Fatalf("parse log entry: %s", err)
	}
	return entry
}
