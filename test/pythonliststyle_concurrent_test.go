package test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/projectdiscovery/simplehttpserver/pkg/httpserver"
)

// TestPythonStyleConcurrentListings serves listings of two directories from
// many goroutines at once. Each response must hold only its own directory's
// files, and under -race no request may touch another request's writer.
func TestPythonStyleConcurrentListings(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"alpha", "beta"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 20; i++ {
			name := filepath.Join(root, dir, fmt.Sprintf("%s-file%d.txt", dir, i))
			if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	srv := httptest.NewServer(httpserver.PythonStyle(http.Dir(root)))
	defer srv.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for i := 0; i < 200; i++ {
		dir, other := "alpha", "beta"
		if i%2 == 1 {
			dir, other = other, dir
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Get(srv.URL + "/" + dir + "/")
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close() //nolint:errcheck
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				errs <- err
				return
			}
			got := string(body)
			if strings.Count(got, "<li>") != 20 || strings.Contains(got, other+"-file") {
				errs <- fmt.Errorf("listing of /%s/ is wrong:\n%s", dir, got)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
