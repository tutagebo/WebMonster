package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

type errHTTP struct {
	code    int
	message string
}

func (e errHTTP) Error() string     { return e.message }
func fail(code int, s string) error { return errHTTP{code, s} }
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return fail(415, "JSON形式で送信してください。")
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return fail(400, "入力内容を確認してください。")
	}
	if e := d.Decode(&struct{}{}); e != io.EOF {
		return fail(400, "入力内容を確認してください。")
	}
	return nil
}
func validText(s string, min, max int) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	return n >= min && n <= max && !strings.ContainsRune(s, 0)
}
