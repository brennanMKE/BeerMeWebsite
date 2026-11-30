package apiv1

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Budgets.
const (
	PublicPerMinute   = 120 // per client IP, /api/v1 public operations and /mcp together
	AdminPerMinute    = 300 // per API key (or per organizer's session), REST and /admin/mcp together
	AuthFailPerMinute = 10  // failed key or ticket checks per client IP
)

// Limiter is a token bucket per key, held in memory (one process serves
// the site).
type Limiter struct {
	mu      sync.Mutex
	every   rate.Limit
	burst   int
	buckets map[string]*bucket
	now     func() time.Time
}

type bucket struct {
	l    *rate.Limiter
	seen time.Time
}

// NewLimiter allows perMinute requests a minute per key, with bursts of
// half that.
func NewLimiter(perMinute int) *Limiter {
	return &Limiter{every: rate.Limit(float64(perMinute) / 60), burst: max(perMinute/2, 1),
		buckets: map[string]*bucket{}, now: time.Now}
}

// Allow spends one request for key, or says how long to wait.
func (l *Limiter) Allow(key string) (time.Duration, bool) {
	if l == nil {
		return 0, true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) > 10000 {
			for k, b := range l.buckets {
				if now.Sub(b.seen) > 10*time.Minute {
					delete(l.buckets, k)
				}
			}
		}
		b = &bucket{l: rate.NewLimiter(l.every, l.burst)}
		l.buckets[key] = b
	}
	b.seen = now
	r := b.l.ReserveN(now, 1)
	if d := r.DelayFrom(now); d > 0 {
		r.CancelAt(now)
		return d, false
	}
	return 0, true
}

// Peek reports whether key has budget left without spending it.
func (l *Limiter) Peek(key string) (time.Duration, bool) {
	if l == nil {
		return 0, true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	if !ok {
		return 0, true
	}
	now := l.now()
	if b.l.TokensAt(now) >= 1 {
		return 0, true
	}
	return time.Duration(float64(time.Second) / float64(l.every)), false
}

// ClientIP is the caller's address. Behind the local Apache proxy (a
// loopback peer) it is the last X-Forwarded-For entry, the one Apache
// added; anywhere else the header is ignored.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if fwd := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(fwd) != nil {
				return fwd
			}
		}
	}
	return host
}
