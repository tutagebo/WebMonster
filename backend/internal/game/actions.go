package game

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	mathrand "math/rand/v2"
	"time"
)

func Eligible(a Action, s State, now time.Time) bool {
	c := a.Condition
	return (!c.Hatched || s.Gene.Hatched) && (c.MinDays == 0 || now.Sub(s.Born) >= time.Duration(c.MinDays)*24*time.Hour) && s.Total >= c.MinTotal && (c.Organ == 0 || s.Gene.Organ == c.Organ) && (c.Month == 0 || int(now.In(JST).Month()) == c.Month) && (c.Param == "" || s.Params[c.Param] >= c.MinValue)
}
func Draw(pool []Action, s State, now time.Time, r *mathrand.Rand) ([]Action, error) {
	eligible := []Action{}
	risky := []Action{}
	for _, a := range pool {
		if Eligible(a, s, now) && a.Weight > 0 {
			eligible = append(eligible, a)
			if a.Category == "negative" || a.Category == "unknown" {
				risky = append(risky, a)
			}
		}
	}
	if len(eligible) < 4 || len(risky) == 0 {
		return nil, fmt.Errorf("action pool needs four eligible actions and a risky action")
	}
	pick := func(as []Action) Action {
		total := 0.0
		for _, a := range as {
			total += a.Weight
		}
		n := r.Float64() * total
		for _, a := range as {
			n -= a.Weight
			if n <= 0 {
				return a
			}
		}
		return as[len(as)-1]
	}
	result := []Action{pick(risky)}
	for len(result) < 4 {
		a := pick(eligible)
		duplicate := false
		for _, b := range result {
			duplicate = duplicate || a.ID == b.ID
		}
		if !duplicate {
			result = append(result, a)
		}
	}
	r.Shuffle(4, func(i, j int) { result[i], result[j] = result[j], result[i] })
	return result, nil
}
func RNG() *mathrand.Rand {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return mathrand.New(mathrand.NewPCG(binary.LittleEndian.Uint64(b[:8]), binary.LittleEndian.Uint64(b[8:])))
}
