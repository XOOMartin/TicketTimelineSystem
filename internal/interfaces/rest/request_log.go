package rest

import (
	"log"
	"net/http"
	"time"
)

// LogRequests logs each request with how long the server took to answer it,
// e.g. "POST /timer/stop 200 3ms". Comparing that with the time the browser
// waited shows whether a delay is the server's or the network's.
func LogRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(start).Round(100*time.Microsecond))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach the real writer (e.g. to flush)
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
