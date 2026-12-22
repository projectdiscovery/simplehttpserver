package test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/projectdiscovery/simplehttpserver/pkg/httpserver"
)

func TestPythonStylePathStaysInRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "share")
	if err := os.MkdirAll(filepath.Join(base, "outside"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inside.txt"), []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	py := httpserver.PythonStyle(http.Dir(root))

	req := httptest.NewRequest("GET", "http://example.com/", nil)
	req.URL.Path = "../outside"
	w := httptest.NewRecorder()
	py.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("escaped directory: got status %d, want %d", w.Code, http.StatusNotFound)
	}
	if strings.Contains(w.Body.String(), "<!DOCTYPE") {
		t.Fatalf("directory outside the root was listed: %s", w.Body.String())
	}

	req = httptest.NewRequest("GET", "http://example.com/", nil)
	req.URL.Path = "../secret.txt"
	w = httptest.NewRecorder()
	py.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("escaped file: got status %d, want %d", w.Code, http.StatusNotFound)
	}
	if strings.Contains(w.Body.String(), "secret") {
		t.Fatalf("file outside the root was served: %s", w.Body.String())
	}

	w = httptest.NewRecorder()
	py.ServeHTTP(w, httptest.NewRequest("GET", "http://example.com/inside.txt", nil))
	if w.Code != http.StatusOK || w.Body.String() != "inside" {
		t.Fatalf("inside file: got status %d body %q, want 200 %q", w.Code, w.Body.String(), "inside")
	}
}
