package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"michica/internal/game"
)

func (c *testClient) raw(method, path, body string, headers map[string]string) *http.Response {
	c.t.Helper()
	r, e := http.NewRequest(method, c.base+"/api/"+path, strings.NewReader(body))
	if e != nil {
		c.t.Fatal(e)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost:8080")
	r.Header.Set("X-CSRF-Token", c.csrf)
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	res, e := c.client.Do(r)
	if e != nil {
		c.t.Fatal(e)
	}
	c.t.Cleanup(func() { res.Body.Close() })
	return res
}
func registerClient(t *testing.T, c *testClient, email string) {
	t.Helper()
	code, body := c.request("POST", "register", map[string]string{"email": email, "password": "LongTestPassword123", "name": "研究員"})
	if code != 201 {
		t.Fatalf("register %d: %v", code, body)
	}
	c.session()
}

func TestMySQLContracts(t *testing.T) {
	t.Run("anonymous permissions", func(t *testing.T) {
		f := newServiceFixture(t)
		c := f.client(t)
		for _, endpoint := range []struct{ method, path string }{
			{"GET", "me"}, {"POST", "rooms"}, {"PATCH", "rooms/observatory"},
			{"POST", "rooms/observatory/favorite"}, {"DELETE", "rooms/observatory/favorite"},
		} {
			if code, body := c.request(endpoint.method, endpoint.path, map[string]string{}); code != 401 {
				t.Fatalf("%s %s: %d %v", endpoint.method, endpoint.path, code, body)
			}
		}
	})

	t.Run("origin and CSRF rejection does not consume offer", func(t *testing.T) {
		f := newServiceFixture(t)
		c := f.client(t)
		room := c.room("observatory")
		for _, headers := range []map[string]string{
			{"Origin": "https://other.example"}, {"Origin": ""}, {"X-CSRF-Token": ""}, {"X-CSRF-Token": "forged"},
		} {
			res := c.raw("POST", "rooms/observatory/care", "{}", headers)
			if res.StatusCode != 403 {
				t.Fatalf("headers %v: %d", headers, res.StatusCode)
			}
		}
		if c.room("observatory")["offerId"] != room["offerId"] || c.care("observatory", room) != 200 {
			t.Fatal("rejected request changed participation")
		}
	})

	t.Run("simultaneous first room access keeps one offer", func(t *testing.T) {
		f := newServiceFixture(t)
		c := f.client(t)
		var wg sync.WaitGroup
		offers := make(chan string, 12)
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); offers <- c.room("observatory")["offerId"].(string) }()
		}
		wg.Wait()
		close(offers)
		want := c.room("observatory")["offerId"].(string)
		for offer := range offers {
			if offer != want {
				t.Fatal("parallel GET rerolled offer")
			}
		}
		var participants int
		if e := f.store.DB.QueryRow("SELECT COUNT(*) FROM participation").Scan(&participants); e != nil {
			t.Fatal(e)
		}
		if participants != 1 {
			t.Fatalf("participation=%d", participants)
		}
	})

	t.Run("midnight preserves stock and timer", func(t *testing.T) {
		f := newServiceFixture(t)
		base := f.server.Now().In(game.JST)
		late := time.Date(base.Year(), base.Month(), base.Day(), 23, 0, 0, 0, game.JST)
		f.now.Store(late.UnixNano())
		c := f.client(t)
		for i := 0; i < 4; i++ {
			if c.care("observatory", c.room("observatory")) != 200 {
				t.Fatal("late initial care", i)
			}
		}
		f.now.Store(late.Add(time.Hour).UnixNano())
		room := c.room("observatory")
		a := room["allowance"].(map[string]any)
		if a["remaining"] != float64(0) || a["ready"] != false || len(room["choices"].([]any)) != 0 {
			t.Fatalf("midnight allowance %v", a)
		}
		f.now.Store(late.Add(4*time.Hour - time.Nanosecond).UnixNano())
		if c.room("observatory")["allowance"].(map[string]any)["ready"] != false {
			t.Fatal("early recovery")
		}
		f.now.Add(1)
		if c.care("observatory", c.room("observatory")) != 200 {
			t.Fatal("exact four hours did not recover")
		}
		if c.room("observatory")["allowance"].(map[string]any)["remaining"] != float64(0) {
			t.Fatal("new day count")
		}
	})

	t.Run("registered nonowner and favorites", func(t *testing.T) {
		f := newServiceFixture(t)
		owner, guest := f.client(t), f.client(t)
		registerClient(t, owner, "owner@example.test")
		registerClient(t, guest, "guest@example.test")
		input := map[string]string{"name": "看板", "creatureName": "子", "description": "紹介"}
		code, created := owner.request("POST", "rooms", input)
		if code != 201 {
			t.Fatal("create", code)
		}
		rid := created["id"].(string)
		if code, _ := guest.request("PATCH", "rooms/"+rid, input); code != 403 {
			t.Fatal("nonowner update", code)
		}
		if guest.room(rid)["owner"] != false {
			t.Fatal("guest sees owner controls")
		}
		for i := 0; i < 2; i++ {
			if code, _ := guest.request("POST", "rooms/"+rid+"/favorite", nil); code != 200 {
				t.Fatal("favorite", code)
			}
		}
		res := guest.raw("GET", "me", "", nil)
		var rooms []map[string]any
		if e := json.NewDecoder(res.Body).Decode(&rooms); e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != 200 || len(rooms) != 1 || rooms[0]["id"] != rid || rooms[0]["owner"] != false {
			t.Fatalf("my rooms: %v", rooms)
		}
		if code, _ := guest.request("DELETE", "rooms/"+rid+"/favorite", nil); code != 200 {
			t.Fatal("unfavorite")
		}
		if guest.room(rid)["favorite"] != false {
			t.Fatal("favorite not removed")
		}
		res = guest.raw("GET", "me", "", nil)
		if e := json.NewDecoder(res.Body).Decode(&rooms); e != nil || len(rooms) != 0 {
			t.Fatalf("remaining favorites %v %v", rooms, e)
		}
	})

	t.Run("login merges stock without resetting recovery", func(t *testing.T) {
		f := newServiceFixture(t)
		account, anon := f.client(t), f.client(t)
		registerClient(t, account, "merge@example.test")
		accountRoom := account.room("observatory")
		anonRoom := anon.room("observatory")
		if account.care("observatory", accountRoom) != 200 {
			t.Fatal("account care")
		}
		f.now.Add(int64(2 * time.Hour))
		if anon.care("observatory", anonRoom) != 200 {
			t.Fatal("anonymous care")
		}
		code, _ := anon.request("POST", "login", map[string]string{"email": "merge@example.test", "password": "LongTestPassword123"})
		if code != 200 {
			t.Fatal("login", code)
		}
		anon.session()
		a := anon.room("observatory")["allowance"].(map[string]any)
		want := f.server.Now().Add(4 * time.Hour)
		next, e := time.Parse(time.RFC3339Nano, a["nextAt"].(string))
		if e != nil || !next.Equal(want) || a["remaining"] != float64(2) || a["ready"] != true {
			t.Fatalf("merged allowance: %v", a)
		}
		if account.room("observatory")["allowance"].(map[string]any)["remaining"] != float64(2) {
			t.Fatal("other device has stale use")
		}
	})

	t.Run("session rotation and invalid login", func(t *testing.T) {
		f := newServiceFixture(t)
		c := f.client(t)
		base, _ := url.Parse(c.base)
		oldCookie := c.client.Jar.Cookies(base)[0]
		oldCSRF := c.csrf
		registerClient(t, c, "rotate@example.test")
		if c.csrf == oldCSRF || c.client.Jar.Cookies(base)[0].Value == oldCookie.Value {
			t.Fatal("registration did not rotate credentials")
		}
		var count int
		if e := f.store.DB.QueryRow("SELECT COUNT(*) FROM sessions WHERE token_hash=?", hash(oldCookie.Value)).Scan(&count); e != nil || count != 0 {
			t.Fatal("old session remains valid", e)
		}
		code, _ := c.request("POST", "logout", nil)
		if code != 200 {
			t.Fatal("logout")
		}
		c.session()
		for _, email := range []string{"rotate@example.test", "missing@example.test"} {
			code, body := c.request("POST", "login", map[string]string{"email": email, "password": "WrongPassword123"})
			if code != 401 || body["error"] != "メールアドレスまたはパスワードを確認してください。" {
				t.Fatalf("login %d %v", code, body)
			}
		}
		if code, body := c.request("GET", "session", nil); code != 200 || body["account"] != nil {
			t.Fatal("failed login authenticated user")
		}
	})

	t.Run("history pagination and public fields", func(t *testing.T) {
		f := newServiceFixture(t)
		for i := 0; i < 23; i++ {
			if _, e := f.store.DB.Exec("INSERT INTO care_history(room_id,action_id,action_name,reaction,animation,created_at) VALUES('observatory','pet',?,'reaction','pet',?)", "record", f.server.Now()); e != nil {
				t.Fatal(e)
			}
		}
		c := f.client(t)
		_, first := c.request("GET", "rooms/observatory/history?kind=care", nil)
		items := first["items"].([]any)
		if len(items) != 20 || first["next"].(float64) == 0 {
			t.Fatalf("first page %v", first)
		}
		seen := map[float64]bool{}
		last := float64(1 << 53)
		for _, item := range items {
			r := item.(map[string]any)
			id := r["id"].(float64)
			if id >= last {
				t.Fatal("not descending")
			}
			last, seen[id] = id, true
			allowed := map[string]bool{"id": true, "name": true, "reaction": true, "animation": true, "at": true}
			for key := range r {
				if !allowed[key] {
					t.Fatal("unexpected public field", key)
				}
			}
		}
		cursor, _ := json.Marshal(first["next"])
		_, second := c.request("GET", "rooms/observatory/history?kind=care&before="+string(cursor), nil)
		if len(second["items"].([]any)) != 3 || second["next"] != float64(0) {
			t.Fatalf("second page %v", second)
		}
		for _, item := range second["items"].([]any) {
			if seen[item.(map[string]any)["id"].(float64)] {
				t.Fatal("duplicate across pages")
			}
		}
	})

	t.Run("rate limit persists and recovers next minute", func(t *testing.T) {
		f := newServiceFixture(t)
		f.server.Rate = 2
		c := f.client(t) // Request 1.
		if code, _ := c.request("GET", "session", nil); code != 200 {
			t.Fatal("request 2", code)
		}
		res := c.raw("GET", "session", "", nil)
		if res.StatusCode != 429 || res.Header.Get("Retry-After") != "60" {
			t.Fatalf("limit: %d %v", res.StatusCode, res.Header)
		}
		if res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("X-Frame-Options") != "DENY" {
			t.Fatal("security headers missing")
		}
		io.Copy(io.Discard, res.Body)
		// Recreating a handler must not reset the DB-backed rate counter.
		restarted := httptest.NewServer(f.server.Handler())
		t.Cleanup(restarted.Close)
		c.base = restarted.URL
		if code, _ := c.request("GET", "session", nil); code != 429 {
			t.Fatal("handler reset rate limit", code)
		}
		f.now.Add(int64(time.Minute))
		if code, _ := c.request("GET", "session", nil); code != 200 {
			t.Fatal("did not recover", code)
		}
	})
}
