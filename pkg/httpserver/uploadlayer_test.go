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

func TestSandboxUploadIntoSubdirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	opts := &Options{Folder: dir, Sandbox: true, MaxFileSize: 1}

	rec := putFile(t, opts, "/a/b/f.txt", bytes.NewReader([]byte("hi")), false)
	eq(t, http.StatusCreated, rec.Code)

	got, err := os.ReadFile(filepath.Join(dir, "a", "b", "f.txt"))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "hi", string(got))
}

func TestSandboxUploadFolderWithGlobCharacters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "files[1]")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := putFile(t, &Options{Folder: dir, Sandbox: true, MaxFileSize: 1}, "/f.txt", bytes.NewReader([]byte("hi")), false)
	eq(t, http.StatusCreated, rec.Code)
}

func TestSandboxUploadOutsideFolderIsRejected(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := putFile(t, &Options{Folder: dir, Sandbox: true, MaxFileSize: 1}, "/../f.txt", bytes.NewReader([]byte("hi")), false)
	eq(t, http.StatusBadRequest, rec.Code)
	if _, err := os.Stat(filepath.Join(parent, "f.txt")); err == nil {
		t.Fatal("upload was written outside the sandbox folder")
	}
}

func TestSandboxUploadIntoHiddenDirectoryIsRejected(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".ssh"), 0o755); err != nil {
		t.Fatal(err)
	}
	rec := putFile(t, &Options{Folder: dir, Sandbox: true, MaxFileSize: 1}, "/.ssh/authorized_keys", bytes.NewReader([]byte("k")), false)
	eq(t, http.StatusBadRequest, rec.Code)
	if _, err := os.Stat(filepath.Join(dir, ".ssh", "authorized_keys")); err == nil {
		t.Fatal("upload was written into a hidden directory")
	}
}

func TestSandboxUploadThroughSymlinkIsRejected(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "target"), filepath.Join(dir, "a", "file")); err != nil {
		t.Fatal(err)
	}
	opts := &Options{Folder: dir, Sandbox: true, MaxFileSize: 1}

	rec := putFile(t, opts, "/link/x", bytes.NewReader([]byte("k")), false)
	eq(t, http.StatusBadRequest, rec.Code)
	rec = putFile(t, opts, "/a/file", bytes.NewReader([]byte("k")), false)
	eq(t, http.StatusBadRequest, rec.Code)
	for _, name := range []string{"x", "target"} {
		if _, err := os.Stat(filepath.Join(outside, name)); err == nil {
			t.Fatalf("upload was written outside the sandbox folder: %s", name)
		}
	}
}

func TestSandboxUploadOverTopLevelSymlinkIsRejected(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(target, []byte("orig"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "f")); err != nil {
		t.Skip(err)
	}
	rec := putFile(t, &Options{Folder: dir, Sandbox: true, MaxFileSize: 1}, "/f", bytes.NewReader([]byte("new")), false)
	eq(t, http.StatusBadRequest, rec.Code)
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "orig", string(got))
}

func TestSandboxUploadDotDotThroughFolderNamedSymlinkIsRejected(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "root")); err != nil {
		t.Skip(err)
	}
	opts := &Options{Folder: dir, Sandbox: true, MaxFileSize: 1}

	rec := putFile(t, opts, "/../root/x", bytes.NewReader([]byte("k")), false)
	eq(t, http.StatusBadRequest, rec.Code)
	if _, err := os.Stat(filepath.Join(outside, "x")); err == nil {
		t.Fatal("upload was written through the sandbox symlink")
	}

	rec = putFile(t, opts, "/root/x", bytes.NewReader([]byte("k")), false)
	eq(t, http.StatusBadRequest, rec.Code)
	if _, err := os.Stat(filepath.Join(outside, "x")); err == nil {
		t.Fatal("upload was written through the sandbox symlink")
	}
}

func TestSandboxUploadTopLevelDotfileIsAllowed(t *testing.T) {
	dir := t.TempDir()
	rec := putFile(t, &Options{Folder: dir, Sandbox: true, MaxFileSize: 1}, "/.env", bytes.NewReader([]byte("x")), false)
	eq(t, http.StatusCreated, rec.Code)
}

func TestSandboxUploadMissingNestedDirIsConflict(t *testing.T) {
	dir := t.TempDir()
	rec := putFile(t, &Options{Folder: dir, Sandbox: true, MaxFileSize: 1}, "/no/such/a.txt", bytes.NewReader([]byte("x")), false)
	eq(t, http.StatusConflict, rec.Code)
}
