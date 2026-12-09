package api

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"strings"
)

func (s *Server) dispatch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	run := func() error {
		limited, e := s.limited(r, "api", s.Rate)
		if e != nil {
			return e
		}
		if limited {
			w.Header().Set("Retry-After", "60")
			return fail(429, "少し時間をおいて、もう一度お試しください。")
		}
		id, e := s.session(w, r)
		if e != nil {
			return e
		}
		if r.Method != "GET" {
			if r.Header.Get("Origin") != s.PublicURL || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(id.CSRF)) != 1 {
				return fail(403, "安全のため、ページを再読み込みしてください。")
			}
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/")
		switch {
		case path == "session" && r.Method == "GET":
			var account any
			if id.Auth {
				account = map[string]string{"name": id.Name, "email": id.Email}
			}
			respond(w, 200, map[string]any{"account": account, "csrf": id.CSRF, "appName": s.AppName, "serverTime": s.Now(), "stockLimit": s.Store.Limits.Capacity, "recoveryHours": s.Store.Limits.Recovery.Hours()})
			return nil
		case path == "register" && r.Method == "POST":
			return s.register(w, r, id)
		case path == "login" && r.Method == "POST":
			return s.login(w, r, id)
		case path == "logout" && r.Method == "POST":
			_, e = s.Store.DB.ExecContext(r.Context(), "UPDATE sessions SET authenticated=FALSE WHERE token_hash=?", id.Token)
			if e == nil {
				respond(w, 200, map[string]bool{"ok": true})
			}
			return e
		case path == "me" && r.Method == "GET":
			return s.myRooms(w, r, id)
		case path == "rooms" && r.Method == "POST":
			return s.createRoom(w, r, id)
		case strings.HasPrefix(path, "rooms/"):
			parts := strings.Split(strings.TrimPrefix(path, "rooms/"), "/")
			room := parts[0]
			if room == "official" {
				room = "observatory"
			}
			if len(room) > 32 {
				return fail(404, "研究室が見つかりません。")
			}
			suffix := ""
			if len(parts) == 2 {
				suffix = parts[1]
			}
			if len(parts) > 2 {
				return fail(404, "見つかりません。")
			}
			switch {
			case suffix == "" && r.Method == "GET":
				return s.room(w, r, id, room)
			case suffix == "care" && r.Method == "POST":
				return s.care(w, r, id, room)
			case suffix == "history" && r.Method == "GET":
				return s.history(w, r, room)
			case suffix == "" && r.Method == "PATCH":
				return s.manageRoom(w, r, id, room)
			case suffix == "favorite" && (r.Method == "POST" || r.Method == "DELETE"):
				return s.favorite(w, r, id, room)
			}
		}
		return fail(404, "見つかりません。")
	}
	if e := run(); e != nil {
		var he errHTTP
		if errors.As(e, &he) {
			respond(w, he.code, map[string]string{"error": he.message})
		} else {
			log.Printf("API failure: %T", e)
			respond(w, 500, map[string]string{"error": "研究室との通信に失敗しました。もう一度お試しください。"})
		}
	}
}
