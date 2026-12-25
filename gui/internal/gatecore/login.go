package gatecore

import (
	"net"
	"net/http"
	"strconv"
	"time"
)

// ServeLogin handles the secret login endpoint.
func (g *Gate) ServeLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		WritePlain(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	next := q.Get("next")
	if next == "" {
		next = g.cfg.NextDefault
	}
	if !ValidNext(next) {
		WritePlain(w, http.StatusBadRequest, "invalid next")
		return
	}
	ip := clientIP(r)
	// The token decides first: a correct token always succeeds, so a web page
	// cannot lock the user out by spending the failure budget on wrong tokens.
	if !TokenMatches(g.secret, q.Get("token")) {
		if !g.loginAllowed(ip) {
			w.Header().Set("Retry-After", strconv.Itoa(int(g.loginWin.Seconds())))
			WritePlain(w, http.StatusTooManyRequests, "too many failed logins")
			return
		}
		g.recordLoginFailure(ip)
		WritePlain(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	g.clearLoginFailures(ip)
	sid, err := NewSessionID()
	if err != nil {
		WritePlain(w, http.StatusInternalServerError, "internal error")
		return
	}
	g.table.Issue(sid, time.Now())
	http.SetCookie(w, &http.Cookie{
		Name:        g.cfg.CookieName,
		Value:       sid,
		Path:        "/",
		HttpOnly:    true,
		Secure:      true,
		SameSite:    http.SameSiteNoneMode,
		Partitioned: true,
	})
	w.Header().Set("Location", next)
	w.WriteHeader(http.StatusSeeOther)
}

func (g *Gate) loginAllowed(ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.failures[ip]
	if st == nil {
		return true
	}
	if time.Since(st.start) >= g.loginWin {
		delete(g.failures, ip)
		return true
	}
	return st.count < g.loginLimit
}

func (g *Gate) recordLoginFailure(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.failures[ip]
	if st == nil || time.Since(st.start) >= g.loginWin {
		st = &failWindow{start: time.Now()}
		g.failures[ip] = st
	}
	st.count++
}

func (g *Gate) clearLoginFailures(ip string) {
	g.mu.Lock()
	delete(g.failures, ip)
	g.mu.Unlock()
}

func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
