package cmd

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

// Version can be set at build time with -ldflags. Tagged module builds fall
// back to the version recorded in Go build information.
var Version = "dev"

func version() string {
	if Version != "" && Version != "dev" {
		return Version
	}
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

  sk auth login --browser chrome         Sign in through Chrome
  sk auth login                          Enter credentials manually
  sk api conversations.list              List channels
  sk api conversations.history --channel C123 --limit 10
  sk download <file_url> -o ./file.pdf   Download file

Docs: https://github.com/metrovoc/sk`,
	Version:       version(),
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
