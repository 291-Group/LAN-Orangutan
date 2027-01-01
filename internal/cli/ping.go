package cli

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"

	"github.com/spf13/cobra"
)

var pingCount int

var pingCmd = &cobra.Command{
	Use:   "ping <ip, MAC, label or hostname>",
	Short: "Ping a device by the name you know it by",
	Long: `Ping a device in the list, named by its IP address, MAC address, label or
hostname, using the system's own ping command. An IP address that is not in the
list works too.

Exits with ping's own status, which is 0 when the device answered. Some devices
never answer a ping even when they are on, Windows computers among them.`,
	Example: `  orangutan ping NAS
  orangutan ping 192.168.1.20 --count 0    # Until you press Ctrl+C`,
	Args: cobra.ExactArgs(1),
	RunE: runPing,
}

func init() {
	pingCmd.Flags().IntVarP(&pingCount, "count", "c", 4, "How many pings to send (0 to keep going)")
}

func runPing(cmd *cobra.Command, args []string) error {
	if pingCount < 0 {
		return fmt.Errorf("--count cannot be negative")
	}
	store, err := openStore()
	if err != nil {
		return err
	}
	ip := net.ParseIP(args[0])
	if d, err := findDevice(store, args[0]); err == nil {
		if ip = net.ParseIP(d.IP); ip == nil {
			return fmt.Errorf("%s has no usable IP address", deviceTitle(d))
		}
		fmt.Printf("Pinging %s\n", printable(deviceTitle(d)))
	} else if ip == nil {
		return err
	}

	name, pingArgs := pingCommand(runtime.GOOS, ip, pingCount)
	c := exec.Command(name, pingArgs...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr

	// Ctrl+C reaches ping as well, which then prints its summary. Catching it
	// here keeps this process around until that is done.
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	err = c.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exitCode(max(exit.ExitCode(), 1))
	}
	if err != nil {
		return fmt.Errorf("could not run ping: %w", err)
	}
	return nil
}

// pingCommand is the system command that pings ip count times, or without end
// when count is 0. ip is a parsed address, so it can never be read as an option.
func pingCommand(goos string, ip net.IP, count int) (string, []string) {
	name := "ping"
	var args []string
	switch goos {
	case "windows":
		if count == 0 {
			args = append(args, "-t")
		} else {
			args = append(args, "-n", strconv.Itoa(count))
		}
	default:
		// macOS has a separate command for IPv6; Linux's takes both.
		if goos == "darwin" && ip.To4() == nil {
			name = "ping6"
		}
		if count > 0 {
			args = append(args, "-c", strconv.Itoa(count))
		}
	}
	return name, append(args, ip.String())
}
