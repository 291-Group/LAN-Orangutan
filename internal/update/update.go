// Package update looks up the latest release, for users who have asked it to.
//
// LAN Orangutan contacts nobody on its own. This runs only once the user turns
// the check on, or asks for one with "orangutan version --check". It is a plain
// request for a public page: no version, no identifier and nothing about the
// network or its devices goes with it.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	latestURL = "https://api.github.com/repos/291-Group/LAN-Orangutan/releases/latest"
	pageURL   = "https://github.com/291-Group/LAN-Orangutan/releases/tag/v"

	// userAgent is required by GitHub. It leaves the version out, as the
	// webhooks do: which version is running is nobody else's business.
	userAgent = "LAN-Orangutan"

	timeout  = 10 * time.Second
	maxReply = 1 << 20

	// Interval is how often a running server asks, and RetryAfter how long it
	// waits after an attempt that failed.
	Interval   = 24 * time.Hour
	RetryAfter = time.Hour
)

var releaseVersion = regexp.MustCompile(`^v?(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)

// Client asks for the latest release. The zero value asks GitHub.
type Client struct {
	URL string // tests point this at their own server
}

// Latest returns the newest released version, such as "4.1.0".
func (c Client) Latest(ctx context.Context) (string, error) {
	url := c.URL
	if url == "" {
		url = latestURL
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")

	client := &http.Client{CheckRedirect: func(next *http.Request, via []*http.Request) error {
		// GitHub redirects within its API when a repository is renamed. Going
		// anywhere else is not what the user agreed to.
		if len(via) > 3 || next.URL.Host != via[0].URL.Host || next.URL.Scheme != via[0].URL.Scheme {
			return errors.New("unexpected redirect")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the release page answered %s", resp.Status)
	}
	var body struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReply)).Decode(&body); err != nil {
		return "", fmt.Errorf("could not read the release page: %w", err)
	}
	if !releaseVersion.MatchString(body.TagName) {
		return "", errors.New("the release page named no version")
	}
	return strings.TrimPrefix(body.TagName, "v"), nil
}

// Newer reports whether latest is a later release than current. A build that is
// not a plain release, such as one from source, is never told to update.
func Newer(latest, current string) bool {
	l, c := parse(latest), parse(current)
	if l == nil || c == nil {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func parse(v string) []int {
	m := releaseVersion.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	out := make([]int, 3)
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out
}

// Page is the address of a version's release page. It is built here rather
// than taken from the reply, so a reply can never choose where a link goes.
func Page(version string) string {
	return pageURL + version
}

// Command is the upgrade command for the way this copy was installed, or "" when
// there is none and the user downloads the release instead.
func Command() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	_, err = os.Stat("/.dockerenv")
	return commandFor(exe, err == nil)
}

func commandFor(exe string, docker bool) string {
	path := strings.ToLower(strings.ReplaceAll(exe, `\`, "/"))
	switch {
	case docker:
		return "docker compose pull && docker compose up -d"
	case strings.Contains(path, "/cellar/lan-orangutan/"):
		return "brew upgrade lan-orangutan"
	case strings.Contains(path, "/scoop/apps/lan-orangutan/"):
		return "scoop update lan-orangutan"
	}
	return ""
}

// Store is the part of storage the checker needs.
type Store interface {
	UpdateCheckEnabled() bool
	LatestVersion() (version string, checkedAt time.Time)
	SetLatestVersion(version string, at time.Time) error
}

// Check asks once and remembers the answer.
func Check(ctx context.Context, c Client, store Store) error {
	version, err := c.Latest(ctx)
	if err != nil {
		return err
	}
	return store.SetLatestVersion(version, time.Now())
}

// Run checks once a day for as long as the user has it turned on. The setting is
// read each time, so turning it off stops the requests at once and turning it
// on from the command line is noticed without a restart.
func Run(ctx context.Context, c Client, store Store) {
	run(ctx, c, store, time.Minute)
}

func run(ctx context.Context, c Client, store Store, tick time.Duration) {
	t := time.NewTicker(tick)
	defer t.Stop()
	var lastTry time.Time
	for {
		_, checked := store.LatestVersion()
		if store.UpdateCheckEnabled() && due(checked, lastTry, time.Now()) {
			lastTry = time.Now()
			_ = Check(ctx, c, store) // quiet: tried again later
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// due reports whether it is time to ask again. A check time in the future, from
// a clock that was wrong, does not hold checks off until it is reached.
func due(checked, lastTry, now time.Time) bool {
	if !lastTry.IsZero() && now.Sub(lastTry) < RetryAfter {
		return false
	}
	return checked.After(now) || now.Sub(checked) >= Interval
}
