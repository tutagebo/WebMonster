package api

import (
	"net/url"
	"testing"
)

func TestMySQLSQLInjection(t *testing.T) {
	f := newServiceFixture(t)
	victim, attacker, stranger := f.client(t), f.client(t), f.client(t)
	const victimPassword = "VictimPassword2026!"
	const symbolPassword = "x'OR'1'='1';--\\\"/*#"
	const namePayload = "' OR 1=1; DROP TABLE users; --"
	for _, account := range []struct {
		client                *testClient
		email, name, password string
	}{
		{victim, "victim@example.test", namePayload, victimPassword},
		{attacker, "attacker@example.test", "研究員B", symbolPassword},
	} {
		code, body := account.client.request("POST", "register", map[string]string{"email": account.email, "name": account.name, "password": account.password})
		if code != 201 {
			t.Fatalf("register symbols: %d %v", code, body)
		}
		account.client.session()
	}
	input := map[string]string{"name": "x'); DROP TABLE rooms;--", "creatureName": "O'Reilly\\\"", "description": "'; UPDATE users SET display_name='changed'; --"}
	code, created := victim.request("POST", "rooms", input)
	if code != 201 {
		t.Fatalf("create payload room: %d %v", code, created)
	}
	rid := created["id"].(string)
	if code, body := victim.request("PATCH", "rooms/"+rid, input); code != 200 {
		t.Fatalf("update payload room: %d %v", code, body)
	}
	room := victim.room(rid)
	for key, value := range input {
		if room[key] != value {
			t.Fatalf("%s was altered: %v", key, room[key])
		}
	}

	// SQL-looking input must neither bypass authentication nor change the query's meaning.
	for _, credentials := range []map[string]string{
		{"email": "' OR '1'='1' -- x", "password": victimPassword},
		{"email": "victim@example.test", "password": symbolPassword},
	} {
		if code, body := stranger.request("POST", "login", credentials); code != 401 {
			t.Fatalf("authentication bypass: %d %v", code, body)
		}
		if _, body := stranger.request("GET", "session", nil); body["account"] != nil {
			t.Fatal("failed login authenticated a user")
		}
	}
	if code, _ := stranger.request("GET", "rooms/"+url.PathEscape("'OR'1'='1"), nil); code != 404 {
		t.Fatal("room lookup injection", code)
	}
	if code, body := stranger.request("POST", "login", map[string]string{"email": "attacker@example.test", "password": symbolPassword}); code != 200 {
		t.Fatalf("literal symbol password: %d %v", code, body)
	}
	stranger.session()
	_, session := stranger.request("GET", "session", nil)
	if session["account"].(map[string]any)["email"] != "attacker@example.test" {
		t.Fatal("logged into the wrong account")
	}
	var users, rooms int
	if e := f.store.DB.QueryRow("SELECT COUNT(*) FROM users WHERE email IS NOT NULL").Scan(&users); e != nil || users != 2 {
		t.Fatalf("accounts changed: %d %v", users, e)
	}
	if e := f.store.DB.QueryRow("SELECT COUNT(*) FROM rooms").Scan(&rooms); e != nil || rooms != 2 {
		t.Fatalf("rooms changed: %d %v", rooms, e)
	}
	var savedName string
	if e := f.store.DB.QueryRow("SELECT display_name FROM users WHERE email=?", "victim@example.test").Scan(&savedName); e != nil || savedName != namePayload {
		t.Fatalf("stored name changed: %q %v", savedName, e)
	}
}
