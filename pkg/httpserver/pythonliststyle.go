package httpserver

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	preTag      = "<pre>"
	preTagClose = "</pre>"
	aTag        = "<a"
	htmlHeader  = `<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">
<html>
<head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Directory listing for %s</title>
</head>
<body>
`
	htmlFooter = `<hr>
</body>
</html>
`
)

type pythonStyleHandler struct {
	root http.Dir
}

// listingWriter rewrites the directory listing of http.ServeFile for one
// request. Each request gets its own, so concurrent listings never share
// the response writer of another request.
type listingWriter struct {
	origWriter http.ResponseWriter
}

func (h *listingWriter) Header() http.Header {
	return h.origWriter.Header()
}

func (h *listingWriter) writeListItem(b []byte, written *int) {
	var i int
	i, _ = fmt.Fprint(h.origWriter, "<li>")
	*written += i
	i, _ = h.origWriter.Write(bytes.Trim(b, "\r\n"))
	*written += i
	i, _ = fmt.Fprint(h.origWriter, "</li>\n")
	*written += i
}

func (h *listingWriter) Write(b []byte) (int, error) {
	var i int
	written := 0

	if bytes.HasPrefix(b, []byte(preTag)) {
		_, _ = io.Discard.Write(b)
		i, _ = fmt.Fprintln(h.origWriter, "<ul>")
		written += i
		return written, nil
	}
	if bytes.HasPrefix(b, []byte(preTagClose)) {
		_, _ = io.Discard.Write(b)
		i, _ = fmt.Fprintln(h.origWriter, "</ul>")
		written += i
		return written, nil
	}

	if bytes.HasPrefix(b, []byte(aTag)) {
		h.writeListItem(b, &written)
	}
	return i, nil
}

func (h *listingWriter) WriteHeader(statusCode int) {
	h.origWriter.WriteHeader(statusCode)
}

func (h *pythonStyleHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	root, err := filepath.Abs(string(h.root))
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	rootPrefix := root
	if !strings.HasSuffix(rootPrefix, string(filepath.Separator)) {
		rootPrefix += string(filepath.Separator)
	}
	// the path comes from the request: keep the resolved target inside root
	target := filepath.Join(root, filepath.Clean(request.URL.Path))
	if target != root && !strings.HasPrefix(target, rootPrefix) {
		http.NotFound(writer, request)
		return
	}
	// clean a rooted path so traversal cannot climb above root
	target = filepath.Join(root, filepath.Clean("/"+request.URL.Path))
	file, err := os.Stat(target)

	// http.ServeFile also redirects a folder without a trailing slash and serves
	// its index.html, which cannot be done once the listing has started
	if err != nil || !file.IsDir() || !strings.HasSuffix(request.URL.Path, "/") || hasIndexPage(target) {
		http.ServeFile(writer, request, target)
		return
	} else {
		// the path comes from the request: escape it before writing HTML
		escapedPath := html.EscapeString(request.URL.Path)
		_, _ = fmt.Fprintf(writer, htmlHeader, escapedPath)
		_, _ = fmt.Fprintf(writer, "<h1>Directory listing for %s</h1>\n<hr>\n", escapedPath)
		http.ServeFile(&listingWriter{origWriter: writer}, request, target)
		_, _ = fmt.Fprint(writer, htmlFooter)
	}
}

func hasIndexPage(folder string) bool {
	file, err := os.Stat(filepath.Join(folder, "index.html"))
	return err == nil && !file.IsDir()
}

func PythonStyle(root http.Dir) http.Handler {
	return &pythonStyleHandler{
		root: root,
	}
}
