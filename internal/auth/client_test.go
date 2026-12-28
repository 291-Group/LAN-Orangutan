package auth

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
)

func TestCrossSite(t *testing.T) {
	cases := []struct {
		name          string
		site, origin  string
		host          string
		wantCrossSite bool
	}{
		{"own page", "same-origin", "", "lan:291", false},
		{"typed address or bookmark", "none", "", "lan:291", false},
		{"link on another site", "cross-site", "", "lan:291", true},
		{"sibling subdomain", "same-site", "", "lan:291", true},
		{"script, no browser headers", "", "", "lan:291", false},
		{"plain HTTP or older browser, own origin", "", "http://lan:291", "lan:291", false},
		{"plain HTTP or older browser, other origin", "", "https://evil.example", "lan:291", true},
		{"opaque origin", "", "null", "lan:291", true},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodPost, "/api/devices", nil)
		r.Host = c.host
		if c.site != "" {
			r.Header.Set("Sec-Fetch-Site", c.site)
		}
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if got := CrossSite(r); got != c.wantCrossSite {
			t.Errorf("%s: CrossSite = %v, want %v", c.name, got, c.wantCrossSite)
		}
	}
}

func TestClientAddrTrustsOnlyConfiguredProxies(t *testing.T) {
	a := newTestAuth(t)

	r := httptest.NewRequest(http.MethodPost, "/login", nil)
	r.RemoteAddr = "192.168.1.9:5000"
	r.Header.Set("X-Forwarded-For", "6.6.6.6")
	if got := a.ClientAddr(r); got != "192.168.1.9" {
		t.Errorf("untrusted sender: ClientAddr = %q, want the connection's own address", got)
	}

	a.SetTrustedProxies([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")})
	r.RemoteAddr = "127.0.0.1:5000"
	// The client wrote the first entry; the proxy appended the real address.
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 192.168.1.20")
	if got := a.ClientAddr(r); got != "192.168.1.20" {
		t.Errorf("trusted proxy: ClientAddr = %q, want the address the proxy saw", got)
	}
}

func TestIsHTTPS(t *testing.T) {
	a := newTestAuth(t)

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	r.Header.Set("X-Forwarded-Proto", "https")
	if a.IsHTTPS(r) {
		t.Error("X-Forwarded-Proto from an untrusted sender must be ignored")
	}
	a.SetTrustedProxies([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")})
	if !a.IsHTTPS(r) {
		t.Error("X-Forwarded-Proto https from a trusted proxy should count")
	}

	direct := httptest.NewRequest(http.MethodGet, "/", nil)
	direct.TLS = &tls.ConnectionState{}
	if !a.IsHTTPS(direct) {
		t.Error("a direct TLS connection is HTTPS")
	}
}

// Behind a trusted proxy that terminates TLS, the session cookie is Secure.
func TestCookieSecureBehindProxy(t *testing.T) {
	a := newTestAuth(t)
	a.SetTrustedProxies([]netip.Prefix{netip.MustParsePrefix("10.0.0.2/32")})
	r := httptest.NewRequest(http.MethodPost, "/login", nil)
	r.RemoteAddr = "10.0.0.2:4000"
	r.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	a.SetCookie(rec, r, "tok")
	if c := rec.Result().Cookies(); len(c) != 1 || !c[0].Secure {
		t.Errorf("cookie = %+v, want Secure", c)
	}
}

// One IPv6 client owns a whole /64, so every address in it shares a lockout.
func TestClientKeyGroupsIPv6By64(t *testing.T) {
	a := clientKey("[2001:db8:1:2::1]:5000")
	b := clientKey("[2001:db8:1:2:ffff::9]:6000")
	c := clientKey("[2001:db8:1:3::1]:5000")
	if a != b {
		t.Errorf("same /64 gave different keys: %q %q", a, b)
	}
	if a == c {
		t.Errorf("different /64s share a key: %q", a)
	}
	if got := clientKey("192.168.1.5:5000"); got != "192.168.1.5" {
		t.Errorf("IPv4 key = %q", got)
	}
}

// A burst of parallel attempts gets no more than maxAttempts checks in total.
// Before, every request passed the lockout test while bcrypt ran for the
// first ones, so a burst got as many guesses as it had requests.
func TestParallelAttemptsCannotExceedLimit(t *testing.T) {
	a := newTestAuth(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ok := a.reserveAttempt("192.168.1.66"); ok {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != maxAttempts {
		t.Errorf("%d attempts were let through, want %d", allowed, maxAttempts)
	}
	if !a.LockedOut("192.168.1.66:1") {
		t.Error("the address should be locked out after the burst")
	}
}
