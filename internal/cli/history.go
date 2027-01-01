package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
)

var historyFormat string

var historyCmd = &cobra.Command{
	Use:   "history <device>",
	Short: "Show when a device came online and went offline",
	Long: `Show when a device came online and went offline, newest first. The device can
be given by IP address, MAC address, label or hostname.

The history comes from scans, so times are as close as the time between them,
and a device counts as offline after an hour without being seen. It is kept for
30 days unless you change it with "orangutan settings set history_days".`,
	Example: `  orangutan history 192.168.1.20
  orangutan history "Living Room TV"
  orangutan settings set history_days 90    # 0 turns it off`,
	Args: cobra.ExactArgs(1),
	RunE: runHistory,
}

func init() {
	historyCmd.Flags().StringVar(&historyFormat, "format", "table", "Output format (table, json)")
	rootCmd.AddCommand(historyCmd)
}

func runHistory(cmd *cobra.Command, args []string) error {
	format, err := outputFormat(historyFormat, "table", "json")
	if err != nil {
		return err
	}
	store, err := openStore()
	if err != nil {
		return err
	}
	d, err := findDevice(store, args[0])
	if err != nil {
		return err
	}
	events := d.History()
	if format == "json" {
		return printJSON(map[string]any{"ip": d.IP, "online": d.IsOnline(), "days": store.HistoryDays(), "events": events})
	}
	fmt.Println(printable(deviceTitle(d)))
	if store.HistoryDays() == 0 {
		fmt.Println(`History is off. Turn it on with "orangutan settings set history_days 30".`)
		return nil
	}
	if len(events) == 0 {
		fmt.Println("No history yet. It starts with the next scan that finds the device.")
		return nil
	}
	now := time.Now()
	rows := make([][]string, 0, len(events))
	for _, e := range events {
		what, until := "offline", e.Until
		if e.Online {
			what = "online"
		}
		length := ""
		if until.IsZero() {
			until, length = now, " so far"
		}
		rows = append(rows, []string{what, formatTime(e.Time), spell(until.Sub(e.Time)) + length})
	}
	return printTable(os.Stdout, []string{"STATUS", "SINCE", "FOR"}, rows)
}

// spell writes a length of time in its two largest units: "2d 3h", "45m".
func spell(d time.Duration) string {
	m := int(d.Minutes())
	days, hours, mins := m/1440, m/60%24, m%60
	switch {
	case days > 0 && hours > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case days > 0:
		return fmt.Sprintf("%dd", days)
	case hours > 0 && mins > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dh", hours)
	case mins > 0:
		return fmt.Sprintf("%dm", mins)
	}
	return "under 1m"
}
