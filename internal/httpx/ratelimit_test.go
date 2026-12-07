package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

var okHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

func send(h http.Handler, remoteAddr string) int {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/signup", nil)
	req.RemoteAddr = remoteAddr
	req.Header.Set("X-Forwarded-For", "1.2.3.4") // must always be ignored
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestRateLimiterBlocksAfterBurst(t *testing.T) {
	h := NewRateLimiter(time.Hour, 2).Middleware(okHandler)
	for i, want := range []int{200, 200, 429} {
		if got := send(h, "203.0.113.7:1234"); got != want {
			t.Fatalf("request %d: got %d, want %d", i+1, got, want)
		}
	}
	if got := send(h, "198.51.100.9:1234"); got != 200 {
		t.Fatalf("other IP: got %d, want 200", got)
	}
}

func TestIPv6SameSlash64SharesALimit(t *testing.T) {
	h := NewRateLimiter(time.Hour, 1).Middleware(okHandler)
	if got := send(h, "[2001:db8:1:2::1]:443"); got != 200 {
		t.Fatalf("first address: got %d", got)
	}
	if got := send(h, "[2001:db8:1:2::ffff]:443"); got != 429 {
		t.Fatalf("same /64 must share the limit, got %d", got)
	}
	if got := send(h, "[2001:db8:1:3::1]:443"); got != 200 {
		t.Fatalf("different /64: got %d", got)
	}
}

func TestRealIPTrustsHeaderOnlyFromPrivatePeers(t *testing.T) {
	tests := []struct{ peer, header, want string }{
		{"127.0.0.1:5000", "198.51.100.7", "198.51.100.7:0"},     // local proxy: trusted
		{"10.42.0.5:5000", "198.51.100.7", "198.51.100.7:0"},     // cluster proxy: trusted
		{"203.0.113.9:5000", "198.51.100.7", "203.0.113.9:5000"}, // internet: header ignored
		{"127.0.0.1:5000", "not-an-ip", "127.0.0.1:5000"},        // junk header ignored
	}
	for _, tt := range tests {
		var seen string
		h := RealIP("CF-Connecting-IP")(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.RemoteAddr }))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = tt.peer
		req.Header.Set("CF-Connecting-IP", tt.header)
		h.ServeHTTP(httptest.NewRecorder(), req)
		if seen != tt.want {
			t.Errorf("peer %s, header %q: RemoteAddr = %q, want %q", tt.peer, tt.header, seen, tt.want)
		}
	}
}
