package game

import (
	"math"
	mathrand "math/rand/v2"
	"time"
)

type Result struct {
	Reaction  string `json:"reaction"`
	Animation string `json:"animation"`
	Mutation  string `json:"mutation"`
	Share     bool   `json:"share"`
}

func Apply(s *State, a Action, now time.Time, r *mathrand.Rand) Result {
	// Recent tendencies decay by elapsed time and per interaction; cumulative totals stay separate.
	hours := math.Max(0, now.Sub(s.LastCare).Hours())
	decay := math.Pow(.5, hours/(24*30)) * .965
	for k, v := range s.Params {
		s.Params[k] = v * decay
	}
	for k, v := range a.Effects {
		s.Params[k] = math.Max(-100, math.Min(100, s.Params[k]+v))
	}
	if a.Category == "negative" {
		s.Params["negative"] = math.Min(100, s.Params["negative"]+8)
	}
	if s.CareDay != Day(now) {
		s.CareDay = Day(now)
		s.CareToday = 0
	}
	s.CareToday++
	s.EvolutionProgress = math.Min(4, s.EvolutionProgress+1/math.Sqrt(1+float64(s.CareToday)/4))
	s.Total++
	s.LastCare = now
	result := Result{Reaction: a.Reaction, Animation: a.Animation}
	if a.ID == "electric" && s.Params["electric"] > 30 {
		result.Reaction = "以前よりも刺激に強くなったようだ。電気のリズムに体を合わせている。"
	}
	if a.ID == "pet" && s.Params["fear"] > 30 {
		result.Reaction = "最初は警戒していたけれど、少しだけ手に近づいてきた。"
	}
	s.Observation = result.Reaction
	s.Mood = a.Mood
	s.MoodUntil = now.Add(30 * time.Second)
	if !s.Gene.Hatched && s.Total >= 3 {
		s.Gene.Hatched = true
		result.Mutation = "はじめまして、未知のきみ。卵が孵化した！"
		result.Animation = "hatch"
	} else if s.Gene.Hatched && now.Sub(s.LastMutation) >= 6*time.Hour && (s.EvolutionProgress >= 4 || now.Sub(s.LastMutation) >= 36*time.Hour || (now.Sub(s.LastMutation) >= 12*time.Hour && r.Float64() < .25+a.MutationBoost)) {
		result.Mutation = mutate(&s.Gene, s.Params, r)
		result.Animation = "mutate"
	}
	if result.Mutation != "" {
		s.EvolutionProgress = 0
		s.Gene.Mutations++
		s.LastMutation = now
		s.Observation = result.Mutation
		result.Share = true
	}
	if now.Sub(s.Born) >= 24*time.Hour && s.Total%25 == 0 {
		result.Share = true
	}
	return result
}
func different(old, n int, r *mathrand.Rand) int {
	if old < 0 || old >= n {
		return r.IntN(n)
	}
	v := r.IntN(n - 1)
	if v >= old {
		v++
	}
	return v
}
func mutate(g *Gene, p map[string]float64, r *mathrand.Rand) string {
	type option struct {
		weight float64
		change func() string
	}
	options := []option{
		{15, func() string {
			g.Palette = different(g.Palette, 12, r)
			return "体の色が、見たことのない色合いに変わった。"
		}},
		{10 + math.Max(0, p["strength"]), func() string {
			g.Body = different(g.Body-1, 6, r) + 1
			g.Arms = different(g.Arms, 7, r)
			return "体の輪郭と腕に、新しい変化が現れた。"
		}},
		{8 + math.Max(0, p["fear"]+p["curiosity"]*.4), func() string {
			g.EyeCount = different(g.EyeCount-1, 5, r) + 1
			g.Eyes = different(g.Eyes-1, 8, r) + 1
			return "こちらを見つめる目が、少し変わった。"
		}},
		{5 + math.Max(0, p["stress"]), func() string {
			g.Horns = different(g.Horns, 5, r)
			g.Pattern = different(g.Pattern, 7, r)
			return "身を守るような模様と器官が育ちはじめた。"
		}},
		{5 + math.Max(0, p["dark"]+p["light"]), func() string {
			g.Organ = different(g.Organ, 8, r)
			return "体の奥に、不思議な光を宿す器官が現れた。"
		}},
		{5 + math.Max(0, p["electric"]), func() string {
			g.Organ = 6
			g.Pattern = different(g.Pattern, 7, r)
			return "小さな機械のような器官が、静かに動きだした。"
		}},
		{8 + math.Max(0, p["affection"]), func() string {
			g.Mouth = different(g.Mouth-1, 6, r) + 1
			g.Expression = different(g.Expression, 4, r)
			return "表情が変わった。どこか、うれしそうに見える。"
		}},
		{8 + math.Max(0, p["mutation"]), func() string {
			g.Tentacles = different(g.Tentacles, 5, r)
			g.Tail = different(g.Tail, 6, r)
			return "ゆらゆら揺れる、新しい輪郭が確認された。"
		}},
		{6 + math.Max(0, p["sensitivity"]), func() string {
			g.Wings = different(g.Wings, 5, r)
			g.Ears = different(g.Ears, 6, r)
			return "空気を感じる器官が、違うかたちになった。"
		}},
		{6 + math.Max(0, p["cold"]), func() string {
			g.Ears = different(g.Ears, 6, r)
			g.Legs = different(g.Legs, 6, r)
			return "環境に適応するように、耳と足が変化した。"
		}},
		{6, func() string {
			g.Size = different(g.Size-1, 3, r) + 1
			g.Pattern = different(g.Pattern, 7, r)
			return "体の大きさと模様が、ゆっくり変化した。"
		}},
	}
	if p["negative"] > 8 && p["stress"] > 8 {
		options = append(options, option{10 + p["negative"]*.4, func() string {
			if g.Horns == 5 && g.Organ == 8 {
				g.Pattern = different(g.Pattern, 7, r)
			} else {
				g.Horns = 5
				g.Organ = 8
			}
			return "刺激への適応から、独特な防御器官が生まれた。"
		}})
	}
	total := 0.0
	for _, o := range options {
		total += o.weight
	}
	n := r.Float64() * total
	for _, o := range options {
		n -= o.weight
		if n <= 0 {
			return o.change()
		}
	}
	return options[0].change()
}
