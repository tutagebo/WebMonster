package api

import (
	"context"
	"log"
	"michica/internal/store"
	"net/http"
	"time"
)

type Server struct {
	Store      *store.Store
	PublicURL  string
	AppName    string
	Secure     bool
	TrustProxy bool
	Rate       int
	RateSecret string
	Now        func() time.Time
	Assets     string
	Frontend   string
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, c := context.WithTimeout(r.Context(), 2*time.Second)
		defer c()
		if s.Store.DB.PingContext(ctx) != nil {
			respond(w, 503, map[string]string{"status": "unavailable"})
			return
		}
		respond(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/api/", s.dispatch)
	mux.HandleFunc("GET /og/{id}", s.ogImage)
	mux.HandleFunc("GET /rooms/{id}", s.roomHTML)
	if s.Frontend != "" {
		mux.Handle("/", http.FileServer(http.Dir(s.Frontend)))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		defer func() {
			if recover() != nil {
				log.Print("request panic")
				respond(w, 500, map[string]string{"error": "研究室との通信に失敗しました。もう一度お試しください。"})
			}
		}()
		mux.ServeHTTP(w, r)
	})
}
