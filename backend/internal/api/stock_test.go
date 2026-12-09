package api

import (
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"michica/internal/game"
	"michica/internal/store"
)

func assertStock(t *testing.T, room map[string]any, remaining int, next *time.Time) {
	t.Helper()
	a := room["allowance"].(map[string]any)
	if a["remaining"] != float64(remaining) || a["ready"] != (remaining > 0) {
		t.Fatalf("stock: %v", a)
	}
	if next == nil {
		if a["nextAt"] != nil {
			t.Fatalf("full stock timer: %v", a)
		}
	} else {
		at, err := time.Parse(time.RFC3339Nano, a["nextAt"].(string))
		if err != nil || !at.Equal(*next) {
			t.Fatalf("next: %v, want %s", a, next)
		}
	}
	if remaining == 0 && len(room["choices"].([]any)) != 0 {
		t.Fatal("empty stock exposes choices")
	}
	if remaining > 0 && len(room["choices"].([]any)) != 4 {
		t.Fatal("remaining stock is unusable")
	}
}

func TestMySQLStock(t *testing.T) {
	t.Run("official and private rooms recover one at a time", func(t *testing.T) {
		f := newServiceFixture(t)
		c := f.client(t)
		registerClient(t, c, "stock@example.test")
		code, created := c.request("POST", "rooms", map[string]string{"name": "研究室", "creatureName": "子", "description": ""})
		if code != 201 {
			t.Fatal("create", code)
		}
		for _, rid := range []string{"observatory", created["id"].(string)} {
			base := f.server.Now()
			assertStock(t, c.room(rid), 4, nil)
			next := base.Add(4 * time.Hour)
			var last map[string]any
			for used := 1; used <= 4; used++ {
				last = c.room(rid)
				if c.care(rid, last) != 200 {
					t.Fatal("consecutive care", used)
				}
				if c.care(rid, last) != 409 {
					t.Fatal("offer replay")
				}
				assertStock(t, c.room(rid), 4-used, &next)
			}
			if c.care(rid, last) != 409 {
				t.Fatal("fifth care")
			}
			f.now.Add(int64(4*time.Hour - time.Nanosecond))
			assertStock(t, c.room(rid), 0, &next)
			f.now.Add(1)
			next = base.Add(8 * time.Hour)
			pending := c.room(rid)
			assertStock(t, pending, 1, &next)
			f.now.Add(int64(4 * time.Hour))
			next = base.Add(12 * time.Hour)
			room := c.room(rid)
			assertStock(t, room, 2, &next)
			if room["offerId"] != pending["offerId"] {
				t.Fatal("recovery rerolled unconsumed choices")
			}
			for i := 0; i < 2; i++ {
				if c.care(rid, c.room(rid)) != 200 {
					t.Fatal("recovered consecutive care")
				}
			}
			assertStock(t, c.room(rid), 0, &next)
			f.now.Add(int64(20 * time.Hour))
			assertStock(t, c.room(rid), 4, nil)
			if c.care(rid, c.room(rid)) != 200 {
				t.Fatal("full care")
			}
			next = f.server.Now().Add(4 * time.Hour)
			assertStock(t, c.room(rid), 3, &next)
		}
	})

	t.Run("consumption reload and restart preserve timer", func(t *testing.T) {
		f := newServiceFixture(t)
		c := f.client(t)
		next := f.server.Now().Add(4 * time.Hour)
		if c.care("observatory", c.room("observatory")) != 200 {
			t.Fatal("care")
		}
		f.now.Add(int64(time.Hour))
		if c.care("observatory", c.room("observatory")) != 200 {
			t.Fatal("remaining care blocked")
		}
		for i := 0; i < 5; i++ {
			assertStock(t, c.room("observatory"), 2, &next)
		}
		registerClient(t, c, "persist@example.test")
		restarted := httptest.NewServer(f.server.Handler())
		t.Cleanup(restarted.Close)
		c.base = restarted.URL
		assertStock(t, c.room("observatory"), 2, &next)
		if code, _ := c.request("POST", "logout", nil); code != 200 {
			t.Fatal("logout")
		}
		c.session()
		assertStock(t, c.room("observatory"), 2, &next)
		f.now.Add(int64(3 * time.Hour))
		next = next.Add(4 * time.Hour)
		assertStock(t, c.room("observatory"), 3, &next)
	})

	t.Run("one recovered charge cannot be consumed twice", func(t *testing.T) {
		f := newServiceFixture(t)
		c := f.client(t)
		for i := 0; i < 4; i++ {
			if c.care("observatory", c.room("observatory")) != 200 {
				t.Fatal("care")
			}
		}
		f.now.Add(int64(4 * time.Hour))
		room := c.room("observatory")
		var successes atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				code := c.care("observatory", room)
				if code == 200 {
					successes.Add(1)
				} else if code != 409 {
					t.Errorf("care %d", code)
				}
			}()
		}
		wg.Wait()
		if successes.Load() != 1 {
			t.Fatal("recovered charge consumed multiple times", successes.Load())
		}
		next := f.server.Now().Add(4 * time.Hour)
		final := c.room("observatory")
		assertStock(t, final, 0, &next)
		if final["total"] != float64(5) {
			t.Fatal("incorrect total", final["total"])
		}
	})

	for _, interrupted := range []bool{false, true} {
		name := "legacy migration"
		if interrupted {
			name = "interrupted legacy migration"
		}
		t.Run(name, func(t *testing.T) {
			f := newServiceFixture(t)
			base := f.server.Now().In(game.JST)
			late := time.Date(base.Year(), base.Month(), base.Day(), 23, 0, 0, 0, game.JST)
			f.now.Store(late.UnixNano())
			partial, empty := f.client(t), f.client(t)
			partial.room("observatory")
			empty.room("observatory")
			// Reproduce legacy state only in the explicitly guarded _test DB.
			_, err := f.store.DB.Exec("ALTER TABLE participation DROP COLUMN stock_count,DROP COLUMN refill_at,ADD COLUMN care_day CHAR(10) NOT NULL DEFAULT '',ADD COLUMN used_count INT NOT NULL DEFAULT 1,ADD COLUMN last_care DATETIME(6) NULL,ADD COLUMN initial_remaining INT NOT NULL DEFAULT 0")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = f.store.DB.Exec("UPDATE participation SET care_day='2026-01-01',last_care=?", f.server.Now()); err != nil {
				t.Fatal(err)
			}
			if _, err = f.store.DB.Exec("UPDATE participation SET used_count=4 WHERE user_id=(SELECT user_id FROM sessions WHERE csrf=?)", empty.csrf); err != nil {
				t.Fatal(err)
			}
			if interrupted {
				if _, err = f.store.DB.Exec("ALTER TABLE participation ADD COLUMN stock_count INT NULL DEFAULT NULL,ADD COLUMN refill_at DATETIME(6) NULL"); err != nil {
					t.Fatal(err)
				}
			}
			next := f.server.Now().Add(4 * time.Hour)
			for i := 0; i < 2; i++ {
				reopened, err := store.Open(os.Getenv("TEST_DATABASE_DSN"), f.store.Actions, f.store.Limits)
				if err != nil {
					t.Fatal(err)
				}
				reopened.DB.Close()
				assertStock(t, partial.room("observatory"), 3, &next)
				assertStock(t, empty.room("observatory"), 0, &next)
			}
			f.now.Add(int64(time.Hour))
			assertStock(t, partial.room("observatory"), 3, &next)
			assertStock(t, empty.room("observatory"), 0, &next)
			f.now.Add(int64(3 * time.Hour))
			next = next.Add(4 * time.Hour)
			assertStock(t, empty.room("observatory"), 1, &next)
			assertStock(t, f.client(t).room("observatory"), 4, nil)
		})
	}
}
