package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/auth"
)

func formPost(path, site string, form url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if site != "" {
		r.Header.Set("Sec-Fetch-Site", site)
	}
	return r
}

// Before a password exists, a form on another site must not be able to choose
// it.
func TestSetupRefusesCrossSiteForm(t *testing.T) {
	h, authn, saved := newSetupHandler(t)
	form := url.Values{"password": {"attacker-pass-1"}, "confirm": {"attacker-pass-1"}}

	rec := httptest.NewRecorder()
	setupHandler(h, saved).ServeHTTP(rec, formPost(auth.SetupPath, "cross-site", form))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site setup = %d, want 403", rec.Code)
	}
	if authn.Enabled() || *saved != "" {
		t.Fatal("a cross-site form set the password")
	}

	rec = httptest.NewRecorder()
	setupHandler(h, saved).ServeHTTP(rec, formPost(auth.SetupPath, "same-origin", form))
	if rec.Code != http.StatusSeeOther || !authn.Enabled() {
		t.Fatalf("own setup page = %d, enabled %v; want it to work", rec.Code, authn.Enabled())
	}
}

func TestLoginRefusesCrossSiteForm(t *testing.T) {
	h, _ := newTestHandler(t, testPassword)
	rec := httptest.NewRecorder()
	h.HandleLogin(rec, formPost(auth.LoginPath, "cross-site", url.Values{"password": {testPassword}}))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site login = %d, want 403", rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.SessionCookie && c.Value != "" {
			t.Fatal("a cross-site login got a session")
		}
	}
}

// A link on another site to /logout does not sign you out.
func TestLogoutIgnoresCrossSiteLink(t *testing.T) {
	h, authn := newTestHandler(t, testPassword)
	token, ok := authn.Login("192.168.1.5:5000", testPassword)
	if !ok {
		t.Fatal("login failed")
	}
	cookie := &http.Cookie{Name: auth.SessionCookie, Value: token}

	r := httptest.NewRequest(http.MethodGet, auth.LogoutPath, nil)
	r.AddCookie(cookie)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	h.HandleLogout(httptest.NewRecorder(), r)

	signedIn := func() bool {
		ok := false
		next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ok = true })
		check := httptest.NewRequest(http.MethodGet, "/", nil)
		check.AddCookie(cookie)
		authn.Middleware(next).ServeHTTP(httptest.NewRecorder(), check)
		return ok
	}
	if !signedIn() {
		t.Fatal("a cross-site link signed the user out")
	}

	r = httptest.NewRequest(http.MethodGet, auth.LogoutPath, nil)
	r.AddCookie(cookie)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	h.HandleLogout(httptest.NewRecorder(), r)
	if signedIn() {
		t.Fatal("signing out from our own page did not end the session")
	}
}

func TestLoginFormSizeIsCapped(t *testing.T) {
	h, _ := newTestHandler(t, testPassword)
	big := url.Values{"password": {strings.Repeat("a", maxFormBytes+10)}}
	rec := httptest.NewRecorder()
	h.HandleLogin(rec, formPost(auth.LoginPath, "same-origin", big))
	if rec.Code == http.StatusSeeOther {
		t.Fatal("an oversized form was accepted")
	}
}

// Over plain HTTP to anything but localhost a browser sends no Sec-Fetch-Site,
// and Origin is the only thing left to say where the form came from. Signing
// in from another machine on the network is still our own form (GitHub #72).
func TestLoginAcceptsSameOriginFormWithoutFetchMetadata(t *testing.T) {
	h, _ := newTestHandler(t, testPassword)
	r := formPost(auth.LoginPath, "", url.Values{"password": {testPassword}})
	r.Host = "192.168.1.10:291"
	r.Header.Set("Origin", "http://192.168.1.10:291")
	rec := httptest.NewRecorder()
	h.HandleLogin(rec, r)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("same-origin login over plain HTTP = %d, want 303", rec.Code)
	}
}

// The pages must not set a referrer policy that makes the browser send
// Origin: null on their own form posts, or the check above cannot tell them
// apart from another site's.
func TestLoginPageKeepsOriginIntact(t *testing.T) {
	h, _ := newTestHandler(t, testPassword)
	rec := httptest.NewRecorder()
	h.HandleLogin(rec, httptest.NewRequest(http.MethodGet, auth.LoginPath, nil))
	if body := rec.Body.String(); !strings.Contains(body, `name="referrer" content="same-origin"`) {
		t.Fatal("login page must set a referrer policy that leaves Origin intact")
	}
}

// Over plain HTTP to a LAN address a browser sends no Sec-Fetch-Site, only
// Origin. Our own forms must get through on that alone, and a form on another
// site must not (#72).
func TestFormsOverPlainHTTP(t *testing.T) {
	const own = "http://192.168.1.5:291"
	for origin, want := range map[string]int{
		own:                    http.StatusSeeOther,
		"http://192.168.1.6":   http.StatusForbidden,
		"https://evil.example": http.StatusForbidden,
		"null":                 http.StatusForbidden,
	} {
		h, authn, saved := newSetupHandler(t)
		send := func(path string, next http.Handler, form url.Values) int {
			r := formPost(path, "", form)
			r.Host = "192.168.1.5:291"
			r.Header.Set("Origin", origin)
			rec := httptest.NewRecorder()
			next.ServeHTTP(rec, r)
			return rec.Code
		}
		form := url.Values{"password": {"a-good-pass-1"}, "confirm": {"a-good-pass-1"}}
		if got := send(auth.SetupPath, setupHandler(h, saved), form); got != want {
			t.Errorf("setup, Origin %s = %d, want %d", origin, got, want)
		}
		if want == http.StatusForbidden {
			if authn.Enabled() {
				t.Errorf("setup, Origin %s set a password", origin)
			}
			if _, err := authn.SetPassword("a-good-pass-1"); err != nil {
				t.Fatal(err)
			}
		}
		if got := send(auth.LoginPath, http.HandlerFunc(h.HandleLogin), form); got != want {
			t.Errorf("login, Origin %s = %d, want %d", origin, got, want)
		}
	}
}

// "no-referrer" on a page makes the browser send "Origin: null" with its
// forms, which is refused above. A page's own tag overrides the header the
// server sends, so every template is checked (#72).
func TestPagesKeepOriginOnTheirOwnForms(t *testing.T) {
	pages, err := filepath.Glob("templates/*.html")
	if err != nil || len(pages) == 0 {
		t.Fatalf("no templates found: %v", err)
	}
	for _, page := range pages {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), `content="no-referrer"`) {
			t.Errorf("%s: referrer policy no-referrer breaks sign in over plain HTTP; use same-origin", page)
		}
	}
	for _, page := range []string{"templates/login.html", "templates/setup.html"} {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `<meta name="referrer" content="same-origin">`) {
			t.Errorf("%s: want referrer policy same-origin", page)
		}
	}
}
