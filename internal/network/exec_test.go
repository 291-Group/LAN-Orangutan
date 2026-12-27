package network

import (
	"os/exec"
	"strings"
	"testing"
)

// Run from a background service on a Mac, the Tailscale app only acts as a
// command when this variable is set.
func TestRunCommandTellsTailscaleItIsACommand(t *testing.T) {
	if _, err := exec.LookPath("env"); err != nil {
		t.Skip("no env command")
	}
	out, err := runCommand("env")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "TAILSCALE_BE_CLI=1") {
		t.Fatal("TAILSCALE_BE_CLI is not set for commands")
	}
}
