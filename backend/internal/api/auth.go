package api

import (
	"context"
	"database/sql"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"michica/internal/game"
	"net/http"
	"net/mail"
	"sort"
	"strings"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

func validPassword(value string) bool {
	if len(value) < 10 || len(value) > 72 {
		return false
	}
	for _, c := range value {
		if c < '!' || c > '~' {
			return false
		}
	}
	return true
}

const passwordMessage = "パスワードは10〜72文字の半角英数字・記号で入力してください（空白は使えません）。"

func (s *Server) register(w http.ResponseWriter, r *http.Request, id identity) error {
	var input credentials
	if e := decode(w, r, &input); e != nil {
		return e
	}
	if !validPassword(input.Password) {
		return fail(400, passwordMessage)
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	email, e := mail.ParseAddress(input.Email)
	if e != nil || email.Address != input.Email || len(input.Email) > 254 || !validText(input.Name, 1, 40) {
		return fail(400, "名前は40文字以内、有効なメールアドレスを入力してください。")
	}
	limited, e := s.limited(r, "auth", 10)
	if e != nil {
		return e
	}
	if limited {
		return fail(429, "しばらくしてからお試しください。")
	}
	password, e := bcrypt.GenerateFromPassword([]byte(input.Password), 12)
	if e != nil {
		return e
	}
	tx, e := s.Store.DB.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = lockIdentity(r.Context(), tx, id); e != nil {
		return e
	}
	var existing sql.NullString
	if e = tx.QueryRowContext(r.Context(), "SELECT email FROM users WHERE id=?", id.User).Scan(&existing); e != nil {
		return e
	}
	if existing.Valid {
		return fail(409, "この参加情報にはアカウントがあります。ログインしてください。")
	}
	if _, e = tx.ExecContext(r.Context(), "UPDATE users SET email=?,password_hash=?,display_name=? WHERE id=?", input.Email, password, strings.TrimSpace(input.Name), id.User); e != nil {
		return fail(409, "このメールアドレスは利用できません。")
	}
	token, e := s.rotate(r.Context(), tx, w, id, id.User, true)
	if e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	s.cookie(w, token)
	respond(w, 201, map[string]bool{"ok": true})
	return nil
}
func (s *Server) login(w http.ResponseWriter, r *http.Request, id identity) error {
	var input credentials
	if e := decode(w, r, &input); e != nil {
		return e
	}
	if !validPassword(input.Password) {
		return fail(400, passwordMessage)
	}
	if len(input.Email) > 254 {
		return fail(400, "入力内容を確認してください。")
	}
	limited, e := s.limited(r, "auth", 10)
	if e != nil {
		return e
	}
	if limited {
		return fail(429, "しばらくしてからお試しください。")
	}
	var target string
	var password []byte
	e = s.Store.DB.QueryRowContext(r.Context(), "SELECT id,password_hash FROM users WHERE email=?", strings.ToLower(strings.TrimSpace(input.Email))).Scan(&target, &password)
	if e != nil {
		password = []byte("$2a$12$HhjuSfbKbzJQGvFAwDJ00uG90pqWfnjUtSM18HfYKFcKY4kW4S.iC")
	}
	passErr := bcrypt.CompareHashAndPassword(password, []byte(input.Password))
	if e != nil || passErr != nil {
		return fail(401, "メールアドレスまたはパスワードを確認してください。")
	}
	tx, e := s.Store.DB.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	ids := []string{id.User, target}
	sort.Strings(ids)
	for _, uid := range ids {
		var v string
		if e = tx.QueryRowContext(r.Context(), "SELECT id FROM users WHERE id=? FOR UPDATE", uid).Scan(&v); e != nil {
			return e
		}
	}
	if e = lockIdentity(r.Context(), tx, id); e != nil {
		return e
	}
	if target != id.User {
		// Preserve usage across devices: merge under both identity locks. Offers stay stable where possible.
		rows, e := tx.QueryContext(r.Context(), "SELECT room_id FROM participation WHERE user_id=? ORDER BY room_id", id.User)
		if e != nil {
			return e
		}
		rooms := []string{}
		for rows.Next() {
			var v string
			if e = rows.Scan(&v); e != nil {
				rows.Close()
				return e
			}
			rooms = append(rooms, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, room := range rooms {
			var v string
			if e = tx.QueryRowContext(r.Context(), "SELECT id FROM rooms WHERE id=? FOR UPDATE", room).Scan(&v); e != nil {
				return e
			}
			if e = s.mergeUsage(r.Context(), tx, id.User, target, room); e != nil {
				return e
			}
		}
		if id.Email == "" {
			if _, e = tx.ExecContext(r.Context(), "DELETE FROM participation WHERE user_id=?", id.User); e != nil {
				return e
			}
			// Rebind anonymous sessions. Registered accounts keep their own identity.
			if _, e = tx.ExecContext(r.Context(), "UPDATE sessions SET user_id=?,authenticated=FALSE WHERE user_id=?", target, id.User); e != nil {
				return e
			}
		}
	}
	token, e := s.rotate(r.Context(), tx, w, id, target, true)
	if e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	s.cookie(w, token)
	respond(w, 200, map[string]bool{"ok": true})
	return nil
}

func (s *Server) mergeUsage(ctx context.Context, tx *sql.Tx, source, target, room string) error {
	read := func(user string) (game.Stock, error) {
		var stock game.Stock
		var next sql.NullTime
		err := tx.QueryRowContext(ctx, "SELECT stock_count,refill_at FROM participation WHERE user_id=? AND room_id=?", user, room).Scan(&stock.Remaining, &next)
		if next.Valid {
			stock.NextAt = &next.Time
		}
		return game.RecoverStock(s.Now(), stock, s.Store.Limits), err
	}
	sourceStock, err := read(source)
	if err != nil {
		return err
	}
	targetStock, err := read(target)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, "INSERT INTO participation(user_id,room_id,stock_count,refill_at,offer_id,offer,consumed) SELECT ?,room_id,?,?,offer_id,offer,consumed FROM participation WHERE user_id=? AND room_id=?", target, sourceStock.Remaining, sourceStock.NextAt, source, room)
		return err
	}
	if err != nil {
		return err
	}
	merged := game.MergeStock(s.Now(), sourceStock, targetStock, s.Store.Limits)
	_, err = tx.ExecContext(ctx, "UPDATE participation SET stock_count=?,refill_at=? WHERE user_id=? AND room_id=?", merged.Remaining, merged.NextAt, target, room)
	return err
}
