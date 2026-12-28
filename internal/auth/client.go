package auth

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

// SetTrustedProxies names the reverse proxies whose forwarding headers are
// believed. Behind a proxy every request arrives from the proxy's own address,
// so without this the login lockout would treat all visitors as one (one
// person's typos lock everyone out) and the session cookie would never be
// marked Secure, because the proxy, not this server, holds the TLS
// connection. Headers from any other address are ignored: a client could
// otherwise claim to be anyone and dodge the lockout.
func (a *Authenticator) SetTrustedProxies(proxies []netip.Prefix) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.trustedProxies = append([]netip.Prefix(nil), proxies...)
}

func (a *Authenticator) trustedProxy(addr netip.Addr) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	addr = addr.Unmap()
	for _, p := range a.trustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// remoteIP is the address the TCP connection came from.
func remoteIP(r *http.Request) (netip.Addr, bool) {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

// ClientAddr is the address of the person making the request. Normally that is
// the connection's own address; behind a trusted proxy it is the nearest
// address in X-Forwarded-For that is not itself a trusted proxy. Walking from
// the right matters: everything to the left of the proxy's own entry was
// written by the client and could be invented.
func (a *Authenticator) ClientAddr(r *http.Request) string {
	addr, ok := remoteIP(r)
	if !ok {
		return r.RemoteAddr
	}
	if !a.trustedProxy(addr) {
		return addr.String()
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		hop = hop.Unmap()
		if !a.trustedProxy(hop) {
			return hop.String()
		}
	}
	return addr.String()
}

// IsHTTPS reports whether the browser reached us over HTTPS, directly or
// through a trusted proxy that says so.
func (a *Authenticator) IsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	addr, ok := remoteIP(r)
	if !ok || !a.trustedProxy(addr) {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

// CrossSite reports whether a browser says the request was started by a
// different site: a link, a form or a script on someone else's page. Such a
// request must never change anything here.
//
// Sec-Fetch-Site is set by the browser and cannot be forged by a page. Both
// "cross-site" and "same-site" are refused: "same-site" is a sibling
// subdomain (another app behind the same domain), which is still a different
// origin. Browsers send it only over HTTPS or to localhost, so a dashboard
// opened at http://192.168.1.5:291 never gets it. Requests without it (those,
// scripts, curl, older browsers) fall back to comparing Origin with Host when
// a browser sent an Origin.
func CrossSite(r *http.Request) bool {
	switch strings.ToLower(r.Header.Get("Sec-Fetch-Site")) {
	case "cross-site", "same-site":
		return true
	case "same-origin", "none":
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	if origin == "null" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return true
	}
	return !strings.EqualFold(u.Host, r.Host)
}
