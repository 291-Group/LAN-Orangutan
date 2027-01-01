package notify

import (
	"strings"
	"testing"

	"github.com/291-Group/LAN-Orangutan/internal/i18n"
	"github.com/291-Group/LAN-Orangutan/internal/types"
)

// Every message exists in every language, differs from English and keeps the
// values it is about, while everything but the sentence stays the same.
func TestMessagesInEveryLanguage(t *testing.T) {
	d := types.Device{IP: "10.0.0.9", MAC: "AA:BB:CC:00:00:01", Label: "Study {time}", LastSeen: t0}
	for _, l := range i18n.Languages {
		for _, ev := range []string{EventNew, EventUnexpected, EventMissing, EventMoved, EventTest} {
			c := Change{Event: ev, Device: d, PreviousIP: "10.0.0.4", Time: t0}
			en, p := NewPayload("en", c), NewPayload(l.ID, c)
			if l.ID != "en" && p.Text == en.Text {
				t.Errorf("%s %s is still English: %q", l.ID, ev, p.Text)
			}
			if p.Content != p.Text || strings.Contains(p.Text, "{name}") || strings.Contains(p.Text, "notify.") {
				t.Errorf("%s %s: bad text %q", l.ID, ev, p.Text)
			}
			want := []string{"Study {time}", "10.0.0.9"}
			switch ev {
			case EventMissing:
				want = append(want, t0.Local().Format("2006-01-02 15:04"))
			case EventMoved:
				want = append(want, "10.0.0.4")
			case EventTest:
				want = []string{"LAN Orangutan"}
			}
			for _, w := range want {
				if !strings.Contains(p.Text, w) {
					t.Errorf("%s %s lost %q: %q", l.ID, ev, w, p.Text)
				}
			}
			if got := strings.Contains(p.Text, "\u2068"); got != (l.Dir == "rtl" && ev != EventTest) {
				t.Errorf("%s %s: isolate marks = %v in %q", l.ID, ev, got, p.Text)
			}
			p.Text, p.Content = en.Text, en.Content
			if p != en {
				t.Errorf("%s %s: more than the sentence changed", l.ID, ev)
			}
		}
	}
	if got := Message("xx", Change{Event: EventNew, Device: types.Device{IP: "10.0.0.7"}}); got != "New device on the network: 10.0.0.7" {
		t.Errorf("unknown language = %q, want English", got)
	}
}
