package main

import (
	"log"
	"net/http"
	"os"
	"time"
)

// Backend mockup SiberSentri. Port default 6003 (frontend di 6002).
// Frontend mengakses API lewat proxy Vite (/api -> localhost:6003),
// jadi tidak perlu CORS dan tunnel Cloudflare cukup satu domain.
func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "6003"
	}
	store, err := NewStore(envOr("SIBERSENTRI_DATA_DIR", "data"))
	if err != nil {
		log.Fatalf("gagal membuka database: %v", err)
	}
	api := &API{s: store}

	srv := &http.Server{
		Addr:              "127.0.0.1:" + port, // hanya bisa diakses lewat proxy Vite / tunnel
		Handler:           logRequests(api.saveAfterWrite(securityHeaders(api.routes()))),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("SiberSentri backend berjalan di http://localhost:%s", port)
	log.Fatal(srv.ListenAndServe())
}

// saveAfterWrite menandai database perlu disimpan setelah request yang mengubah data.
func (api *API) saveAfterWrite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			api.s.markDirty()
		}
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
