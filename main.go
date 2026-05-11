// sheli-mcp is a Model Context Protocol server exposing Meta's Marketing API
// as tools any MCP-compatible AI agent (Claude, others) can use.
//
// Quick start:
//   META_ACCESS_TOKEN=...   (long-lived user or system-user token, ads_management + ads_read)
//   MCP_AUTH_TOKEN=...      (any random secret — clients must send this as Bearer auth)
//   META_API_VERSION=v22.0  (optional, defaults to v22.0)
//   PORT=8080               (optional)
//   ./sheli-mcp
//
// Then point your MCP client at http://your-host:8080/mcp with the bearer token.
package main

import (
	"crypto/subtle"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/shaki/sheli-mcp/internal/mcp"
	"github.com/shaki/sheli-mcp/internal/meta"
)

const version = "0.1.0"

func main() {
	metaToken := mustEnv("META_ACCESS_TOKEN")
	authToken := mustEnv("MCP_AUTH_TOKEN")
	apiVersion := envOr("META_API_VERSION", "v22.0")
	port := envOr("PORT", "8080")

	// Build the Meta client and register tools.
	client := meta.NewClient(metaToken, apiVersion)
	srv := mcp.NewServer("sheli-mcp", version)
	mcp.RegisterMetaTools(srv, client)

	mux := http.NewServeMux()
	mux.Handle("/mcp", requireBearer(authToken, srv))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("sheli-mcp %s listening on :%s (meta api %s)", version, port, apiVersion)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

// requireBearer is a middleware that checks Authorization: Bearer <token>.
// Uses constant-time comparison so attackers can't time-attack the secret.
func requireBearer(expected string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Authorization")
		// Accept either "Bearer X" or just "X" (some MCP clients omit Bearer).
		token := stripBearer(got)
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="sheli-mcp"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func stripBearer(h string) string {
	if len(h) >= 7 && (h[:7] == "Bearer " || h[:7] == "bearer ") {
		return h[7:]
	}
	return h
}

// logRequests prints one line per request — handy when debugging Claude connections.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &recorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s) ua=%q", r.Method, r.URL.Path, rec.status, time.Since(start), r.UserAgent())
	})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(s int) {
	r.status = s
	r.ResponseWriter.WriteHeader(s)
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("missing required env var %s", key)
	}
	return v
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
