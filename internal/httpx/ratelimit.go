package httpx

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type visitor struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

// RateLimiter allows `burst` requests per client, refilling one every `every`.
type RateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	limit    rate.Limit
	burst    int
	maxKeys  int
}

func NewRateLimiter(every time.Duration, burst int) *RateLimiter {
	return &RateLimiter{
		visitors: make(map[string]*visitor),
		limit:    rate.Every(every),
		burst:    burst,
		maxKeys:  100_000,
	}
}

func (l *RateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.visitors[key]
	if !ok {
		if len(l.visitors) >= l.maxKeys {
			return false // fail closed under a flood instead of growing memory forever
		}
		v = &visitor{lim: rate.NewLimiter(l.limit, l.burst)}
		l.visitors[key] = v
	}
	v.lastSeen = time.Now()
	return v.lim.Allow()
}

// Cleanup forgets idle clients until ctx is cancelled. Run it in a goroutine.
func (l *RateLimiter) Cleanup(ctx context.Context, idle time.Duration) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			l.mu.Lock()
			for k, v := range l.visitors {
				if time.Since(v.lastSeen) > idle {
					delete(l.visitors, k)
				}
			}
			l.mu.Unlock()
		}
	}
}

func (l *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(clientKey(r)) {
			w.Header().Set("Retry-After", "60")
			WriteJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many requests, try again later"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientKey identifies a client for rate limiting: its IPv4 address, or its IPv6 /64
// network. One IPv6 user usually controls a whole /64 and could otherwise rotate
// addresses to dodge the limit.
func clientKey(r *http.Request) string {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	ip := ap.Addr().Unmap()
	if ip.Is6() {
		p, _ := ip.Prefix(64)
		return p.String()
	}
	return ip.String()
}

// RealIP replaces r.RemoteAddr with the client address from header (e.g. CF-Connecting-IP),
// but only when the request comes straight from a loopback or private address — our own
// proxy, such as cloudflared. From anywhere else the header is ignored: clients can forge it.
// An empty header name disables this entirely.
//
// So nothing else on a private network may reach the API directly: any such client
// could set the header and pick its own address for the rate limits. In production only
// the ingress can reach the API (Kubernetes NetworkPolicy), and the ingress overwrites
// the header with what Cloudflare sent.
func RealIP(header string) Middleware {
	return func(next http.Handler) http.Handler {
		if header == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if peer, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
				p := peer.Addr().Unmap()
				if p.IsLoopback() || p.IsPrivate() {
					if ip, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(header))); err == nil {
						r.RemoteAddr = netip.AddrPortFrom(ip, 0).String()
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
