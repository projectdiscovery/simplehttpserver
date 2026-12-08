package httpserver

import (
	"net/http"
	"strings"
)

func (t *HTTPServer) corslayer(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		headers.Set("Access-Control-Allow-Origin", "*")
		if r.Method != http.MethodOptions {
			handler.ServeHTTP(w, r)
			return
		}

		headers.Add("Vary", "Origin")
		headers.Add("Vary", "Access-Control-Request-Method")
		headers.Add("Vary", "Access-Control-Request-Headers")

		reqMethod := r.Header.Get("Access-Control-Request-Method")
		if reqMethod != "" {
			headers.Set("Access-Control-Allow-Methods", strings.ToUpper(reqMethod))
		}

		// Browsers refuse the real request unless every header it will send
		// is allowed, so allow the ones the preflight asked for.
		if reqHeaders := r.Header.Get("Access-Control-Request-Headers"); reqHeaders != "" {
			headers.Set("Access-Control-Allow-Headers", reqHeaders)
		}

		w.WriteHeader(http.StatusOK)
	})
}
