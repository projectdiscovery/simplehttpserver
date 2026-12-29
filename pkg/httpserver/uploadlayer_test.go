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

func TestUploadOverwriteReturnsNoContent(t *testing.T) {
	dir := t.TempDir()
	opts := &Options{Folder: dir}

	rec := putFile(t, opts, "/a.txt", bytes.NewReader([]byte("one")), false)
	eq(t, http.StatusCreated, rec.Code)

	rec = putFile(t, opts, "/a.txt", bytes.NewReader([]byte("two")), false)
	eq(t, http.StatusNoContent, rec.Code)

	got, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "two", string(got))
}

func TestUploadMissingParentDirIsConflict(t *testing.T) {
	dir := t.TempDir()
	rec := putFile(t, &Options{Folder: dir}, "/no/such/dir/a.txt", bytes.NewReader([]byte("x")), false)
	eq(t, http.StatusConflict, rec.Code)
}

func TestUploadedFileIsNotExecutable(t *testing.T) {
	dir := t.TempDir()
	rec := putFile(t, &Options{Folder: dir}, "/run.sh", bytes.NewReader([]byte("#!/bin/sh")), false)
	eq(t, http.StatusCreated, rec.Code)
	info, err := os.Stat(filepath.Join(dir, "run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 != 0 {
		t.Fatalf("uploaded file is executable, mode %v", info.Mode().Perm())
	}
}

// -max-file-size is documented as the upload limit and is not tied to
// -sandbox, so the limit has to hold on the plain upload path too. Without
// it a PUT body of any size is buffered in memory before it reaches disk.
func TestUploadOverLimitWithoutSandbox(t *testing.T) {
	for _, chunked := range []bool{false, true} {
		name := "known length"
		if chunked {
			name = "chunked"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			body := bytes.Repeat([]byte("a"), 2*1024*1024)
			rec := putFile(t, &Options{Folder: dir, MaxFileSize: 1}, "/big.bin", bytes.NewReader(body), chunked)
			eq(t, http.StatusRequestEntityTooLarge, rec.Code)
			if _, err := os.Stat(filepath.Join(dir, "big.bin")); err == nil {
				t.Error("oversized upload was written")
			}
		})
	}
}

// The limit must not turn into a blanket refusal on the same path.
func TestUploadUnderLimitWithoutSandbox(t *testing.T) {
	dir := t.TempDir()
	body := bytes.Repeat([]byte("a"), 512*1024)
	rec := putFile(t, &Options{Folder: dir, MaxFileSize: 1}, "/small.bin", bytes.NewReader(body), false)
	eq(t, http.StatusCreated, rec.Code)
	info, err := os.Stat(filepath.Join(dir, "small.bin"))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, int64(len(body)), info.Size())
}

func putFile(t *testing.T, opts *Options, urlPath string, body *bytes.Reader, chunked bool) *httptest.ResponseRecorder {
	t.Helper()
	prev := EnableUpload
	EnableUpload = true
	t.Cleanup(func() { EnableUpload = prev })

	srv := &HTTPServer{options: opts}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	req := httptest.NewRequest(http.MethodPut, urlPath, body)
	if chunked {
		req.ContentLength = -1
	}
	rec := httptest.NewRecorder()
	srv.uploadlayer(next).ServeHTTP(rec, req)
	return rec
}

func eq[T comparable](t *testing.T, want, got T) {
	t.Helper()
	if want != got {
		t.Fatalf("want %v, got %v", want, got)
	}
}
