package httpserver

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// The sandbox must serve files in subdirectories; only paths escaping the
// root folder, dotfiles and symlinks may be rejected.
func TestSandboxFileSystemNestedPaths(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "sub", "dir"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "dir", "file.txt"), []byte("ok"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "top.txt"), []byte("ok"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".hidden", "dir"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".hidden", "file.txt"), []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".hidden", "dir", "file.txt"), []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "sub", ".hidden"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", ".hidden", "file.txt"), []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}

	sbfs := SandboxFileSystem{fs: http.Dir(root), RootFolder: root}

	for _, path := range []string{"/top.txt", "/sub", "/sub/dir", "/sub/dir/file.txt"} {
		f, err := sbfs.Open(path)
		if err != nil {
			t.Errorf("Open(%q) must succeed inside the root folder: %s", path, err)
			continue
		}
		_ = f.Close()
	}

	for _, path := range []string{"/../outside.txt", "/../../etc/passwd"} {
		if f, err := sbfs.Open(path); err == nil {
			_ = f.Close()
			t.Errorf("Open(%q) must be rejected outside the root folder", path)
		}
	}

	for _, path := range []string{"/.hidden", "/.hidden/file.txt", "/.hidden/dir/file.txt", "/sub/.hidden/file.txt"} {
		if f, err := sbfs.Open(path); err == nil {
			_ = f.Close()
			t.Errorf("Open(%q) must be rejected inside a hidden folder", path)
		}
	}
}
