package api

import (
	"net"
	"net/http"
)

func (s *Server) limited(r *http.Request, key string, limit int) (bool, error) {
	ip, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		ip = r.RemoteAddr
	}
	if s.TrustProxy {
		if parsed := net.ParseIP(r.Header.Get("X-Real-IP")); parsed != nil {
			ip = parsed.String()
		}
	}
	bucket := hash(s.RateSecret + "|" + ip + "|" + key)
	minute := s.Now().Unix() / 60
	_, e = s.Store.DB.ExecContext(r.Context(), "INSERT INTO rate_limits(bucket,window_start,hits) VALUES(?,?,1) ON DUPLICATE KEY UPDATE hits=IF(window_start=VALUES(window_start),hits+1,1),window_start=VALUES(window_start)", bucket, minute)
	if e != nil {
		return false, e
	}
	var hits int
	e = s.Store.DB.QueryRowContext(r.Context(), "SELECT hits FROM rate_limits WHERE bucket=?", bucket).Scan(&hits)
	return hits > limit, e
}
