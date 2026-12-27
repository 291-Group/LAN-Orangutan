package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/291-Group/LAN-Orangutan/internal/network"
	"github.com/291-Group/LAN-Orangutan/internal/types"
)

var networksFormat string

var networksCmd = &cobra.Command{
	Use:   "networks",
	Short: "List detected network interfaces",
	Long: `List the networks this machine is on, after the include and exclude lists
from the config file or the Settings page. With --format json the output is
the same array as GET /api/networks.`,
	Args: cobra.NoArgs,
	RunE: runNetworks,
}

var networksNameCmd = &cobra.Command{
	Use:   "name <network> [name]",
	Short: "Give a network your own name",
	Long: `Give a network your own name, shown on its card in the web interface and in
"orangutan networks" in place of the one made up from its interface. Leave the
name out (or pass "") to go back to the automatic one. The same as the pencil
on a network card.`,
	Example: `  orangutan networks name 192.168.0.0/24 "Home Network"
  orangutan networks name 192.168.0.0/24`,
	Args: cobra.RangeArgs(1, 2),
	RunE: runNetworksName,
}

func init() {
	networksCmd.Flags().StringVar(&networksFormat, "format", "table", "Output format (table, json)")
	networksCmd.AddCommand(networksNameCmd)
}

func runNetworksName(cmd *cobra.Command, args []string) error {
	store, err := openStore()
	if err != nil {
		return err
	}
	name := ""
	if len(args) == 2 {
		name = args[1]
	}
	cidr, name, err := store.SetNetworkName(args[0], name)
	if err != nil {
		return err
	}
	if name == "" {
		fmt.Printf("%s uses its automatic name again\n", cidr)
	} else {
		fmt.Printf("%s is now called %q\n", cidr, name)
	}
	return nil
}

func runNetworks(cmd *cobra.Command, args []string) error {
	format, err := outputFormat(networksFormat, "table", "json")
	if err != nil {
		return err
	}
	networks, err := network.DetectNetworks()
	if err != nil {
		return fmt.Errorf("failed to detect networks: %w", err)
	}

	// Resolve the effective filter, honouring any UI override saved in the data
	// directory; fall back to the config values if the store cannot be opened.
	filter := network.Filter{
		Configured:     cfg.Scanning.Networks,
		Excluded:       cfg.Scanning.ExcludeNetworks,
		OnlyConfigured: cfg.Scanning.OnlyConfiguredNetworks,
	}
	store, serr := openStore()
	if serr == nil {
		filter = networkFilter(store, cfg)
	}
	networks = network.WithConfigured(networks, filter)
	if serr == nil {
		networks = store.NameNetworks(networks)
	}

	if format == "json" {
		if networks == nil {
			networks = []types.Network{}
		}
		return printJSON(networks)
	}

	if len(networks) == 0 {
		fmt.Println("No networks detected")
		return nil
	}

	fmt.Println("Detected Networks:")
	fmt.Println()

	for _, n := range networks {
		if n.Name != "" {
			fmt.Printf("  %s  (%s)\n", n.CIDR, n.Name)
		} else {
			fmt.Printf("  %s\n", n.CIDR)
		}
		fmt.Printf("    Interface: %s\n", n.Interface)
		fmt.Printf("    Type: %s\n", n.FriendlyName)
		fmt.Printf("    IP: %s\n", n.IP)
		if n.IsTailscale {
			fmt.Printf("    Tailscale: yes\n")
		}
		if n.IsWireless {
			fmt.Printf("    Wireless: yes\n")
		}
		fmt.Println()
	}

	// Show gateway and DNS
	gateway, err := network.GetDefaultGateway()
	if err == nil && gateway != "" {
		fmt.Printf("Default Gateway: %s\n", gateway)
	}

	dns := network.GetDNSServers()
	if len(dns) > 0 {
		fmt.Printf("DNS Servers: %v\n", dns)
	}

	return nil
}
