package cmd

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

var Version = version()

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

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
		exitCode := 1
		var withCode interface{ ExitCode() int }
		if errors.As(err, &withCode) {
			exitCode = withCode.ExitCode()
		}
		if err.Error() != "" {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(exitCode)
	}
}

func init() {
	rootCmd.PersistentFlags().StringP("account", "a", "", "Account to use (overrides SK_ACCOUNT and current)")
	rootCmd.AddCommand(authCmd)
	rootCmd.AddCommand(apiCmd)
	rootCmd.AddCommand(downloadCmd)
}

func resolveAccount(cmd *cobra.Command) (string, error) {
	account, changed, err := flagAccount(cmd)
	if err != nil {
		return "", err
	}
	if changed {
		return account, nil
	}

	return os.Getenv("SK_ACCOUNT"), nil
}

func flagAccount(cmd *cobra.Command) (string, bool, error) {
	if cmd == nil || !cmd.Flags().Changed("account") {
		return "", false, nil
	}

	account, _ := cmd.Flags().GetString("account")
	if strings.TrimSpace(account) == "" {
		return "", true, errors.New("--account requires a value")
	}

	return account, true, nil
}
