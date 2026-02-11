package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var Version = "dev"

var rootCmd = &cobra.Command{
	Use:   "sk",
	Short: "Thin Slack API proxy CLI",
	Long: `sk — thin Slack API proxy CLI

Authenticates with browser session tokens (xoxc + xoxd).
No Slack App installation required.

  sk auth login                          Store credentials
  sk api conversations.list              List channels
  sk api conversations.history --channel C123 --limit 10
  sk download <file_url> -o ./file.pdf   Download file

Docs: https://github.com/metrovoc/sk`,
	Version:       Version,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(authCmd)
	rootCmd.AddCommand(apiCmd)
	rootCmd.AddCommand(downloadCmd)
}
