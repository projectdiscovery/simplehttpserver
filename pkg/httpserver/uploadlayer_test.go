package httpserver

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestUploadOverSandboxLimit(t *testing.T) {
	dir := t.TempDir()
	srv, err := New(&Options{Folder: dir, EnableUpload: true, Sandbox: true, MaxFileSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.uploadlayer(http.NotFoundHandler()))
	defer ts.Close()

	body := bytes.Repeat([]byte("a"), 2*1024*1024)
	req, err := http.NewRequest(http.MethodPut, ts.URL+"/big.bin", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusRequestEntityTooLarge)
	}
	if _, err := os.Stat(filepath.Join(dir, "big.bin")); err == nil {
		t.Error("oversized upload was written")
	}
}

func TestUploadChunkedOverSandboxLimit(t *testing.T) {
	dir := t.TempDir()
	srv, err := New(&Options{Folder: dir, EnableUpload: true, Sandbox: true, MaxFileSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.uploadlayer(http.NotFoundHandler()))
	defer ts.Close()

	body := io.MultiReader(bytes.NewReader(bytes.Repeat([]byte("a"), 2*1024*1024)))
	req, err := http.NewRequest(http.MethodPut, ts.URL+"/big.bin", body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusRequestEntityTooLarge)
	}
}
