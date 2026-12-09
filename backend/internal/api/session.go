package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

type identity struct {
	User  string
	Token string
	CSRF  string
	Auth  bool
	Name  string
	Email string
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) (identity, error) {
	var id identity
	cookie, e := r.Cookie("michica_session")
	if e == nil && len(cookie.Value) == 64 {
		id.Token = hash(cookie.Value)
		e = s.Store.DB.QueryRowContext(r.Context(), "SELECT s.user_id,s.csrf,s.authenticated,u.display_name,COALESCE(u.email,'') FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>?", id.Token, s.Now()).Scan(&id.User, &id.CSRF, &id.Auth, &id.Name, &id.Email)
		if e == nil {
			return id, nil
		}
		if !errors.Is(e, sql.ErrNoRows) {
			return id, e
		}
	}
	token := random(32)
	id = identity{User: random(16), Token: hash(token), CSRF: random(32), Name: "名もなき研究員"}
	tx, e := s.Store.DB.BeginTx(r.Context(), nil)
	if e != nil {
		return id, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(r.Context(), "INSERT INTO users(id,created_at) VALUES(?,?)", id.User, s.Now()); e != nil {
		return id, e
	}
	if _, e = tx.ExecContext(r.Context(), "INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES(?,?,?,?)", id.Token, id.User, id.CSRF, s.Now().Add(180*24*time.Hour)); e != nil {
		return id, e
	}
	if e = tx.Commit(); e != nil {
		return id, e
	}
	s.cookie(w, token)
	return id, nil
}
func (s *Server) cookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: "michica_session", Value: token, Path: "/", MaxAge: 180 * 86400, HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteLaxMode})
}
func (s *Server) rotate(ctx context.Context, tx *sql.Tx, w http.ResponseWriter, id identity, user string, authed bool) (string, error) {
	token, csrf := random(32), random(32)
	if _, e := tx.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=?", id.Token); e != nil {
		return "", e
	}
	if _, e := tx.ExecContext(ctx, "INSERT INTO sessions(token_hash,user_id,csrf,authenticated,expires_at) VALUES(?,?,?,?,?)", hash(token), user, csrf, authed, s.Now().Add(180*24*time.Hour)); e != nil {
		return "", e
	}
	return token, nil
}
func lockIdentity(ctx context.Context, tx *sql.Tx, id identity) error {
	var user string
	if e := tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=? FOR UPDATE", id.User).Scan(&user); e != nil {
		return e
	}
	if e := tx.QueryRowContext(ctx, "SELECT user_id FROM sessions WHERE token_hash=? AND expires_at>UTC_TIMESTAMP(6) FOR UPDATE", id.Token).Scan(&user); e != nil {
		return fail(401, "セッションが更新されました。ページを再読み込みしてください。")
	}
	if user != id.User {
		return fail(409, "セッションが更新されました。ページを再読み込みしてください。")
	}
	return nil
}
