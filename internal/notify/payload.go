package notify

import (
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/291-Group/LAN-Orangutan/internal/i18n"
	"github.com/291-Group/LAN-Orangutan/internal/scanner"
	"github.com/291-Group/LAN-Orangutan/internal/types"

	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// Payload is the JSON body posted to a webhook.
//
// The one-line message goes in both "text" and "content" so the common chat
// services show it without any setup: Slack and Telegram read "text", Discord
// reads "content". Anything else (Home Assistant, a script) can use the
// structured fields.
type Payload struct {
	Event      string        `json:"event"`
	Time       string        `json:"time"`
	Text       string        `json:"text"`
	Content    string        `json:"content"`
	Device     PayloadDevice `json:"device"`
	PreviousIP string        `json:"previous_ip,omitempty"`
	// ChatID is filled only for Telegram, copied from the chat_id in the
	// webhook URL. See telegramChat.
	ChatID string `json:"chat_id,omitempty"`
	// MessageThreadID is Telegram's topic within a group, copied from the URL
	// the same way.
	MessageThreadID string `json:"message_thread_id,omitempty"`

	// The Apprise fields are filled only for an Apprise API server. See
	// appriseURL. Body and Title are what Apprise sends on; Type sets its
	// icon and colour.
	Body  string `json:"body,omitempty"`
	Title string `json:"title,omitempty"`
	Type  string `json:"type,omitempty"`
	// URLs and Tag are copied from the webhook URL's query: urls names the
	// services for a stateless /notify call, tag picks targets from a saved
	// configuration.
	URLs string `json:"urls,omitempty"`
	Tag  string `json:"tag,omitempty"`
}

// PayloadDevice is the device an event is about.
type PayloadDevice struct {
	IP string `json:"ip"`
	// MAC is empty when the scan could not read it (no sudo).
	MAC string `json:"mac"`
	// Hostname is the name as the dashboard shows it: the user's own name for
	// the device when set, otherwise the scanned one.
	Hostname string `json:"hostname"`
	Vendor   string `json:"vendor"`
	Label    string `json:"label"`
	Group    string `json:"group"`
	Type     string `json:"type"`
}

// NewPayload builds the body for one change. Only the one-line message is in
// lang; the event name and the device fields are the same in every language, so
// a script that reads them does not depend on it.
func NewPayload(lang string, c Change) Payload {
	d := c.Device
	text := Message(lang, c)
	return Payload{
		Event:   c.Event,
		Time:    c.Time.Format(time.RFC3339),
		Text:    text,
		Content: text,
		Device: PayloadDevice{
			IP:       d.IP,
			MAC:      d.MAC,
			Hostname: d.DisplayHostname(),
			Vendor:   scanner.DeviceVendor(&d),
			Label:    d.Label,
			Group:    d.Group,
			Type:     d.Type,
		},
		PreviousIP: c.PreviousIP,
	}
}

// TestPayload is what the Send test button posts. It uses a made-up device so a
// receiver that parses the device fields sees the real shape.
func TestPayload(lang string, now time.Time) Payload {
	return NewPayload(lang, Change{
		Event: EventTest,
		Device: types.Device{
			IP:       "192.0.2.10",
			MAC:      "00:00:5e:00:53:01",
			Hostname: "example-device",
		},
		Time: now,
	})
}

// Message is the one-line, human-readable description of a change, in
// lang.
func Message(lang string, c Change) string {
	d := c.Device
	name := isolate(lang, deviceName(&d))
	switch c.Event {
	case EventNew:
		return i18n.T(lang, "notify.new", "name", name)
	case EventUnexpected:
		return i18n.T(lang, "notify.unexpected", "name", name)
	case EventMissing:
		return i18n.T(lang, "notify.missing", "name", name,
			"time", isolate(lang, d.LastSeen.Local().Format("2006-01-02 15:04")))
	case EventMoved:
		return i18n.T(lang, "notify.moved", "name", isolate(lang, deviceTitle(&d)),
			"from", isolate(lang, c.PreviousIP), "to", isolate(lang, d.IP))
	case EventTest:
		return i18n.T(lang, "notify.test")
	}
	return fmt.Sprintf("%s: %s", c.Event, name)
}

// isolate wraps a value in Unicode's invisible isolate marks when lang is
// written right to left. Without them an address or a Latin name inside an
// Arabic or Hebrew sentence gets its parts shown in the wrong order, and a chat
// app gives no other way to mark it.
func isolate(lang, s string) string {
	if i18n.Get(lang).Dir != "rtl" {
		return s
	}
	return "\u2068" + s + "\u2069"
}

// deviceTitle is the best name for a device: the user's label, then its
// hostname as shown, then its vendor, then its address.
func deviceTitle(d *types.Device) string {
	if d.Label != "" {
		return d.Label
	}
	if h := d.DisplayHostname(); h != "" {
		return h
	}
	if v := scanner.DeviceVendor(d); v != "" && v != "Unknown" {
		return v
	}
	return d.IP
}

// deviceName is the title followed by the address and vendor, when those add
// anything: "Living Room TV (192.168.1.20, Apple)".
func deviceName(d *types.Device) string {
	title := deviceTitle(d)
	var extra []string
	if title != d.IP {
		extra = append(extra, d.IP)
	}
	if v := scanner.DeviceVendor(d); v != "" && v != "Unknown" && v != title {
		extra = append(extra, v)
	}
	if len(extra) == 0 {
		return title
	}
	return title + " (" + strings.Join(extra, ", ") + ")"
}

// maxURLLen bounds a webhook URL. Real ones are well under this; it only stops
// a pasted blob from bloating the state file.
const maxURLLen = 2048

// ValidateURL checks a webhook URL is an absolute http or https URL with a host,
// and returns it trimmed.
func ValidateURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", uerr.New("url.empty", "enter the webhook URL")
	}
	if len(raw) > maxURLLen {
		return "", uerr.Newf("url.tooLong", "the URL is longer than %d characters", "max", maxURLLen)
	}
	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", uerr.New("url.spaces", "the URL cannot contain spaces")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", uerr.New("url.invalid", "not a valid URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", uerr.New("url.scheme", "the URL must start with http:// or https://")
	}
	if u.Hostname() == "" {
		return "", uerr.New("url.noHost", "the URL has no host")
	}
	return raw, nil
}

// MaskURL shows only the scheme and host of a webhook URL, since the rest often
// holds a secret: a Telegram bot token, a Discord or Slack webhook key. Anything
// hidden is marked with an ellipsis, as in https://api.telegram.org/…
func MaskURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "…"
	}
	masked := strings.ToLower(u.Scheme) + "://" + u.Host
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		masked += "/…"
	}
	return masked
}

// isHost reports whether a webhook URL points at the given host.
func isHost(u *url.URL, host string) bool {
	return strings.EqualFold(u.Hostname(), host)
}

// telegramChat copies chat_id (and message_thread_id) from a Telegram Bot API
// URL into the payload. Telegram's documentation lists the query string and a
// JSON body as ways to pass parameters but does not promise to merge the two,
// so the chat is also put in the JSON body, where sendMessage is documented to
// read it. The user still only pastes
// https://api.telegram.org/bot<token>/sendMessage?chat_id=<id>.
func telegramChat(u *url.URL, p *Payload) {
	if !isHost(u, "api.telegram.org") {
		return
	}
	q := u.Query()
	p.ChatID = q.Get("chat_id")
	p.MessageThreadID = q.Get("message_thread_id")
}

// ntfyPlain reports whether a webhook is an ntfy.sh topic that should get the
// message as plain text. ntfy publishes the request body as the notification,
// so a JSON body would show up as raw JSON. A URL that turns on ntfy's own
// templating (tpl or template) is left alone, since it is asking for the JSON.
func ntfyPlain(u *url.URL) bool {
	if !isHost(u, "ntfy.sh") {
		return false
	}
	q := u.Query()
	_, tpl := q["tpl"]
	_, template := q["template"]
	return !tpl && !template
}

// gotifyDefaultPriority is the priority a Gotify message gets unless the URL
// asks for another. Gotify's Android app shows 4 to 7 as a normal notification
// with sound; a new Gotify application defaults to 0, which arrives silently.
const gotifyDefaultPriority = 5

// GotifyMessage is the body Gotify's POST /message expects. Gotify rejects a
// body without "message", so the generic Payload does not work there.
type GotifyMessage struct {
	Title    string `json:"title"`
	Message  string `json:"message"`
	Priority int    `json:"priority"`
}

// gotifyURL reports whether a webhook is a Gotify server's message endpoint:
// a path ending in /message (Gotify can sit behind a proxy under a sub-path)
// and an application token in the query, which is how Gotify takes it when no
// header can be set. Gotify is self-hosted, so it cannot be told by its host.
func gotifyURL(u *url.URL) bool {
	if path.Base(strings.TrimRight(u.Path, "/")) != "message" {
		return false
	}
	return u.Query().Get("token") != ""
}

// gotifyBody builds the Gotify message for a payload. A priority from 0 to 10
// in the URL (?token=...&priority=8) replaces the default; Gotify ignores the
// extra query parameter.
func gotifyBody(u *url.URL, p Payload) GotifyMessage {
	priority := gotifyDefaultPriority
	if v, err := strconv.Atoi(u.Query().Get("priority")); err == nil && v >= 0 && v <= 10 {
		priority = v
	}
	return GotifyMessage{Title: "LAN Orangutan", Message: p.Text, Priority: priority}
}

// appriseURL reports whether a webhook is an Apprise API server's notify
// endpoint: /notify/<key> for a saved configuration, or a plain /notify with
// the services in ?urls=. Apprise API can sit behind a proxy under a sub-path,
// and is self-hosted, so it is told by its path rather than its host.
func appriseURL(u *url.URL) bool {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	n := len(parts)
	if n >= 1 && parts[n-1] == "notify" {
		return u.Query().Get("urls") != ""
	}
	return n >= 2 && parts[n-2] == "notify" && parts[n-1] != ""
}

// appriseFields adds what Apprise API reads to a payload. The usual fields
// stay, so a receiver that only looks like Apprise still gets everything.
func appriseFields(u *url.URL, p *Payload) {
	p.Body = p.Text
	p.Title = "LAN Orangutan"
	p.Type = "info"
	if p.Event == EventMissing || p.Event == EventUnexpected {
		p.Type = "warning"
	}
	q := u.Query()
	p.URLs = q.Get("urls")
	p.Tag = q.Get("tag")
}
