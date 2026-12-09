package main

import (
	"context"
	"fmt"
	"log"
	"michica/internal/api"
	"michica/internal/game"
	"michica/internal/store"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func env(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}
func integer(key string, fallback int) int {
	v, e := strconv.Atoi(env(key, strconv.Itoa(fallback)))
	if e != nil || v < 1 {
		log.Fatalf("invalid %s", key)
	}
	return v
}
func main() {
	actions, e := store.LoadActions(env("ACTIONS_FILE", "data/actions.json"))
	if e != nil {
		log.Fatal(e)
	}
	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		log.Fatal("DATABASE_DSN is required (parseTime=true&loc=UTC&charset=utf8mb4)")
	}
	st, e := store.Open(dsn, actions, game.Limits{Capacity: integer("STOCK_LIMIT", 4), Recovery: time.Duration(integer("RECOVERY_HOURS", 4)) * time.Hour})
	if e != nil {
		log.Fatal(e)
	}
	defer st.DB.Close()
	publicURL := strings.TrimRight(env("PUBLIC_URL", "http://localhost:8080"), "/")
	s := &api.Server{Store: st, PublicURL: publicURL, AppName: env("APP_NAME", "MICHICA"), Secure: env("COOKIE_SECURE", "false") == "true", TrustProxy: env("TRUST_PROXY", "false") == "true", Rate: integer("RATE_LIMIT_PER_MINUTE", 120), RateSecret: os.Getenv("RATE_LIMIT_SECRET"), Now: func() time.Time { return time.Now().UTC() }, Assets: env("ASSETS_DIR", "../frontend/public/assets/pixel-art/v1"), Frontend: env("FRONTEND_DIR", "../frontend/dist")}
	if s.RateSecret == "" {
		log.Fatal("RATE_LIMIT_SECRET is required")
	}
	server := &http.Server{Addr: env("LISTEN_ADDR", ":8081"), Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 * 1024}
	go func() {
		log.Printf("%s API listening on %s", s.AppName, server.Addr)
		if e := server.ListenAndServe(); e != nil && e != http.ErrServerClosed {
			log.Fatal(e)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if e = server.Shutdown(ctx); e != nil {
		fmt.Fprintln(os.Stderr, "shutdown timed out")
	}
}
