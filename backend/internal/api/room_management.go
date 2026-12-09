package api

import (
	"encoding/json"
	"michica/internal/game"
	"net/http"
	"strings"
)

type roomInput struct {
	Name         string `json:"name"`
	CreatureName string `json:"creatureName"`
	Description  string `json:"description"`
}

func (in *roomInput) valid() bool {
	in.Name = strings.TrimSpace(in.Name)
	in.CreatureName = strings.TrimSpace(in.CreatureName)
	in.Description = strings.TrimSpace(in.Description)
	return validText(in.Name, 1, 60) && validText(in.CreatureName, 1, 40) && validText(in.Description, 0, 600)
}
func (s *Server) createRoom(w http.ResponseWriter, r *http.Request, id identity) error {
	if !id.Auth {
		return fail(401, "研究室の作成にはログインが必要です。")
	}
	var input roomInput
	if e := decode(w, r, &input); e != nil {
		return e
	}
	if !input.valid() {
		return fail(400, "研究室名60文字、名前40文字、説明600文字以内で入力してください。")
	}
	tx, e := s.Store.DB.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = lockIdentity(r.Context(), tx, id); e != nil {
		return e
	}
	var count int
	if e = tx.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM rooms WHERE owner_id=?", id.User).Scan(&count); e != nil {
		return e
	}
	if count >= 20 {
		return fail(409, "作成できる研究室は20室までです。")
	}
	rid := random(16)
	state, _ := json.Marshal(game.New(s.Now()))
	_, e = tx.ExecContext(r.Context(), "INSERT INTO rooms(id,owner_id,name,creature_name,description,state,created_at) VALUES(?,?,?,?,?,?,?)", rid, id.User, input.Name, input.CreatureName, input.Description, state, s.Now())
	if e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	respond(w, 201, map[string]string{"id": rid})
	return nil
}
func (s *Server) manageRoom(w http.ResponseWriter, r *http.Request, id identity, room string) error {
	if !id.Auth {
		return fail(401, "ログインしてください。")
	}
	var input roomInput
	if e := decode(w, r, &input); e != nil {
		return e
	}
	if !input.valid() {
		return fail(400, "入力文字数を確認してください。")
	}
	result, e := s.Store.DB.ExecContext(r.Context(), "UPDATE rooms SET name=?,creature_name=?,description=? WHERE id=? AND owner_id=?", input.Name, input.CreatureName, input.Description, room, id.User)
	if e != nil {
		return e
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		var count int
		_ = s.Store.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM rooms WHERE id=? AND owner_id=?", room, id.User).Scan(&count)
		if count == 0 {
			return fail(403, "この研究室を管理する権限がありません。")
		}
	}
	respond(w, 200, map[string]bool{"ok": true})
	return nil
}
func (s *Server) favorite(w http.ResponseWriter, r *http.Request, id identity, room string) error {
	if !id.Auth {
		return fail(401, "お気に入りの保存にはログインが必要です。")
	}
	var exists int
	if e := s.Store.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM rooms WHERE id=?", room).Scan(&exists); e != nil {
		return e
	}
	if exists == 0 {
		return fail(404, "研究室が見つかりません。")
	}
	query := "INSERT IGNORE INTO favorites(user_id,room_id) VALUES(?,?)"
	if r.Method == "DELETE" {
		query = "DELETE FROM favorites WHERE user_id=? AND room_id=?"
	}
	_, e := s.Store.DB.ExecContext(r.Context(), query, id.User, room)
	if e == nil {
		respond(w, 200, map[string]bool{"ok": true})
	}
	return e
}
func (s *Server) myRooms(w http.ResponseWriter, r *http.Request, id identity) error {
	if !id.Auth {
		return fail(401, "ログインしてください。")
	}
	rows, e := s.Store.DB.QueryContext(r.Context(), "SELECT r.id,r.name,r.creature_name,r.state,r.owner_id=? FROM rooms r WHERE r.owner_id=? OR EXISTS(SELECT 1 FROM favorites f WHERE f.room_id=r.id AND f.user_id=?) ORDER BY r.created_at DESC", id.User, id.User, id.User)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var rid, name, cn string
		var raw []byte
		var owner bool
		if e = rows.Scan(&rid, &name, &cn, &raw, &owner); e != nil {
			return e
		}
		var state game.State
		if e = json.Unmarshal(raw, &state); e != nil {
			return e
		}
		items = append(items, map[string]any{"id": rid, "name": name, "creatureName": cn, "gene": state.Gene, "owner": owner, "total": state.Total})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	respond(w, 200, items)
	return nil
}
