package web

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/mattruggio/hoops/internal/web/views"
)

// rateLimit allows max requests per window from one IP, counted in memory.
type rateLimit struct {
	max    int
	window time.Duration
	path   string // where to send people who hit the limit
	alert  string

	mu   sync.Mutex
	hits map[string]*rateWindow
}

type rateWindow struct {
	count   int
	resetAt time.Time
}

func (l *rateLimit) wrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if l.exceeded(remoteIP(r), time.Now()) {
			redirect(w, r, l.path, views.Flash{Alert: l.alert})
			return
		}
		next(w, r)
	}
}

func (l *rateLimit) exceeded(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[string]*rateWindow{}
	}
	w := l.hits[ip]
	if w == nil || !now.Before(w.resetAt) {
		for key, old := range l.hits {
			if !now.Before(old.resetAt) {
				delete(l.hits, key)
			}
		}
		w = &rateWindow{resetAt: now.Add(l.window)}
		l.hits[ip] = w
	}
	w.count++
	return w.count > l.max
}

// remoteIP is the peer address or, when the peer is a private address like
// kamal-proxy's, the nearest public address in X-Forwarded-For.
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(forwarded) - 1; i >= 0 && privateIP(host); i-- {
		if ip := strings.TrimSpace(forwarded[i]); ip != "" {
			host = ip
		}
	}
	return host
}

func privateIP(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	return err == nil && (addr.IsLoopback() || addr.IsPrivate())
}
