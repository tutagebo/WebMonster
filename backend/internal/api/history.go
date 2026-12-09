package api

import (
	"context"
	"encoding/json"
	"michica/internal/game"
	"net/http"
	"strconv"
	"time"
)

type CareRecord struct {
	ID        uint64    `json:"id"`
	Name      string    `json:"name"`
	Reaction  string    `json:"reaction"`
	Animation string    `json:"animation"`
	At        time.Time `json:"at"`
}
type EvolutionRecord struct {
	ID          uint64    `json:"id"`
	Before      game.Gene `json:"before"`
	After       game.Gene `json:"after"`
	Description string    `json:"description"`
	Observation string    `json:"observation"`
	Total       uint64    `json:"total"`
	Age         int       `json:"ageDays"`
	At          time.Time `json:"at"`
}

func (s *Server) careRecords(ctx context.Context, rid string, before uint64, limit int) ([]CareRecord, error) {
	rows, e := s.Store.DB.QueryContext(ctx, "SELECT id,action_name,reaction,animation,created_at FROM care_history WHERE room_id=? AND (?=0 OR id<?) ORDER BY id DESC LIMIT ?", rid, before, before, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	items := []CareRecord{}
	for rows.Next() {
		var c CareRecord
		if e = rows.Scan(&c.ID, &c.Name, &c.Reaction, &c.Animation, &c.At); e != nil {
			return nil, e
		}
		items = append(items, c)
	}
	return items, rows.Err()
}
func (s *Server) history(w http.ResponseWriter, r *http.Request, rid string) error {
	var exists int
	if e := s.Store.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM rooms WHERE id=?", rid).Scan(&exists); e != nil {
		return e
	}
	if exists == 0 {
		return fail(404, "研究室が見つかりません。")
	}
	before, _ := strconv.ParseUint(r.URL.Query().Get("before"), 10, 64)
	if r.URL.Query().Get("kind") == "care" {
		items, e := s.careRecords(r.Context(), rid, before, 21)
		if e != nil {
			return e
		}
		var next uint64
		if len(items) > 20 {
			items = items[:20]
			next = items[19].ID
		}
		respond(w, 200, map[string]any{"items": items, "next": next})
		return nil
	}
	rows, e := s.Store.DB.QueryContext(r.Context(), "SELECT id,before_gene,after_gene,description,observation,total,age_days,created_at FROM evolution_history WHERE room_id=? AND (?=0 OR id<?) ORDER BY id DESC LIMIT 21", rid, before, before)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []EvolutionRecord{}
	for rows.Next() {
		var c EvolutionRecord
		var b, a []byte
		if e = rows.Scan(&c.ID, &b, &a, &c.Description, &c.Observation, &c.Total, &c.Age, &c.At); e != nil {
			return e
		}
		if e = json.Unmarshal(b, &c.Before); e != nil {
			return e
		}
		if e = json.Unmarshal(a, &c.After); e != nil {
			return e
		}
		items = append(items, c)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	var next uint64
	if len(items) > 20 {
		items = items[:20]
		next = items[19].ID
	}
	respond(w, 200, map[string]any{"items": items, "next": next})
	return nil
}
