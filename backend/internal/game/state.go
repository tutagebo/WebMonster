package game

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"time"
)

func New(now time.Time) State {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	seed := binary.LittleEndian.Uint64(b[:]) % 9007199254740991
	return State{Gene: Gene{Schema: 1, Seed: seed, AssetVersion: 1, RendererVersion: 1, Egg: int(seed%3) + 1, Body: 1, Size: 2, Palette: int(seed % 12), Eyes: 1, EyeCount: 2, Mouth: 1, Arms: 1, Legs: 1}, Params: map[string]float64{}, Born: now, LastCare: now, LastMutation: now, Observation: "殻の奥で、小さな鼓動が聞こえる。"}
}
func Clone(s State) State { b, _ := json.Marshal(s); var c State; _ = json.Unmarshal(b, &c); return c }
func Valid(g Gene) bool {
	return g.Schema == 1 && g.AssetVersion == 1 && g.RendererVersion == 1 && g.Egg >= 1 && g.Egg <= 3 && g.Body >= 1 && g.Body <= 6 && g.Size >= 1 && g.Size <= 3 && g.Palette >= 0 && g.Palette < 12 && g.Eyes >= 1 && g.Eyes <= 8 && g.EyeCount >= 1 && g.EyeCount <= 5 && g.Mouth >= 1 && g.Mouth <= 6 && g.Arms >= 0 && g.Arms <= 6 && g.Legs >= 0 && g.Legs <= 5 && g.Ears >= 0 && g.Ears <= 5 && g.Horns >= 0 && g.Horns <= 5 && g.Wings >= 0 && g.Wings <= 4 && g.Tail >= 0 && g.Tail <= 5 && g.Tentacles >= 0 && g.Tentacles <= 4 && g.Pattern >= 0 && g.Pattern <= 6 && g.Organ >= 0 && g.Organ <= 8
}
