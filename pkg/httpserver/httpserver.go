package httpserver

import (
	"crypto/tls"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/projectdiscovery/sslcert"
)

// Options of the http server
type Options struct {
	Folder            string
	EnableUpload      bool
	LogUA             bool // enable logging user agent
	ListenAddress     string
	TLS               bool
	Certificate       string
	CertificateKey    string
	CertificateDomain string
	BasicAuthUsername string
	BasicAuthPassword string
	BasicAuthReal     string
	Verbose           bool
	Sandbox           bool
	HTTP1Only         bool
	MaxFileSize       int // 50Mb
	MaxDumpBodySize   int64
	Python            bool
	CORS              bool
	HTTPHeaders       []HTTPHeader
	JSONLogFile       string
}

// HTTPServer instance
type HTTPServer struct {
	options    *Options
	layers     http.Handler
	jsonLogger *JSONLogger
}

// LayerHandler is the interface of all layer funcs
type Middleware func(http.Handler) http.Handler

// New http server instance with options
func New(options *Options) (*HTTPServer, error) {
	var h HTTPServer
	EnableUpload = options.EnableUpload
	EnableVerbose = options.Verbose
	EnableLogUA = options.LogUA

	// Initialize JSON logger if specified
	if options.JSONLogFile != "" {
		jsonLogger, err := NewJSONLogger(options.JSONLogFile)
		if err != nil {
			return nil, err
		}
		h.jsonLogger = jsonLogger
	}
	folder, err := filepath.Abs(options.Folder)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(folder); os.IsNotExist(err) {
		return nil, errors.New("path does not exist")
	}
	options.Folder = folder
	var dir http.FileSystem
	dir = http.Dir(options.Folder)
	if options.Sandbox {
		dir = SandboxFileSystem{fs: http.Dir(options.Folder), RootFolder: options.Folder}
	}

	// the python style handler reads the folder directly, without the
	// sandbox file system
	if options.Python && options.Sandbox {
		return nil, errors.New("python style (-py) cannot be used with -sandbox")
	}

	var httpHandler http.Handler
	if options.Python {
		httpHandler = PythonStyle(dir.(http.Dir))
	} else {
		httpHandler = http.FileServer(dir)
	}

	addHandler := func(newHandler Middleware) {
		httpHandler = newHandler(httpHandler)
	}

	// middleware
	if options.EnableUpload {
		addHandler(h.uploadlayer)
	}

	if options.BasicAuthUsername != "" || options.BasicAuthPassword != "" {
		addHandler(h.basicauthlayer)
	}

	if options.CORS {
		addHandler(h.corslayer)
	}

	httpHandler = h.loglayer(httpHandler)
	httpHandler = h.headerlayer(httpHandler, options.HTTPHeaders)

	// add handler
	h.layers = httpHandler
	h.options = options

	return &h, nil
}

func (t *HTTPServer) makeHTTPServer(tlsConfig *tls.Config) *http.Server {
	httpServer := &http.Server{Addr: t.options.ListenAddress}
	if t.options.HTTP1Only {
		httpServer.TLSNextProto = make(map[string]func(*http.Server, *tls.Conn, http.Handler))
	}
	httpServer.TLSConfig = tlsConfig
	httpServer.Handler = t.layers
	return httpServer
}

// ListenAndServe requests over http
func (t *HTTPServer) ListenAndServe() error {
	httpServer := t.makeHTTPServer(nil)
	return httpServer.ListenAndServe()
}

// ListenAndServeTLS requests over https
func (t *HTTPServer) ListenAndServeTLS() error {
	if t.options.Certificate == "" || t.options.CertificateKey == "" {
		tlsOptions := sslcert.DefaultOptions
		tlsOptions.Host = t.options.CertificateDomain
		tlsConfig, err := sslcert.NewTLSConfig(tlsOptions)
		if err != nil {
			return err
		}
		httpServer := t.makeHTTPServer(tlsConfig)
		return httpServer.ListenAndServeTLS("", "")
	}
	// go through makeHTTPServer so that -http1 also applies with a custom certificate
	httpServer := t.makeHTTPServer(nil)
	return httpServer.ListenAndServeTLS(t.options.Certificate, t.options.CertificateKey)
}

// Close the service
func (t *HTTPServer) Close() error {
	if t.jsonLogger != nil {
		return t.jsonLogger.Close()
	}
	return nil
}
