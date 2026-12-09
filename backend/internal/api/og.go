package api

import (
	"encoding/json"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"michica/internal/game"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type palette struct {
	Colors []string `json:"colors"`
}
type bodyManifest struct {
	Anchors map[string][2]int   `json:"anchors"`
	Eyes    map[string][][2]int `json:"eyes"`
}
type manifest struct {
	Palettes   []palette               `json:"palettes"`
	BaseColors []string                `json:"baseColors"`
	Bodies     map[string]bodyManifest `json:"bodies"`
	Layers     []string                `json:"layers"`
}

func rgba(hex string) color.NRGBA {
	v, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}
func (s *Server) sprite(g game.Gene) (*image.NRGBA, error) {
	if !game.Valid(g) {
		return nil, fmt.Errorf("unsupported gene version")
	}
	raw, e := os.ReadFile(filepath.Join(s.Assets, "manifests/parts.json"))
	if e != nil {
		return nil, e
	}
	var m manifest
	if e = json.Unmarshal(raw, &m); e != nil {
		return nil, e
	}
	out := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	load := func(kind string, id int) (*image.NRGBA, error) {
		f, e := os.Open(filepath.Join(s.Assets, "creatures", kind, strconv.Itoa(id)+".png"))
		if e != nil {
			return nil, e
		}
		defer f.Close()
		src, e := png.Decode(f)
		if e != nil {
			return nil, e
		}
		im := image.NewNRGBA(src.Bounds())
		draw.Draw(im, im.Bounds(), src, image.Point{}, draw.Src)
		for y := 0; y < 64; y++ {
			for x := 0; x < 64; x++ {
				c := im.NRGBAAt(x, y)
				for i, base := range m.BaseColors {
					b := rgba(base)
					if c.R == b.R && c.G == b.G && c.B == b.B && c.A > 0 {
						t := rgba(m.Palettes[g.Palette].Colors[i])
						t.A = c.A
						im.SetNRGBA(x, y, t)
						break
					}
				}
			}
		}
		return im, nil
	}
	if !g.Hatched {
		im, e := load("eggs", g.Egg)
		if e != nil {
			return nil, e
		}
		draw.Draw(out, image.Rect(32, 28, 96, 92), im, image.Point{}, draw.Over)
		return out, nil
	}
	ids := map[string]int{"bodies": g.Body, "eyes": g.Eyes, "mouths": g.Mouth, "arms": g.Arms, "legs": g.Legs, "ears": g.Ears, "horns": g.Horns, "wings": g.Wings, "tails": g.Tail, "tentacles": g.Tentacles, "patterns": g.Pattern, "organs": g.Organ}
	b := m.Bodies[strconv.Itoa(g.Body)]
	body, e := load("bodies", g.Body)
	if e != nil {
		return nil, e
	}
	for _, kind := range m.Layers {
		if ids[kind] == 0 {
			continue
		}
		im, e := load(kind, ids[kind])
		if e != nil {
			return nil, e
		}
		if kind == "patterns" {
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					if body.NRGBAAt(x, y).A == 0 || body.NRGBAAt(x, y) == rgba(m.Palettes[g.Palette].Colors[0]) {
						im.SetNRGBA(x, y, color.NRGBA{})
					}
				}
			}
		}
		positions := [][2]int{b.Anchors[kind]}
		if kind == "eyes" {
			positions = b.Eyes[strconv.Itoa(g.EyeCount)]
		}
		for _, p := range positions {
			draw.Draw(out, image.Rect(p[0], p[1]-4, p[0]+64, p[1]+60), im, image.Point{}, draw.Over)
		}
	}
	if g.Size != 2 {
		scaled := image.NewNRGBA(out.Bounds())
		size := 112
		if g.Size == 3 {
			size = 140
		}
		offset := (128 - size) / 2
		for y := 0; y < 128; y++ {
			for x := 0; x < 128; x++ {
				sx := (x - offset) * 128 / size
				sy := (y - offset) * 128 / size
				if sx >= 0 && sx < 128 && sy >= 0 && sy < 128 {
					scaled.SetNRGBA(x, y, out.NRGBAAt(sx, sy))
				}
			}
		}
		out = scaled
	}
	return out, nil
}
func (s *Server) roomState(r *http.Request, id string) (string, string, game.State, error) {
	var name, cn string
	var raw []byte
	var st game.State
	e := s.Store.DB.QueryRowContext(r.Context(), "SELECT name,creature_name,state FROM rooms WHERE id=?", id).Scan(&name, &cn, &raw)
	if e == nil {
		e = json.Unmarshal(raw, &st)
	}
	return name, cn, st, e
}
func (s *Server) ogImage(w http.ResponseWriter, r *http.Request) {
	limited, limitErr := s.limited(r, "og", 30)
	if limitErr != nil {
		http.Error(w, "image unavailable", 503)
		return
	}
	if limited {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "please try again later", 429)
		return
	}
	id := strings.TrimSuffix(r.PathValue("id"), ".png")
	_, _, st, e := s.roomState(r, id)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	sprite, e := s.sprite(st.Gene)
	if e != nil {
		http.Error(w, "image unavailable", 500)
		return
	}
	out := image.NewNRGBA(image.Rect(0, 0, 1200, 630))
	draw.Draw(out, out.Bounds(), image.NewUniform(rgba("#e9e5cf")), image.Point{}, draw.Src)
	for y := 20; y < 630; y += 24 {
		for x := 20; x < 1200; x += 24 {
			out.SetNRGBA(x, y, rgba("#c4cbb2"))
		}
	}
	draw.Draw(out, image.Rect(50, 40, 1150, 590), image.NewUniform(rgba("#283c3c")), image.Point{}, draw.Src)
	draw.Draw(out, image.Rect(58, 48, 1142, 582), image.NewUniform(rgba("#b6c6ae")), image.Point{}, draw.Src)
	// Nearest-neighbor 4×: share images include the exact versioned current creature.
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			c := sprite.NRGBAAt(x/4, y/4)
			if c.A > 0 {
				out.SetNRGBA(344+x, 36+y, c)
			}
		}
	}
	for i := 0; i < 4; i++ {
		draw.Draw(out, image.Rect(516+i*44, 530, 544+i*44, 538), image.NewUniform(rgba("#6c8e7b")), image.Point{}, draw.Src)
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public,max-age=60")
	_ = png.Encode(w, out)
}
func (s *Server) roomHTML(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name, cn, _, e := s.roomState(r, id)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	source, e := os.ReadFile(filepath.Join(s.Frontend, "index.html"))
	if e != nil {
		http.Error(w, "frontend build required", 503)
		return
	}
	escape := html.EscapeString
	title := escape(name + " | " + s.AppName)
	description := escape(cn + "を、いっしょに育てよう。誰も未来の姿を知らない生命体。")
	roomURL := escape(s.PublicURL + "/rooms/" + id)
	og := escape(s.PublicURL + "/og/" + id + ".png")
	tags := fmt.Sprintf(`<meta property="og:type" content="website"><meta property="og:title" content="%s"><meta property="og:description" content="%s"><meta property="og:url" content="%s"><meta property="og:image" content="%s"><meta property="og:image:width" content="1200"><meta property="og:image:height" content="630"><meta name="twitter:card" content="summary_large_image">`, title, description, roomURL, og)
	page := strings.Replace(string(source), "</head>", tags+"</head>", 1)
	start := strings.Index(page, "<title>")
	end := strings.Index(page, "</title>")
	if start >= 0 && end > start {
		page = page[:start] + "<title>" + title + page[end:]
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(page))
}
