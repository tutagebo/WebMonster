package game_test

import (
	"math/rand/v2"
	"michica/internal/game"
	"testing"
	"time"
)

func TestCrowdDoesNotAccelerateWithoutTime(t *testing.T) {
	as := pool(t)
	now := at("2026-12-01T00:00:00Z")
	s := game.New(now)
	r := rand.New(rand.NewPCG(5, 6))
	for i := 0; i < 10000; i++ {
		game.Apply(&s, as[i%len(as)], now, r)
	}
	if s.Gene.Mutations != 1 {
		t.Fatal("crowd bypassed evolution time interval", s.Gene.Mutations)
	}
	game.Apply(&s, as[0], now.Add(6*time.Hour), r)
	if s.Gene.Mutations != 2 {
		t.Fatal("time did not unlock evolution")
	}
}
func TestExclusiveNegativeAdaptation(t *testing.T) {
	as := pool(t)
	var positive, negative game.Action
	for _, a := range as {
		if a.ID == "pet" {
			positive = a
		}
		if a.ID == "surprise" {
			negative = a
		}
	}
	for _, a := range []game.Action{positive, negative} {
		s := game.New(at("2026-01-01T00:00:00Z"))
		r := rand.New(rand.NewPCG(9, 10))
		found := false
		for i := 0; i < 3000; i++ {
			game.Apply(&s, a, s.Born.Add(time.Duration(i)*12*time.Hour), r)
			if s.Gene.Horns == 5 || s.Gene.Organ == 8 {
				found = true
			}
		}
		if a.Category == "positive" && found {
			t.Fatal("exclusive adaptation appeared without negative stimulus")
		}
		if a.Category == "negative" && !found {
			t.Fatal("negative adaptation never appeared")
		}
	}
}
