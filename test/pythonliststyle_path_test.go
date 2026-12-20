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

	req := httptest.NewRequest("GET", "http://example.com/", nil)
	req.URL.Path = "../outside"
	w := httptest.NewRecorder()
	httpserver.PythonStyle(http.Dir(root)).ServeHTTP(w, req)

	if strings.Contains(w.Body.String(), "<!DOCTYPE") {
		t.Fatalf("directory outside the root was listed: %s", w.Body.String())
	}
}
