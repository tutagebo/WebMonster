package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	for _, tt := range []struct {
		name, contentType, body string
		want                    int
	}{
		{"valid", "application/json", `{"name":"研究室"}`, 0},
		{"charset", "application/json; charset=utf-8", `{"name":"研究室"}`, 0},
		{"trailing whitespace", "application/json", "{\"name\":\"ok\"}\n\t", 0},
		{"missing content type", "", `{"name":"ok"}`, 415},
		{"form", "application/x-www-form-urlencoded", "name=ok", 415},
		{"malformed", "application/json", `{"name":`, 400},
		{"unknown field", "application/json", `{"name":"ok","admin":true}`, 400},
		{"second value", "application/json", `{"name":"ok"}{}`, 400},
		{"trailing garbage", "application/json", `{"name":"ok"}x`, 400},
		{"wrong type", "application/json", `{"name":123}`, 400},
		{"empty body", "application/json", "", 400},
		{"oversized", "application/json", `{"name":"` + strings.Repeat("a", 8192) + `"}`, 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", tt.contentType)
			var input struct {
				Name string `json:"name"`
			}
			err := decode(httptest.NewRecorder(), r, &input)
			if tt.want == 0 {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var he errHTTP
			if !errors.As(err, &he) || he.code != tt.want {
				t.Fatalf("got %v, want HTTP %d", err, tt.want)
			}
		})
	}
}

func TestRoomInput(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input roomInput
		valid bool
	}{
		{"trim", roomInput{"  研究室  ", " 子 ", " 説明 "}, true},
		{"Japanese limits", roomInput{strings.Repeat("あ", 60), strings.Repeat("子", 40), strings.Repeat("文", 600)}, true},
		{"blank name", roomInput{" \t", "子", ""}, false},
		{"blank creature", roomInput{"研究室", "", ""}, false},
		{"name too long", roomInput{strings.Repeat("あ", 61), "子", ""}, false},
		{"creature too long", roomInput{"研究室", strings.Repeat("子", 41), ""}, false},
		{"description too long", roomInput{"研究室", "子", strings.Repeat("文", 601)}, false},
		{"NUL", roomInput{"研究\x00室", "子", ""}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.input.valid(); got != tt.valid {
				t.Fatalf("valid=%v", got)
			}
			if tt.name == "trim" && (tt.input.Name != "研究室" || tt.input.CreatureName != "子" || tt.input.Description != "説明") {
				t.Fatalf("not trimmed: %+v", tt.input)
			}
		})
	}
}

func TestSessionCookie(t *testing.T) {
	for _, secure := range []bool{false, true} {
		s := &Server{Secure: secure}
		w := httptest.NewRecorder()
		s.cookie(w, "test-token")
		cookies := w.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("cookies=%v", cookies)
		}
		c := cookies[0]
		if c.Name != "michica_session" || c.Value != "test-token" || c.Path != "/" || !c.HttpOnly || c.Secure != secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 180*86400 {
			t.Fatalf("unexpected cookie: %+v", c)
		}
	}
}
