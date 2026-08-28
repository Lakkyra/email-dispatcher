package api

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Router wraps http.Handler with CORS and logging middlewares.
type Router struct {
	mux *http.ServeMux
}

func NewRouter() *Router {
	return &Router{
		mux: http.NewServeMux(),
	}
}

func (r *Router) Handle(pattern string, handler http.Handler) {
	r.mux.Handle(pattern, handler)
}

func (r *Router) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	r.mux.HandleFunc(pattern, handler)
}

// MountStaticFS serves embedded static files with Next.js static export routing and SPA fallback.
func (r *Router) MountStaticFS(staticFS fs.FS) {
	fileServer := http.FileServer(http.FS(staticFS))
	r.mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") {
			http.NotFound(w, req)
			return
		}

		path := strings.TrimPrefix(req.URL.Path, "/")
		if path == "" {
			fileServer.ServeHTTP(w, req)
			return
		}

		// Check if exact file exists
		if f, err := staticFS.Open(path); err == nil {
			f.Close()
			fileServer.ServeHTTP(w, req)
			return
		}

		// Next.js export routes (e.g. /campaigns -> campaigns/index.html)
		trimmed := strings.TrimSuffix(path, "/")
		if f, err := staticFS.Open(trimmed + "/index.html"); err == nil {
			f.Close()
			req.URL.Path = "/" + trimmed + "/"
			fileServer.ServeHTTP(w, req)
			return
		}

		// Fallback to root index.html for client-side navigation
		req.URL.Path = "/"
		fileServer.ServeHTTP(w, req)
	}))
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	start := time.Now()

	// CORS Headers
	origin := req.Header.Get("Origin")
	if origin == "" {
		origin = "*"
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
	w.Header().Set("Access-Control-Allow-Credentials", "true")

	// Preflight OPTIONS response
	if req.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Logging wrapper
	rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
	r.mux.ServeHTTP(rw, req)

	if strings.HasPrefix(req.URL.Path, "/api/") {
		slog.Info("HTTP API Request",
			slog.String("method", req.Method),
			slog.String("path", req.URL.Path),
			slog.Int("status", rw.statusCode),
			slog.Duration("duration", time.Since(start)),
		)
	}
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("Failed encoding JSON response", slog.Any("error", err))
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
