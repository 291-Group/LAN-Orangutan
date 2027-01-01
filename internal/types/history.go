package types

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
)

// OfflineAfter is how long a device goes unseen before it counts as offline.
const OfflineAfter = time.Hour

// MaxOnlineHistory bounds how many online periods a device keeps, so one that
// comes and goes all day cannot grow the device list without limit. Together
// with the number of days kept, it is far more than a home device reaches.
const MaxOnlineHistory = 500

// OnlineSpan is one period a device was online: from when a scan first found
// it until the last time one did. Times are to the second.
type OnlineSpan struct {
	From, To time.Time
}

// OnlineHistory lists the periods a device was online before the current one,
// oldest first. It is stored as one short string of Unix times
// ("1798394400-1798398000,..."), a fifth of the size of a list of objects,
// because the device list is rewritten after every scan.
type OnlineHistory []OnlineSpan

// MarshalJSON writes the compact form.
func (h OnlineHistory) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	for i, s := range h {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(s.From.Unix(), 10))
		b.WriteByte('-')
		b.WriteString(strconv.FormatInt(s.To.Unix(), 10))
	}
	return json.Marshal(b.String())
}

// UnmarshalJSON reads the compact form. Anything malformed is skipped rather
// than refused: a damaged history must never stop the device list loading.
func (h *OnlineHistory) UnmarshalJSON(data []byte) error {
	*h = nil
	var s string
	if json.Unmarshal(data, &s) != nil {
		return nil
	}
	var out OnlineHistory
	for part := range strings.SplitSeq(s, ",") {
		a, b, _ := strings.Cut(part, "-")
		from, err1 := strconv.ParseInt(a, 10, 64)
		to, err2 := strconv.ParseInt(b, 10, 64)
		if err1 != nil || err2 != nil || from <= 0 || to < from || to > 1<<40 {
			continue
		}
		out = append(out, OnlineSpan{time.Unix(from, 0), time.Unix(to, 0)})
	}
	*h = out.tidy()
	return nil
}

// tidy sorts the periods, joins any that overlap and keeps the newest
// MaxOnlineHistory.
func (h OnlineHistory) tidy() OnlineHistory {
	if len(h) == 0 {
		return nil
	}
	list := slices.Clone(h)
	slices.SortStableFunc(list, func(a, b OnlineSpan) int { return a.From.Compare(b.From) })
	out := list[:1]
	for _, s := range list[1:] {
		last := &out[len(out)-1]
		// A minute of slack, since times are kept to the second.
		if s.From.Sub(last.To) < OfflineAfter-time.Minute {
			if s.To.After(last.To) {
				last.To = s.To
			}
			continue
		}
		out = append(out, s)
	}
	if n := len(out) - MaxOnlineHistory; n > 0 {
		out = out[n:]
	}
	return out
}

// Add returns the history with more periods in it, in order. The receiver is
// not changed: copies of a device share its history.
func (h OnlineHistory) Add(spans ...OnlineSpan) OnlineHistory {
	return append(slices.Clone(h), spans...).tidy()
}

// Since returns the periods that ended after t. The receiver is not changed.
func (h OnlineHistory) Since(t time.Time) OnlineHistory {
	i := 0
	for i < len(h) && !h[i].To.After(t) {
		i++
	}
	if i == len(h) {
		return nil
	}
	return h[i:]
}

// HistoryEvent is one line of a device's history: it came online or went
// offline at Time and stayed that way until Until, which is zero for the state
// it is in now.
type HistoryEvent struct {
	Online bool      `json:"online"`
	Time   time.Time `json:"time"`
	Until  time.Time `json:"until,omitzero"`
}

// History returns when the device came online and went offline, newest first.
// The time it went offline is the last time it was seen.
func (d *Device) History() []HistoryEvent {
	events := []HistoryEvent{}
	if d.OnlineSince.IsZero() {
		return events
	}
	spans := append(slices.Clone(d.OnlineHistory), OnlineSpan{d.OnlineSince, d.LastSeen})
	for i, s := range spans {
		last := i == len(spans)-1
		if last && d.IsOnline() {
			events = append(events, HistoryEvent{Online: true, Time: s.From})
			break
		}
		off := HistoryEvent{Time: s.To}
		if !last {
			off.Until = spans[i+1].From
		}
		events = append(events, HistoryEvent{Online: true, Time: s.From, Until: s.To}, off)
	}
	slices.Reverse(events)
	return events
}
