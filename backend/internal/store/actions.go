package store

import (
	"encoding/json"
	"fmt"
	"michica/internal/game"
	"os"
	"time"
)

func LoadActions(path string) ([]game.Action, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var as []game.Action
	if e = json.Unmarshal(b, &as); e != nil {
		return nil, e
	}
	ids := map[string]bool{}
	for _, a := range as {
		if a.ID == "" || ids[a.ID] || a.Weight <= 0 {
			return nil, fmt.Errorf("invalid/duplicate action %q", a.ID)
		}
		ids[a.ID] = true
	}
	_, e = game.Draw(as, game.New(time.Now()), time.Now(), game.RNG())
	return as, e
}
