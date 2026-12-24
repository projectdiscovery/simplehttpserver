package test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/projectdiscovery/simplehttpserver/pkg/httpserver"
)

func TestPythonStyleFolderIndexAndSlash(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"files/a.txt":     "a",
		"site/index.html": "<h1>Home</h1>",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(httpserver.PythonStyle(http.Dir(root)))
	defer server.Close()

	for path, want := range map[string]string{
		"/files":           `<li><a href="a.txt">a.txt</a></li>`,
		"/files/":          `<li><a href="a.txt">a.txt</a></li>`,
		"/site":            "<h1>Home</h1>",
		"/site/":           "<h1>Home</h1>",
		"/site/index.html": "<h1>Home</h1>",
	} {
		resp, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), want) {
			t.Errorf("GET %s: want %q in the body, got:\n%s", path, want, body)
		}
		if !strings.HasSuffix(resp.Request.URL.Path, "/") {
			t.Errorf("GET %s: ended at %s, relative links need a trailing slash", path, resp.Request.URL.Path)
		}
	}
}
