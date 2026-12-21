package test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/projectdiscovery/simplehttpserver/pkg/httpserver"
)

func TestPythonStyleTargetStaysWithinRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(parent, "secret.txt"), 0o755); err != nil {
		t.Fatal(err)
	}

	py := httpserver.PythonStyle(http.Dir(root))
	req := httptest.NewRequest("GET", "http://example.com/", nil)
	req.URL.Path = "../secret.txt"
	w := httptest.NewRecorder()
	py.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound || w.Body.String() != "404 page not found\n" {
		t.Errorf("got status %d and body %q, want 404 and %q", w.Code, w.Body.String(), "404 page not found\n")
	}
}
