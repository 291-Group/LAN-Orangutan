package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The web app manifest and its icons are what let Chrome and Edge offer to
// install LAN Orangutan as an app. They are served from /static, which stays
// public, because browsers fetch the manifest without the session cookie.

func TestManifestServedAsJSON(t *testing.T) {
	h := staticServer(t)

	req := httptest.NewRequest(http.MethodGet, "/static/manifest.json", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var m struct {
		Name            string `json:"name"`
		ShortName       string `json:"short_name"`
		Description     string `json:"description"`
		StartURL        string `json:"start_url"`
		Scope           string `json:"scope"`
		Display         string `json:"display"`
		BackgroundColor string `json:"background_color"`
		ThemeColor      string `json:"theme_color"`
		Icons           []struct {
			Src     string `json:"src"`
			Sizes   string `json:"sizes"`
			Type    string `json:"type"`
			Purpose string `json:"purpose"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}

	checks := map[string][2]string{
		"name":             {m.Name, "LAN Orangutan"},
		"short_name":       {m.ShortName, "LAN Orangutan"},
		"description":      {m.Description, "Self-hosted network discovery for homelabbers with Tailscale support."},
		"start_url":        {m.StartURL, "/"},
		"scope":            {m.Scope, "/"},
		"display":          {m.Display, "standalone"},
		"background_color": {m.BackgroundColor, "#ffffff"},
		"theme_color":      {m.ThemeColor, "#ffffff"},
	}
	for field, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", field, c[0], c[1])
		}
	}

	// Chrome needs a 192 and a 512 icon to offer install. Each listed icon
	// must exist, be served as PNG and really be the size it claims.
	want := map[string]bool{"192x192": false, "512x512": false}
	for _, icon := range m.Icons {
		if icon.Type != "image/png" || icon.Purpose != "any" {
			t.Errorf("icon %s: type %q purpose %q, want image/png and any", icon.Src, icon.Type, icon.Purpose)
		}
		if _, ok := want[icon.Sizes]; ok {
			want[icon.Sizes] = true
		}
		checkIcon(t, h, icon.Src, icon.Sizes)
	}
	for size, found := range want {
		if !found {
			t.Errorf("manifest has no %s icon", size)
		}
	}
}

func TestAppleTouchIconServed(t *testing.T) {
	checkIcon(t, staticServer(t), "/static/icon-180.png", "180x180")
}

// checkIcon fetches an icon and checks its content type and pixel size.
func checkIcon(t *testing.T, h http.Handler, src, sizes string) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, src, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("%s: status = %d, want 200", src, rec.Code)
		return
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("%s: Content-Type = %q, want image/png", src, ct)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Errorf("%s: not a PNG: %v", src, err)
		return
	}
	var w, hgt int
	if _, err := fmt.Sscanf(sizes, "%dx%d", &w, &hgt); err != nil || cfg.Width != w || cfg.Height != hgt {
		t.Errorf("%s: %dx%d, want %s", src, cfg.Width, cfg.Height, sizes)
	}
}

// Every page template links the manifest, the Apple touch icon and the theme
// colour, so whichever page someone opens first, the browser can offer install.
func TestEveryPageLinksManifest(t *testing.T) {
	pages, err := fs.Glob(templateFS, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	need := []string{
		`<link rel="manifest" href="/static/manifest.json">`,
		`<link rel="apple-touch-icon" sizes="180x180" href="/static/icon-180.png">`,
		`<meta name="theme-color" content="#ffffff">`,
	}
	checked := 0
	for _, p := range pages {
		data, err := fs.ReadFile(templateFS, p)
		if err != nil {
			t.Fatal(err)
		}
		// Partials (_langpicker.html) are included inside a page, not pages.
		if !bytes.Contains(data, []byte("<head>")) {
			continue
		}
		checked++
		head := string(data[:bytes.Index(data, []byte("</head>"))])
		for _, n := range need {
			if !strings.Contains(head, n) {
				t.Errorf("%s: <head> is missing %s", p, n)
			}
		}
	}
	if checked < 5 {
		t.Errorf("checked %d page templates, want at least 5 (index, login, setup, settings, credits)", checked)
	}
}

// The rendered sign-in page carries the links too: it is the first page a
// password-protected install shows.
func TestLoginPageLinksManifest(t *testing.T) {
	h, _ := newTestHandler(t, testPassword)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rec := httptest.NewRecorder()
	h.HandleLogin(rec, req)

	if !strings.Contains(rec.Body.String(), `rel="manifest" href="/static/manifest.json"`) {
		t.Error("rendered login page does not link the manifest")
	}
}
