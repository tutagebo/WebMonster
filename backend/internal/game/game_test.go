package game_test

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"michica/internal/game"
	"michica/internal/store"
	"os"
	"testing"
	"time"
)

func at(s string) time.Time {
	t, e := time.Parse(time.RFC3339, s)
	if e != nil {
		panic(e)
	}
	return t
}
func TestAllowance(t *testing.T) {
	base := at("2026-12-07T23:00:00+09:00")
	next := base.Add(4 * time.Hour)
	limits := game.Limits{Capacity: 4, Recovery: 4 * time.Hour}
	for _, tt := range []struct {
		name            string
		elapsed         time.Duration
		remaining, want int
		anchor          *time.Time
		wantNext        time.Duration
	}{
		{"new full stock", 0, 4, 4, nil, 0},
		{"remaining is immediately usable", time.Hour, 3, 3, &next, 4 * time.Hour},
		{"midnight does not reset", time.Hour, 0, 0, &next, 4 * time.Hour},
		{"before four hours", 4*time.Hour - time.Nanosecond, 0, 0, &next, 4 * time.Hour},
		{"exactly four hours", 4 * time.Hour, 0, 1, &next, 8 * time.Hour},
		{"eight hours", 8 * time.Hour, 0, 2, &next, 12 * time.Hour},
		{"twelve hours", 12 * time.Hour, 0, 3, &next, 16 * time.Hour},
		{"sixteen hours full", 16 * time.Hour, 0, 4, &next, 0},
		{"long absence capped", 30 * 24 * time.Hour, 0, 4, &next, 0},
		{"partial recovery keeps fraction", 5 * time.Hour, 1, 2, &next, 8 * time.Hour},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := game.Availability(base.Add(tt.elapsed), game.Stock{Remaining: tt.remaining, NextAt: tt.anchor}, limits)
			if got.Remaining != tt.want || got.Ready != (tt.want > 0) || got.Limit != 4 {
				t.Fatalf("got %+v", got)
			}
			if tt.wantNext == 0 {
				if got.NextAt != nil {
					t.Fatalf("full stock has timer: %v", got.NextAt)
				}
			} else if got.NextAt == nil || !got.NextAt.Equal(base.Add(tt.wantNext)) {
				t.Fatalf("next: %v", got.NextAt)
			}
		})
	}
}

func TestStockConsumption(t *testing.T) {
	base := at("2026-12-07T06:00:00+09:00")
	limits := game.Limits{Capacity: 4, Recovery: 4 * time.Hour}
	stock := game.Stock{Remaining: 4}
	for i := 0; i < 4; i++ {
		var ok bool
		stock, ok = game.UseStock(base.Add(time.Duration(i)*time.Hour), stock, limits)
		if !ok || stock.Remaining != 3-i || stock.NextAt == nil || !stock.NextAt.Equal(base.Add(4*time.Hour)) {
			t.Fatalf("spend %d: %+v", i, stock)
		}
	}
	if _, ok := game.UseStock(base.Add(4*time.Hour-time.Nanosecond), stock, limits); ok {
		t.Fatal("empty stock used early")
	}
	stock, ok := game.UseStock(base.Add(4*time.Hour), stock, limits)
	if !ok || stock.Remaining != 0 || !stock.NextAt.Equal(base.Add(8*time.Hour)) {
		t.Fatal("recovered charge unusable", stock)
	}
	stock = game.RecoverStock(base.Add(24*time.Hour), stock, limits)
	if stock.Remaining != 4 || stock.NextAt != nil {
		t.Fatal("full stock did not stop timer")
	}
	stock, ok = game.UseStock(base.Add(25*time.Hour), stock, limits)
	if !ok || stock.Remaining != 3 || !stock.NextAt.Equal(base.Add(29*time.Hour)) {
		t.Fatal("full stock banked extra time")
	}
}

func TestMergeStock(t *testing.T) {
	now := at("2026-12-07T08:00:00+09:00")
	early, late := now.Add(2*time.Hour), now.Add(4*time.Hour)
	limits := game.Limits{Capacity: 4, Recovery: 4 * time.Hour}
	for _, tt := range []struct{ source, target, want int }{{3, 3, 2}, {4, 1, 1}, {3, 0, 0}, {4, 4, 4}} {
		got := game.MergeStock(now, game.Stock{Remaining: tt.source, NextAt: &early}, game.Stock{Remaining: tt.target, NextAt: &late}, limits)
		if got.Remaining != tt.want {
			t.Fatalf("merge %+v: %+v", tt, got)
		}
		if tt.want == 4 && got.NextAt != nil {
			t.Fatal("full stock timer")
		}
		if tt.want < 4 && (got.NextAt == nil || !got.NextAt.Equal(late)) {
			t.Fatal("merge reset timer", got)
		}
	}
}

func pool(t *testing.T) []game.Action {
	t.Helper()
	as, e := store.LoadActions("../../data/actions.json")
	if e != nil {
		t.Fatal(e)
	}
	return as
}
func TestChoicesAndConditions(t *testing.T) {
	as := pool(t)
	now := at("2026-12-07T00:00:00Z")
	s := game.New(now)
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 4000; i++ {
		choices, e := game.Draw(as, s, now, r)
		if e != nil {
			t.Fatal(e)
		}
		ids := map[string]bool{}
		risky := false
		for _, a := range choices {
			if ids[a.ID] {
				t.Fatal("duplicate")
			}
			ids[a.ID] = true
			risky = risky || a.Category == "unknown" || a.Category == "negative"
			b, _ := json.Marshal(a.Public())
			var fields map[string]any
			_ = json.Unmarshal(b, &fields)
			for _, key := range []string{"category", "effects", "weight", "condition", "mutationBoost"} {
				if _, exists := fields[key]; exists {
					t.Fatal("internal action detail exposed")
				}
			}
		}
		if len(choices) != 4 || !risky {
			t.Fatal("invalid choices")
		}
	}
	for _, a := range as {
		if a.Category != "special" {
			continue
		}
		switch a.ID {
		case "organ-song":
			if game.Eligible(a, s, now) {
				t.Fatal("organ condition")
			}
			s.Gene.Hatched = true
			s.Gene.Organ = 1
			if !game.Eligible(a, s, now) {
				t.Fatal("organ not unlocked")
			}
		case "fear-letter":
			if game.Eligible(a, s, now) {
				t.Fatal("personality condition")
			}
			s.Params["fear"] = 30
			if !game.Eligible(a, s, now) {
				t.Fatal("personality not unlocked")
			}
		case "old-memory":
			if game.Eligible(a, s, now) {
				t.Fatal("history condition")
			}
			s.Total = 40
			if !game.Eligible(a, s, now) {
				t.Fatal("history not unlocked")
			}
		case "anniversary":
			if game.Eligible(a, s, now) {
				t.Fatal("age condition")
			}
			if !game.Eligible(a, s, now.Add(7*24*time.Hour)) {
				t.Fatal("age not unlocked")
			}
		case "winter-star":
			if !game.Eligible(a, s, now) || game.Eligible(a, s, now.AddDate(0, 1, 0)) {
				t.Fatal("season condition")
			}
		}
	}
}
func TestHatchAndReadaptation(t *testing.T) {
	as := pool(t)
	s := game.New(at("2026-12-07T00:00:00Z"))
	r := rand.New(rand.NewPCG(3, 4))
	for i := 0; i < 3; i++ {
		game.Apply(&s, as[0], s.LastCare.Add(4*time.Hour), r)
		if s.Gene.Hatched != (i == 2) {
			t.Fatal("hatch timing")
		}
	}
	for i := 0; i < 100; i++ {
		game.Apply(&s, as[0], s.LastCare.Add(4*time.Hour), r)
	}
	if s.Params["strength"] < 50 {
		t.Fatal("expected strength")
	}
	var pet game.Action
	for _, a := range as {
		if a.ID == "pet" {
			pet = a
		}
	}
	for i := 0; i < 200; i++ {
		game.Apply(&s, pet, s.LastCare.Add(4*time.Hour), r)
	}
	if s.Params["strength"] > 2 || s.Params["affection"] < 50 {
		t.Fatal("recent tendencies did not adapt")
	}
}
func TestTenYearSimulation(t *testing.T) {
	as := pool(t)
	results := []map[string]any{}
	for policyIndex, policy := range []string{"positive", "negative", "unknown", "random"} {
		s := game.New(at("2026-01-01T00:00:00Z"))
		s.Gene.Seed = 42
		r := rand.New(rand.NewPCG(uint64(policyIndex+1), 7))
		selected := []game.Action{}
		for _, a := range as {
			if a.Category == policy || policy == "random" {
				selected = append(selected, a)
			}
		}
		changes := map[string]int{}
		seen := map[string]bool{}
		lastYear := uint64(0)
		for i := 0; i < 3650*4; i++ {
			before := s.Gene
			action := selected[r.IntN(len(selected))]
			game.Apply(&s, action, s.Born.Add(time.Duration(i)*6*time.Hour), r)
			if !game.Valid(s.Gene) {
				t.Fatalf("invalid gene %s %d", policy, i)
			}
			for _, v := range s.Params {
				if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 100.001 {
					t.Fatal("unbounded parameter")
				}
			}
			if s.Gene.Mutations > before.Mutations {
				if before.Horns != s.Gene.Horns {
					changes["horns"]++
				}
				if before.Eyes != s.Gene.Eyes {
					changes["eyes"]++
				}
				if before.Mouth != s.Gene.Mouth {
					changes["mouth"]++
				}
				if before.Organ != s.Gene.Organ {
					changes["organ"]++
				}
				b, _ := json.Marshal(s.Gene)
				seen[string(b)] = true
			}
			if i == 365*9*4 {
				lastYear = s.Gene.Mutations
			}
		}
		if s.Gene.Mutations-lastYear < 100 || len(seen) < 1000 {
			t.Fatal("evolution stalled")
		}
		t.Logf("%s: %d mutations; final year %d; changes %v", policy, s.Gene.Mutations, s.Gene.Mutations-lastYear, changes)
		results = append(results, map[string]any{"policy": policy, "years": 10, "actions": s.Total, "mutations": s.Gene.Mutations, "finalYearMutations": s.Gene.Mutations - lastYear, "changes": changes, "finalParams": s.Params})
	}
	p := results[0]["changes"].(map[string]int)
	n := results[1]["changes"].(map[string]int)
	if n["horns"] <= p["horns"] || n["eyes"] <= p["eyes"] || p["mouth"] <= n["mouth"] {
		t.Fatal("policies did not lead to distinct tendencies")
	}
	if path := os.Getenv("SIMULATION_REPORT"); path != "" {
		b, _ := json.MarshalIndent(results, "", "  ")
		if e := os.WriteFile(path, b, 0644); e != nil {
			t.Fatal(e)
		}
	}
}
