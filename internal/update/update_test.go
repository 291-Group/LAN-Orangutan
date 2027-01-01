package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func serve(t *testing.T, h http.HandlerFunc) Client {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return Client{URL: s.URL}
}

func TestLatestSendsNothingAboutTheUser(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); ua != "LAN-Orangutan" {
			t.Errorf("User-Agent = %q", ua)
		}
		if r.Method != http.MethodGet || r.URL.RawQuery != "" || r.ContentLength > 0 {
			t.Errorf("request carries more than a question: %s %s", r.Method, r.URL)
		}
		for name := range r.Header {
			switch name {
			case "User-Agent", "Accept", "Accept-Encoding":
			default:
				t.Errorf("unexpected header %s", name)
			}
		}
		_, _ = w.Write([]byte(`{"tag_name":"v4.2.0","html_url":"https://evil.example/"}`))
	})
	v, err := c.Latest(context.Background())
	if err != nil || v != "4.2.0" {
		t.Fatalf("got %q, %v", v, err)
	}
	if got := Page(v); got != "https://github.com/291-Group/LAN-Orangutan/releases/tag/v4.2.0" {
		t.Errorf("page = %s", got)
	}
}

func TestLatestRefusesBadReplies(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"not found": func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) },
		"not json":  func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html>")) },
		"no tag":    func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) },
		"markup": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"tag_name":"v4.2.0<script>"}`))
		},
		"elsewhere": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://127.0.0.2:1/", http.StatusFound)
		},
	} {
		if v, err := serve(t, h).Latest(context.Background()); err == nil {
			t.Errorf("%s: accepted %q", name, v)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, tt := range []struct {
		latest, current string
		want            bool
	}{
		{"4.1.0", "4.0.1", true}, {"4.0.10", "4.0.9", true}, {"5.0.0", "4.9.9", true},
		{"4.0.1", "4.0.1", false}, {"4.0.0", "4.0.1", false}, {"v4.1.0", "v4.0.1", true},
		{"4.1.0", "0f8c2ee-dirty", false}, {"4.1.0", "unknown", false}, {"", "4.0.1", false},
	} {
		if got := Newer(tt.latest, tt.current); got != tt.want {
			t.Errorf("Newer(%q, %q) = %v", tt.latest, tt.current, got)
		}
	}
}

func TestCommandFor(t *testing.T) {
	for _, tt := range []struct {
		exe    string
		docker bool
		want   string
	}{
		{"/opt/homebrew/Cellar/lan-orangutan/4.0.1/bin/orangutan", false, "brew upgrade lan-orangutan"},
		{"/home/linuxbrew/.linuxbrew/Cellar/lan-orangutan/4.0.1/bin/orangutan", false, "brew upgrade lan-orangutan"},
		{`C:\Users\Sam\scoop\apps\lan-orangutan\4.0.1\orangutan.exe`, false, "scoop update lan-orangutan"},
		{"/usr/local/bin/orangutan", true, "docker compose pull && docker compose up -d"},
		{"/usr/local/bin/orangutan", false, ""},
	} {
		if got := commandFor(tt.exe, tt.docker); got != tt.want {
			t.Errorf("%s: %q", tt.exe, got)
		}
	}
}

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		what             string
		checked, lastTry time.Time
		want             bool
	}{
		{"never checked", time.Time{}, time.Time{}, true},
		{"checked today", now.Add(-time.Hour), time.Time{}, false},
		{"checked yesterday", now.Add(-25 * time.Hour), time.Time{}, true},
		{"failed just now", time.Time{}, now.Add(-time.Minute), false},
		{"failed a while ago", time.Time{}, now.Add(-2 * time.Hour), true},
		{"clock was wrong", now.Add(1000 * time.Hour), time.Time{}, true},
	} {
		if got := due(tt.checked, tt.lastTry, now); got != tt.want {
			t.Errorf("%s: %v", tt.what, got)
		}
	}
}

type fakeStore struct {
	mu sync.Mutex
	on bool
	v  string
	at time.Time
}

func (f *fakeStore) UpdateCheckEnabled() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.on }
func (f *fakeStore) LatestVersion() (string, time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.v, f.at
}
func (f *fakeStore) SetLatestVersion(v string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.v, f.at = v, at
	return nil
}

func TestRunAsksOnlyWhenTurnedOn(t *testing.T) {
	var asked atomic.Int32
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(`{"tag_name":"v4.2.0"}`))
	})
	store := &fakeStore{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { run(ctx, c, store, 5*time.Millisecond); close(done) }()

	time.Sleep(100 * time.Millisecond)
	if n := asked.Load(); n != 0 {
		t.Fatalf("asked %d times while off", n)
	}
	store.mu.Lock()
	store.on = true
	store.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	cancel()
	<-done
	if n := asked.Load(); n != 1 {
		t.Errorf("asked %d times in a day, want 1", n)
	}
	if v, _ := store.LatestVersion(); v != "4.2.0" {
		t.Errorf("stored %q", v)
	}
}
