package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"michica/internal/game"
	"net/http"
	"time"
)

type lockedRoom struct {
	ID           string
	Name         string
	CreatureName string
	Description  string
	Owner        sql.NullString
	Official     bool
	State        game.State
}
type participation struct {
	Stock    game.Stock
	OfferID  sql.NullString
	Offer    []game.Action
	Consumed bool
}

func (s *Server) lockRoom(ctx context.Context, tx *sql.Tx, id identity, rid string) (lockedRoom, participation, error) {
	var room lockedRoom
	var p participation
	if e := lockIdentity(ctx, tx, id); e != nil {
		return room, p, e
	}
	var raw []byte
	e := tx.QueryRowContext(ctx, "SELECT id,name,creature_name,description,owner_id,official,state FROM rooms WHERE id=? FOR UPDATE", rid).Scan(&room.ID, &room.Name, &room.CreatureName, &room.Description, &room.Owner, &room.Official, &raw)
	if errors.Is(e, sql.ErrNoRows) {
		return room, p, fail(404, "研究室が見つかりません。URLを確認してください。")
	}
	if e != nil {
		return room, p, e
	}
	if e = json.Unmarshal(raw, &room.State); e != nil {
		return room, p, e
	}
	_, e = tx.ExecContext(ctx, "INSERT IGNORE INTO participation(user_id,room_id,stock_count) VALUES(?,?,?)", id.User, rid, s.Store.Limits.Capacity)
	if e != nil {
		return room, p, e
	}
	var offer []byte
	var next sql.NullTime
	e = tx.QueryRowContext(ctx, "SELECT stock_count,refill_at,offer_id,offer,consumed FROM participation WHERE user_id=? AND room_id=? FOR UPDATE", id.User, rid).Scan(&p.Stock.Remaining, &next, &p.OfferID, &offer, &p.Consumed)
	if e != nil {
		return room, p, e
	}
	if next.Valid {
		p.Stock.NextAt = &next.Time
	}
	p.Stock = game.RecoverStock(s.Now(), p.Stock, s.Store.Limits)
	if _, e = tx.ExecContext(ctx, "UPDATE participation SET stock_count=?,refill_at=? WHERE user_id=? AND room_id=?", p.Stock.Remaining, p.Stock.NextAt, id.User, rid); e != nil {
		return room, p, e
	}
	if len(offer) > 0 {
		e = json.Unmarshal(offer, &p.Offer)
	}
	return room, p, e
}
func (s *Server) allowance(p participation) game.Allowance {
	return game.Availability(s.Now(), p.Stock, s.Store.Limits)
}
func (s *Server) room(w http.ResponseWriter, r *http.Request, id identity, rid string) error {
	tx, e := s.Store.DB.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	room, p, e := s.lockRoom(r.Context(), tx, id, rid)
	if e != nil {
		return e
	}
	allowance := s.allowance(p)
	choices := []game.PublicAction{}
	offerID := ""
	if allowance.Ready {
		if !p.OfferID.Valid || p.Consumed || len(p.Offer) != 4 {
			p.Offer, e = game.Draw(s.Store.Actions, room.State, s.Now(), game.RNG())
			if e != nil {
				return e
			}
			p.OfferID = sql.NullString{String: random(16), Valid: true}
			p.Consumed = false
			raw, _ := json.Marshal(p.Offer)
			if _, e = tx.ExecContext(r.Context(), "UPDATE participation SET offer_id=?,offer=?,consumed=FALSE WHERE user_id=? AND room_id=?", p.OfferID.String, raw, id.User, rid); e != nil {
				return e
			}
		}
		offerID = p.OfferID.String
		for _, a := range p.Offer {
			choices = append(choices, a.Public())
		}
	}
	var favorite bool
	if e = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM favorites WHERE user_id=? AND room_id=?)", id.User, rid).Scan(&favorite); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	care, e := s.careRecords(r.Context(), rid, 0, 8)
	if e != nil {
		return e
	}
	age := max(0, int(s.Now().Sub(room.State.Born).Hours()/24))
	dormant := s.Now().Sub(room.State.LastCare) > 7*24*time.Hour
	respond(w, 200, map[string]any{"id": room.ID, "name": room.Name, "creatureName": room.CreatureName, "description": room.Description, "official": room.Official, "owner": id.Auth && room.Owner.String == id.User, "favorite": favorite, "gene": room.State.Gene, "total": room.State.Total, "born": room.State.Born, "ageDays": age, "observation": room.State.Observation, "dormant": dormant, "allowance": allowance, "offerId": offerID, "choices": choices, "recent": care, "serverTime": s.Now()})
	return nil
}
