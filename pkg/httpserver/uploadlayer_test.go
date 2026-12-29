package httpserver

import (
	"bytes"
	"errors"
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

// -max-file-size is the documented bound on an upload, and the body is read whole,
// so the bound has to apply whether or not -sandbox is set: without it any client
// can push the process's memory to the size of the upload.
func TestUploadLimitAppliesWithoutSandbox(t *testing.T) {
	dir := t.TempDir()
	srv, err := New(&Options{Folder: dir, EnableUpload: true, MaxFileSize: 1})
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
		t.Error("an oversized upload was written without -sandbox")
	}
}

// A folder whose name merely starts with the served folder's is not inside it.
func TestUploadRejectsASiblingWithTheSamePrefix(t *testing.T) {
	base := t.TempDir()
	sibling := base + "-evil"
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sibling) })

	_, err := handleUpload(base, filepath.Join("..", filepath.Base(sibling), "escaped.txt"), []byte("x"))
	if !errors.Is(err, errInvalidUploadPath) {
		t.Fatalf("a path outside the folder was accepted: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(sibling, "escaped.txt")); statErr == nil {
		t.Fatal("the file was written outside the served folder")
	}
}

// A subdirectory of the served folder is inside it, in sandbox mode too: the old
// check matched the folder's own children with a glob that cannot cross a
// separator, so an upload into an existing subdirectory was refused.
func TestUploadAcceptsASubdirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	srv, err := New(&Options{Folder: dir, EnableUpload: true, Sandbox: true, MaxFileSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.uploadlayer(http.NotFoundHandler()))
	defer ts.Close()

	req, err := http.NewRequest(http.MethodPut, ts.URL+"/sub/file.txt", bytes.NewReader([]byte("hello")))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusCreated)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub", "file.txt")); err != nil {
		t.Errorf("the upload into the subdirectory was not written: %v", err)
	}
}
