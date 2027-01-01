package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/291-Group/LAN-Orangutan/internal/scanner"
	"github.com/291-Group/LAN-Orangutan/internal/storage"
	"github.com/291-Group/LAN-Orangutan/internal/types"
)

var wakeCmd = &cobra.Command{
	Use:   "wake <ip, MAC, label or hostname>",
	Short: "Wake a sleeping device (Wake-on-LAN)",
	Long: `Send a Wake-on-LAN packet to a device in the list, named by its IP address,
MAC address, label or hostname.

The device must be on a network this machine is directly connected to, and must
have Wake-on-LAN turned on in its own settings. Most need a network cable; few
wake over Wi-Fi. A device never answers the packet, so this can confirm that it
was sent, not that the device woke up. With --wait it then checks for up to 2
minutes whether the device has come online, and fails if it has not.`,
	Example: `  orangutan wake 192.168.1.20
  orangutan wake NAS --wait`,
	Args: cobra.ExactArgs(1),
	RunE: runWake,
}

var wakeWait bool

const (
	wakeWaitLimit = 2 * time.Minute
	wakeCheckTime = 3 * time.Second
	wakeCheckGap  = 2 * time.Second
)

func init() {
	wakeCmd.Flags().BoolVarP(&wakeWait, "wait", "w", false, "Wait up to 2 minutes for the device to come online")
}

func runWake(cmd *cobra.Command, args []string) error {
	store, err := openStore()
	if err != nil {
		return err
	}
	d, err := findDevice(store, args[0])
	if err != nil {
		return err
	}
	title := printable(deviceTitle(d))
	check := func(ctx context.Context) bool {
		ctx, cancel := context.WithTimeout(ctx, wakeCheckTime)
		defer cancel()
		return scanner.Answering(ctx, d.IP)
	}
	already := wakeWait && check(cmd.Context())
	if err := scanner.Wake(d); err != nil {
		return err
	}
	if !wakeWait {
		fmt.Printf("Sent a wake-up packet to %s. It can take a minute to start.\n", title)
		return nil
	}
	if already {
		fmt.Printf("Sent a wake-up packet to %s. It was already answering, so there is no way to tell whether it woke up.\n", title)
		return nil
	}
	fmt.Printf("Sent a wake-up packet to %s. Waiting up to 2 minutes for it to answer...\n", title)
	ctx, cancel := context.WithTimeout(cmd.Context(), wakeWaitLimit)
	defer cancel()
	if !waitUntil(ctx, wakeCheckGap, check) {
		return fmt.Errorf("%s has not answered yet: check that Wake-on-LAN is turned on in its own settings", title)
	}
	fmt.Printf("%s is online.\n", title)
	return store.MarkSeen(d.IP)
}

// waitUntil repeats check, with a pause in between, until it says yes or ctx
// ends. It reports whether it said yes.
func waitUntil(ctx context.Context, gap time.Duration, check func(context.Context) bool) bool {
	for {
		if check(ctx) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(gap):
		}
	}
}

// deviceTitle is a device's address, with the name people know it by.
func deviceTitle(d *types.Device) string {
	name := d.Label
	if name == "" {
		name = d.DisplayHostname()
	}
	if name == "" {
		return d.IP
	}
	return fmt.Sprintf("%s (%s)", name, d.IP)
}

// findDevice finds one device by IP address, MAC address, label or hostname.
// An address wins over a name, and a label over a hostname. A name that several
// devices share is refused rather than guessed at.
func findDevice(store *storage.Storage, name string) (*types.Device, error) {
	name = strings.TrimSpace(name)
	if d := store.GetDevice(name); d != nil {
		return d, nil
	}
	mac, _ := types.ParseMAC(name)
	devices := store.GetDevices()
	for _, match := range []func(*types.Device) bool{
		func(d *types.Device) bool { return mac != "" && strings.EqualFold(d.MAC, mac) },
		func(d *types.Device) bool { return strings.EqualFold(d.Label, name) },
		func(d *types.Device) bool {
			return strings.EqualFold(d.DisplayHostname(), name) || strings.EqualFold(d.Hostname, name)
		},
	} {
		var found []*types.Device
		for _, d := range devices {
			if name != "" && match(d) {
				found = append(found, d)
			}
		}
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			sort.Slice(found, func(i, j int) bool { return found[i].IP < found[j].IP })
			ips := make([]string, len(found))
			for i, d := range found {
				ips[i] = d.IP
			}
			return nil, fmt.Errorf("%q matches %d devices (%s): use the IP address", name, len(found), strings.Join(ips, ", "))
		}
	}
	return nil, fmt.Errorf("no device called %q in the list", name)
}
