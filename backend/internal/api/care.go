package api

import (
	"encoding/json"
	"michica/internal/game"
	"net/http"
)

func (s *Server) care(w http.ResponseWriter, r *http.Request, id identity, rid string) error {
	var input struct {
		OfferID  string `json:"offerId"`
		ActionID string `json:"actionId"`
	}
	if e := decode(w, r, &input); e != nil {
		return e
	}
	if len(input.OfferID) != 32 || len(input.ActionID) > 64 {
		return fail(400, "選択肢を確認してください。")
	}
	tx, e := s.Store.DB.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	room, p, e := s.lockRoom(r.Context(), tx, id, rid)
	if e != nil {
		return e
	}
	now := s.Now()
	stock, ready := game.UseStock(now, p.Stock, s.Store.Limits)
	if !ready {
		return fail(409, "お世話のストックがありません。次の1回分が回復するまでお待ちください。")
	}
	if p.Consumed || !p.OfferID.Valid || p.OfferID.String != input.OfferID {
		return fail(409, "この選択肢は使用済み、または更新されています。")
	}
	var action *game.Action
	for i := range p.Offer {
		if p.Offer[i].ID == input.ActionID {
			action = &p.Offer[i]
			break
		}
	}
	if action == nil {
		return fail(400, "提示された選択肢から選んでください。")
	}
	before := room.State.Gene
	result := game.Apply(&room.State, *action, now, game.RNG())
	raw, e := json.Marshal(room.State)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(r.Context(), "UPDATE rooms SET state=? WHERE id=?", raw, rid); e != nil {
		return e
	}
	if _, e = tx.ExecContext(r.Context(), "UPDATE participation SET stock_count=?,refill_at=?,consumed=TRUE WHERE user_id=? AND room_id=?", stock.Remaining, stock.NextAt, id.User, rid); e != nil {
		return e
	}
	if _, e = tx.ExecContext(r.Context(), "INSERT INTO care_history(room_id,action_id,action_name,reaction,animation,created_at) VALUES(?,?,?,?,?,?)", rid, action.ID, action.Name, result.Reaction, result.Animation, now); e != nil {
		return e
	}
	if result.Mutation != "" {
		b, _ := json.Marshal(before)
		a, _ := json.Marshal(room.State.Gene)
		if _, e = tx.ExecContext(r.Context(), "INSERT INTO evolution_history(room_id,before_gene,after_gene,description,observation,total,age_days,asset_version,renderer_version,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)", rid, b, a, result.Mutation, result.Reaction, room.State.Total, max(0, int(now.Sub(room.State.Born).Hours()/24)), room.State.Gene.AssetVersion, room.State.Gene.RendererVersion, now); e != nil {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	respond(w, 200, result)
	return nil
}
