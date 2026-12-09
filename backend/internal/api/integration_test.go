package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"image/png"
	"michica/internal/game"
	"michica/internal/store"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testClient struct {
	client *http.Client
	base   string
	csrf   string
	t      *testing.T
}

func (c *testClient) request(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var b bytes.Buffer
	if body != nil {
		if e := json.NewEncoder(&b).Encode(body); e != nil {
			c.t.Fatal(e)
		}
	}
	r, _ := http.NewRequest(method, c.base+"/api/"+path, &b)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost:8080")
	r.Header.Set("X-CSRF-Token", c.csrf)
	res, e := c.client.Do(r)
	if e != nil {
		c.t.Fatal(e)
	}
	defer res.Body.Close()
	var result map[string]any
	if e = json.NewDecoder(res.Body).Decode(&result); e != nil {
		c.t.Fatal(e)
	}
	return res.StatusCode, result
}
func (c *testClient) session() {
	code, res := c.request("GET", "session", nil)
	if code != 200 {
		c.t.Fatalf("session %d %v", code, res)
	}
	c.csrf = res["csrf"].(string)
}
func (c *testClient) room(id string) map[string]any {
	code, res := c.request("GET", "rooms/"+id, nil)
	if code != 200 {
		c.t.Fatalf("room %d %v", code, res)
	}
	return res
}
func (c *testClient) care(id string, room map[string]any) int {
	choices := room["choices"].([]any)
	code, _ := c.request("POST", "rooms/"+id+"/care", map[string]any{"offerId": room["offerId"], "actionId": choices[0].(map[string]any)["id"]})
	return code
}

type serviceFixture struct {
	store  *store.Store
	server *Server
	http   *httptest.Server
	now    *atomic.Int64
}

func (f *serviceFixture) client(t *testing.T) *testClient {
	t.Helper()
	jar, e := cookiejar.New(nil)
	if e != nil {
		t.Fatal(e)
	}
	c := &testClient{&http.Client{Jar: jar, Timeout: 15 * time.Second}, f.http.URL, "", t}
	c.session()
	return c
}

// Each fixture starts from empty app tables in an explicitly named test database.
// Do not use t.Parallel: tests intentionally share this one database.
func newServiceFixture(t *testing.T) *serviceFixture {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is required for real-MySQL integration tests")
	}
	cfg, e := mysql.ParseDSN(dsn)
	if e != nil || !strings.HasSuffix(cfg.DBName, "_test") {
		t.Fatal("integration database must end in _test")
	}
	actions, e := store.LoadActions("../../data/actions.json")
	if e != nil {
		t.Fatal(e)
	}
	st, e := store.Open(dsn, actions, game.Limits{Capacity: 4, Recovery: 4 * time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { st.DB.Close() })
	for _, table := range []string{"care_history", "evolution_history", "favorites", "participation", "sessions", "rooms", "users", "rate_limits"} {
		if _, e = st.DB.Exec("DELETE FROM " + table); e != nil {
			t.Fatal(e)
		}
	}
	state, _ := json.Marshal(game.New(time.Now().UTC()))
	if _, e = st.DB.Exec("INSERT INTO rooms(id,name,creature_name,description,official,state,created_at) VALUES('observatory','test','test','test',TRUE,?,?)", state, time.Now().UTC()); e != nil {
		t.Fatal(e)
	}
	var now atomic.Int64
	base := time.Now().In(game.JST)
	now.Store(time.Date(base.Year(), base.Month(), base.Day(), 6, 0, 0, 0, game.JST).UnixNano())
	server := &Server{Store: st, PublicURL: "http://localhost:8080", AppName: "MICHICA", Rate: 100000, RateSecret: "test-only", Now: func() time.Time { return time.Unix(0, now.Load()).UTC() }, Assets: "../../../frontend/public/assets/pixel-art/v1", Frontend: "../../../frontend/dist"}
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return &serviceFixture{st, server, ts, &now}
}

func TestMySQLService(t *testing.T) {
	f := newServiceFixture(t)
	server, ts, now := f.server, f.http, f.now
	newClient := func() *testClient { return f.client(t) }
	a, b := newClient(), newClient()
	ra := a.room("observatory")
	rb := b.room("observatory")
	if ra["offerId"] == rb["offerId"] {
		t.Fatal("users share offers")
	}
	if a.room("observatory")["offerId"] != ra["offerId"] {
		t.Fatal("reload rerolled")
	}
	choices := ra["choices"].([]any)
	if len(choices) != 4 {
		t.Fatal("not four choices")
	}
	for _, c := range choices {
		v := c.(map[string]any)
		if v["category"] != nil || v["effects"] != nil {
			t.Fatal("internal state exposed")
		}
	}
	code, _ := a.request("POST", "rooms/observatory/care", map[string]any{"offerId": ra["offerId"], "actionId": "not-offered"})
	if code != 400 {
		t.Fatal("forged action accepted", code)
	}
	oldCSRF := a.csrf
	a.csrf = "forged"
	code, _ = a.request("POST", "rooms/observatory/care", map[string]any{})
	a.csrf = oldCSRF
	if code != 403 {
		t.Fatal("CSRF accepted")
	}
	var wg sync.WaitGroup
	var successes atomic.Int32
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code, _ := a.request("POST", "rooms/observatory/care", map[string]any{"offerId": ra["offerId"], "actionId": choices[i%4].(map[string]any)["id"]})
			if code == 200 {
				successes.Add(1)
			} else if code != 409 {
				t.Errorf("concurrent care %d", code)
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("multiple actions consumed", successes.Load())
	}
	if a.care("observatory", ra) != 409 {
		t.Fatal("reused offer accepted")
	}
	if b.care("observatory", rb) != 200 {
		t.Fatal("independent user could not care")
	}
	if a.room("observatory")["total"].(float64) != 2 {
		t.Fatal("lost room update")
	}
	// Anonymous registration keeps the same counter and remaining stock.
	code, res := a.request("POST", "register", map[string]string{"email": "alpha@example.test", "password": "LongTestPassword123", "name": "研究員A"})
	if code != 201 {
		t.Fatalf("register %d %v", code, res)
	}
	a.session()
	registeredAllowance := a.room("observatory")["allowance"].(map[string]any)
	if registeredAllowance["remaining"] != float64(3) || registeredAllowance["ready"] != true {
		t.Fatal("registration changed stock", registeredAllowance)
	}
	code, _ = a.request("POST", "rooms", map[string]string{"name": "別の研究室", "creatureName": "テストの子", "description": "共同テスト"})
	if code != 201 {
		t.Fatal("room create", code)
	}
	code, res = a.request("POST", "rooms", map[string]string{"name": "テスト研究室", "creatureName": "名前", "description": ""})
	if code != 201 {
		t.Fatal("create", code)
	}
	rid := res["id"].(string)
	if len(rid) != 32 {
		t.Fatal("room ID entropy")
	}
	if a.room(rid)["total"].(float64) != 0 {
		t.Fatal("rooms not isolated")
	}
	code, _ = b.request("PATCH", "rooms/"+rid, map[string]string{"name": "hack", "creatureName": "hack", "description": ""})
	if code != 401 {
		t.Fatal("anonymous manages room", code)
	}
	code, _ = a.request("PATCH", "rooms/"+rid, map[string]string{"name": "新しい看板", "creatureName": "こむぎ", "description": "テスト"})
	if code != 200 || a.room(rid)["name"] != "新しい看板" {
		t.Fatal("manage room")
	}
	code, _ = a.request("POST", "rooms/"+rid+"/favorite", map[string]any{})
	if code != 200 {
		t.Fatal("favorite")
	}
	if a.care(rid, a.room(rid)) != 200 {
		t.Fatal("care in own room")
	}
	// Three distinct users hatch the shared egg without waiting.
	c := newClient()
	if c.care("observatory", c.room("observatory")) != 200 {
		t.Fatal("third care")
	}
	hatched := a.room("observatory")
	if !hatched["gene"].(map[string]any)["hatched"].(bool) {
		t.Fatal("not hatched")
	}
	code, h := a.request("GET", "rooms/observatory/history", nil)
	if code != 200 || len(h["items"].([]any)) != 1 {
		t.Fatal("snapshot not saved", h)
	}
	snapshot, _ := json.Marshal(h["items"])
	// Persisted offers survive recreation of the API handler.
	pending := c.room(rid)
	ts2 := httptest.NewServer(server.Handler())
	c.base = ts2.URL
	if c.room(rid)["offerId"] != pending["offerId"] {
		t.Fatal("offer not durable")
	}
	ts2.Close()
	c.base = ts.URL
	for i := 1; i < 4; i++ {
		now.Add(int64(4 * time.Hour))
		if a.care("observatory", a.room("observatory")) != 200 {
			t.Fatal("4-hour recovery")
		}
	}
	after := a.room("observatory")
	allowance := after["allowance"].(map[string]any)
	if allowance["remaining"].(float64) != 3 || allowance["ready"] != true {
		t.Fatalf("stock recovery %v", allowance)
	}
	code, h = a.request("GET", "rooms/observatory/history", nil)
	snapshots := h["items"].([]any)
	archived, _ := json.Marshal([]any{snapshots[len(snapshots)-1]})
	if string(snapshot) != string(archived) {
		t.Fatal("historical snapshot changed")
	}
	// Login from an anonymous device carries its use into the account.
	d := newClient()
	if d.care(rid, d.room(rid)) != 200 {
		t.Fatal("anonymous care")
	}
	code, res = d.request("POST", "login", map[string]string{"email": "alpha@example.test", "password": "LongTestPassword123", "name": ""})
	if code != 200 {
		t.Fatalf("login %d %v", code, res)
	}
	d.session()
	mergedAllowance := d.room(rid)["allowance"].(map[string]any)
	if mergedAllowance["remaining"] != float64(3) {
		t.Fatal("login changed stock usage", mergedAllowance)
	}
	for i := 0; i < 3; i++ {
		if d.care(rid, d.room(rid)) != 200 {
			t.Fatal("merged stock care")
		}
	}
	code, _ = d.request("POST", "logout", map[string]any{})
	if code != 200 {
		t.Fatal("logout")
	}
	d.session()
	if d.room(rid)["allowance"].(map[string]any)["ready"] != false {
		t.Fatal("logout reset cooldown")
	}
	// Different users racing on a room cannot lose any updates.
	clients := []*testClient{}
	for i := 0; i < 8; i++ {
		clients = append(clients, newClient())
	}
	for _, cl := range clients {
		wg.Add(1)
		go func(cl *testClient) {
			defer wg.Done()
			if cl.care(rid, cl.room(rid)) != 200 {
				t.Error("concurrent different user failed")
			}
		}(cl)
	}
	wg.Wait()
	if a.room(rid)["total"].(float64) != 13 {
		t.Fatal("lost concurrent room updates", a.room(rid)["total"])
	}
	// All renderable body/part combinations, including archived before/after genes.
	for i := 1; i <= 6; i++ {
		for n := 0; n < 12; n++ {
			g := game.New(time.Now()).Gene
			g.Hatched = true
			g.Body = i
			g.Palette = n
			g.Eyes = n%8 + 1
			g.EyeCount = n%5 + 1
			g.Arms = n % 7
			g.Legs = n % 6
			g.Ears = n % 6
			g.Horns = n % 6
			g.Wings = n % 5
			g.Tail = n % 6
			g.Tentacles = n % 5
			g.Pattern = n % 7
			g.Organ = n % 9
			im, e := server.sprite(g)
			if e != nil || im.Bounds().Dx() != 128 {
				t.Fatalf("render %d/%d %v", i, n, e)
			}
		}
	}
	og, e := http.Get(ts.URL + "/og/observatory.png")
	if e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(og.Body)
	og.Body.Close()
	if e != nil || im.Bounds().Dx() != 1200 || im.Bounds().Dy() != 630 {
		t.Fatal("OG image", e)
	}
	t.Log(fmt.Sprintf("real MySQL integration passed; shared room total=%v", a.room("observatory")["total"]))
}
