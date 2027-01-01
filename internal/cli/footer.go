package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var footerCmd = &cobra.Command{
	Use:   "footer",
	Short: "Show or change your own line in the web interface's footer",
	Long: `Show or change your own line in the web interface's footer, for example
"Questions? Ask Sam". It is one line of plain text, up to 120 characters, and
appears above the usual footer on every page behind the login.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := openStore()
		if err != nil {
			return err
		}
		text, visible := store.Footer()
		switch {
		case text == "":
			fmt.Println("No footer text set")
		case visible:
			fmt.Println(printable(text))
		default:
			fmt.Printf("%s  (hidden)\n", printable(text))
		}
		return nil
	},
}

// footerChange builds a subcommand that changes the text, the visibility or
// both, and says done.
func footerChange(use, short, done string, args cobra.PositionalArgs, change func(args []string) (*string, *bool)) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Args: args,
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := openStore()
			if err != nil {
				return err
			}
			if err := store.SetFooter(change(args)); err != nil {
				return err
			}
			fmt.Println(done)
			return nil
		},
	}
}

func init() {
	yes, no, empty := true, false, ""
	footerCmd.AddCommand(
		footerChange("set <text>", "Set the text and show it", "Footer text saved", cobra.ExactArgs(1),
			func(args []string) (*string, *bool) { return &args[0], &yes }),
		footerChange("reset", "Remove the text", "Footer text removed", cobra.NoArgs,
			func([]string) (*string, *bool) { return &empty, &yes }),
		footerChange("hide", "Hide the text but keep it", "Footer text hidden", cobra.NoArgs,
			func([]string) (*string, *bool) { return nil, &no }),
		footerChange("show", "Show the text again", "Footer text shown", cobra.NoArgs,
			func([]string) (*string, *bool) { return nil, &yes }),
	)
	rootCmd.AddCommand(footerCmd)
}
