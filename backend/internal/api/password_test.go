package api

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPasswordPolicy(t *testing.T) {
	for _, tt := range []struct {
		name, password string
		valid          bool
	}{
		{"mixed ASCII", "Research2026", true},
		{"lowercase only", "abcdefghij", true},
		{"uppercase only", "ABCDEFGHIJ", true},
		{"digits only", "0123456789", true},
		{"maximum length", strings.Repeat("a", 72), true},
		{"empty", "", false},
		{"too short", "Abcdef123", false},
		{"too long", strings.Repeat("a", 73), false},
		{"punctuation", "Research2026!", true},
		{"hyphen", "Research2026-", true},
		{"underscore", "Research2026_", true},
		{"space", "Research 2026", false},
		{"leading space", " Research2026", false},
		{"trailing space", "Research2026 ", false},
		{"newline", "Research2026\n", false},
		{"tab", "Research2026\t", false},
		{"NUL", "Research2026\x00", false},
		{"Japanese", "研究員Password123", false},
		{"fullwidth letters", "ＡＢＣＤＥＦ1234", false},
		{"fullwidth digits", "Research１２３４", false},
		{"accented letters", "Résearche2026", false},
		{"emoji", "Research2026🙂", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := validPassword(tt.password); got != tt.valid {
				t.Fatalf("valid=%v, want %v", got, tt.valid)
			}
		})
	}
}

func TestPasswordASCII(t *testing.T) {
	// Every printable ASCII character except space is allowed, including quotes and backslashes.
	for c := 0; c < 128; c++ {
		want := c >= 0x21 && c <= 0x7e
		if got := validPassword(strings.Repeat(string(rune(c)), 10)); got != want {
			t.Errorf("ASCII U+%04X: valid=%v, want %v", c, got, want)
		}
	}
}

func TestAuthRejectsInvalidPassword(t *testing.T) {
	// Invalid input must be rejected before accessing the DB or hashing passwords.
	s := &Server{}
	for name, handler := range map[string]func(*httptest.ResponseRecorder) error{
		"register": func(w *httptest.ResponseRecorder) error {
			r := httptest.NewRequest("POST", "/api/register", strings.NewReader(`{"email":"test@example.test","password":"Research2026 ","name":"研究員"}`))
			r.Header.Set("Content-Type", "application/json")
			return s.register(w, r, identity{})
		},
		"login": func(w *httptest.ResponseRecorder) error {
			r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"email":"test@example.test","password":"Research2026 "}`))
			r.Header.Set("Content-Type", "application/json")
			return s.login(w, r, identity{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := handler(httptest.NewRecorder())
			var he errHTTP
			if !errors.As(err, &he) || he.code != 400 || he.message != passwordMessage {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestMySQLPasswordPolicy(t *testing.T) {
	f := newServiceFixture(t)
	c := f.client(t)
	for _, password := range []string{"Research2026\n", "Research 2026", "研究員Password123", "ＡＢＣＤＥＦ1234", "Abcdef123", strings.Repeat("a", 73)} {
		for _, endpoint := range []string{"register", "login"} {
			code, body := c.request("POST", endpoint, map[string]string{"email": "policy@example.test", "password": password, "name": "研究員"})
			if code != 400 || body["error"] != passwordMessage {
				t.Fatalf("%s: %d %v", endpoint, code, body)
			}
		}
	}
	var accounts int
	if e := f.store.DB.QueryRow("SELECT COUNT(*) FROM users WHERE email IS NOT NULL").Scan(&accounts); e != nil || accounts != 0 {
		t.Fatalf("invalid input registered accounts: %d, %v", accounts, e)
	}
	for i, password := range []string{"Abcdef1234", strings.Repeat("Z", 72)} {
		client := f.client(t)
		email := []string{"minimum@example.test", "maximum@example.test"}[i]
		input := map[string]string{"email": email, "password": password, "name": "研究員"}
		if code, body := client.request("POST", "register", input); code != 201 {
			t.Fatalf("register length %d: %d %v", len(password), code, body)
		}
		client.session()
		if code, _ := client.request("POST", "logout", nil); code != 200 {
			t.Fatal("logout", code)
		}
		client.session()
		if code, body := client.request("POST", "login", input); code != 200 {
			t.Fatalf("login length %d: %d %v", len(password), code, body)
		}
		client.session()
		input["password"] = strings.ToLower(password)
		if code, _ := client.request("POST", "login", input); code != 401 {
			t.Fatal("password case was ignored", code)
		}
	}
}
