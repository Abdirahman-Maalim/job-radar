package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimiterBlocksAfterBurst(t *testing.T) {
	l := NewRateLimiter(time.Hour, 2)
	h := l.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	send := func(ip string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/signup", nil)
		req.RemoteAddr = ip + ":1234"
		req.Header.Set("X-Forwarded-For", "1.2.3.4") // must be ignored
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	for i, want := range []int{200, 200, 429} {
		if got := send("203.0.113.7"); got != want {
			t.Fatalf("request %d: got %d, want %d", i+1, got, want)
		}
	}
	if got := send("198.51.100.9"); got != 200 {
		t.Fatalf("other IP: got %d, want 200", got)
	}
}
