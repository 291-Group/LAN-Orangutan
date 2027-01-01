package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/291-Group/LAN-Orangutan/internal/scanner"
	"github.com/291-Group/LAN-Orangutan/internal/types"
)

var liveEvery int

var liveCmd = &cobra.Command{
	Use:   "live",
	Short: "Watch the device list update in the terminal",
	Long: `Show the device list and keep it up to date until you press Ctrl+C. Online
devices come first, and anything that comes online, goes offline or is new
while you watch is noted at the bottom.

This only shows what scans find; it does not scan. Leave "orangutan serve"
running with continuous scanning on, or run "orangutan scan" in another window.
The filters are the ones "orangutan list" takes.`,
	Args: cobra.NoArgs,
	RunE: runLive,
}

func init() {
	addListFilters(liveCmd)
	liveCmd.Flags().IntVar(&liveEvery, "every", 5, "Seconds between updates (1 to 3600)")
}

// Terminal control sequences: a separate screen, so the scrollback is left as
// it was, with the cursor hidden and long lines cut off rather than wrapped.
const (
	termEnter = "\x1b[?1049h\x1b[?25l\x1b[?7l"
	termLeave = "\x1b[?7h\x1b[?25h\x1b[?1049l"
	termHome  = "\x1b[H"
	termEOL   = "\x1b[K"
	termBelow = "\x1b[J"
)

// liveMaxEvents is how many recent changes are kept on screen.
const liveMaxEvents = 5

func runLive(cmd *cobra.Command, args []string) error {
	if err := checkListFilters(); err != nil {
		return err
	}
	if liveEvery < 1 || liveEvery > 3600 {
		return fmt.Errorf("--every must be from 1 to 3600 seconds")
	}
	if _, _, ok := terminalSize(); !ok {
		return fmt.Errorf("live needs a terminal to draw in; use \"orangutan list\" instead")
	}
	store, err := openStore()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Print(termEnter)
	defer fmt.Print(termLeave)

	var view liveView
	tick := time.NewTicker(time.Duration(liveEvery) * time.Second)
	defer tick.Stop()
	for {
		_, height, ok := terminalSize()
		if !ok {
			height = 24
		}
		devices := filterDevices(store.GetDevices())
		view.update(devices, time.Now())
		var b bytes.Buffer
		if err := view.draw(&b, devices, store.GetMostRecentScan(), time.Now(), height); err != nil {
			return err
		}
		// One write, so a slow terminal never shows half a screen.
		if _, err := os.Stdout.Write(b.Bytes()); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// liveView remembers who was online at the last update, to notice changes.
type liveView struct {
	online map[string]bool // by device, nil before the first update
	events []string
}

// liveKey identifies a device across updates: its MAC address, so one that only
// changed address is not reported as new, or its IP address without one.
func liveKey(d *types.Device) string {
	if d.MAC != "" {
		return d.MAC
	}
	return d.IP
}

func (v *liveView) update(devices []*types.Device, now time.Time) {
	// Several entries can share a MAC address, such as one machine's IPv4 and
	// IPv6 addresses. Together they are one device, online if any of them is.
	current := make(map[string]*types.Device, len(devices))
	keys := make([]string, 0, len(devices))
	for _, d := range devices {
		k := liveKey(d)
		have, ok := current[k]
		if !ok {
			keys = append(keys, k)
		}
		if !ok || (d.IsOnline() && !have.IsOnline()) {
			current[k] = d
		}
	}

	first := v.online == nil
	online := make(map[string]bool, len(keys))
	for _, k := range keys {
		d := current[k]
		online[k] = d.IsOnline()
		was, known := v.online[k]
		what := ""
		switch {
		case first || (known && was == online[k]):
			continue
		case !known:
			what = "new"
		case online[k]:
			what = "online"
		default:
			what = "offline"
		}
		v.events = append(v.events, fmt.Sprintf("%s  %-7s  %s", now.Format("15:04:05"), what, printable(deviceTitle(d))))
	}
	if n := len(v.events); n > liveMaxEvents {
		v.events = v.events[n-liveMaxEvents:]
	}
	v.online = online
}

// draw writes one full screen, height lines at most.
func (v *liveView) draw(w io.Writer, devices []*types.Device, lastScan, now time.Time, height int) error {
	sortByIP(devices)
	sort.SliceStable(devices, func(i, j int) bool { return devices[i].IsOnline() && !devices[j].IsOnline() })
	online := 0
	rows := make([][]string, 0, len(devices))
	for _, d := range devices {
		if d.IsOnline() {
			online++
		}
		name := d.Label
		if name == "" {
			name = d.DisplayHostname()
		}
		rows = append(rows, []string{deviceStatus(d), d.IP, truncate(name, 28), truncate(scanner.DeviceVendor(d), 20), d.Group, ago(d.LastSeen, now)})
	}

	scanned := "never scanned"
	if !lastScan.IsZero() {
		scanned = "scanned " + ago(lastScan, now)
	}
	lines := []string{
		fmt.Sprintf("LAN Orangutan   %s, %d online, %d offline   %s   Ctrl+C to quit", count(len(devices), "device", "devices"), online, len(devices)-online, scanned),
		"",
	}

	// What is left for devices, after the lines above, the two of table header,
	// and the changes with a blank line and a line for "more" before them.
	room := height - len(lines) - 2 - 1
	if len(v.events) > 0 {
		room -= len(v.events) + 1
	}
	hidden := 0
	if room = max(room, 1); len(rows) > room {
		hidden = len(rows) - room
		rows = rows[:room]
	}
	var table bytes.Buffer
	if len(devices) > 0 {
		if err := printTable(&table, []string{"STATUS", "IP", "NAME", "VENDOR", "GROUP", "LAST SEEN"}, rows); err != nil {
			return err
		}
		for _, l := range bytes.Split(bytes.TrimRight(table.Bytes(), "\n"), []byte("\n")) {
			lines = append(lines, string(l))
		}
	}
	if hidden > 0 {
		lines = append(lines, fmt.Sprintf("...and %d more (try --online, --group or --type)", hidden))
	}
	if len(v.events) > 0 {
		lines = append(append(lines, ""), v.events...)
	}
	lines = lines[:min(len(lines), max(height, 1))]

	io.WriteString(w, termHome)
	for i, l := range lines {
		io.WriteString(w, l+termEOL)
		// No newline after the last line: at the bottom it would scroll.
		if i < len(lines)-1 {
			io.WriteString(w, "\r\n")
		}
	}
	_, err := io.WriteString(w, termBelow)
	return err
}

// ago is how long before now t was, in the largest whole unit.
func ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case t.IsZero():
		return "never"
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}
