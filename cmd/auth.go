package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/metrovoc/sk/internal/api"
	"github.com/metrovoc/sk/internal/auth"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Manage authentication",
}

var authLoginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in and store credentials",
	Long: `Store Slack browser session credentials.

How to get your tokens:
  1. Open Slack in browser → DevTools (F12)
  2. Network tab → find any API request → copy token value (xoxc-...)
  3. Application tab → Cookies → copy "d" value (xoxd-...)

Credentials are stored in ~/.sk/accounts/*.json (mode 0600).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()
		fmt.Fprintln(out, "To authenticate, open Slack in your browser and get:")
		fmt.Fprintln(out, "1) xoxc token from Local Storage -> key: token")
		fmt.Fprintln(out, "2) xoxd cookie from Application -> Cookies -> d")
		fmt.Fprintln(out, "Paste the values below.")

		token, err := prompt("xoxc token")
		if err != nil {
			return err
		}
		if !strings.HasPrefix(token, "xoxc-") {
			return errors.New("token must start with xoxc-")
		}

		cookie, err := prompt("xoxd cookie")
		if err != nil {
			return err
		}
		cookie = strings.TrimPrefix(cookie, "d=")
		if !strings.HasPrefix(cookie, "xoxd-") {
			return errors.New("cookie must start with xoxd-")
		}

		creds := auth.Credentials{Token: token, Cookie: cookie}
		client := api.NewClient(creds)
		resp, err := client.Call(cmd.Context(), "auth.test", nil, api.CallOptions{Paginate: false})
		if err != nil {
			return err
		}

		creds.TeamName = stringValue(resp["team"])
		creds.TeamID = stringValue(resp["team_id"])
		creds.UserName = stringValue(resp["user"])
		creds.UserID = stringValue(resp["user_id"])

		name, err := loginAccountName(cmd, creds.TeamName)
		if err != nil {
			return err
		}

		if err := auth.Save(name, creds); err != nil {
			return err
		}
		if err := auth.SetCurrent(name); err != nil {
			return err
		}

		fmt.Fprintf(out, "Logged in as %s on %s (account: %s).\n", fallbackString(creds.UserName, "unknown user"), fallbackString(creds.TeamName, "unknown team"), name)
		return nil
	},
}

var authListCmd = &cobra.Command{
	Use:   "list",
	Short: "List stored accounts",
	RunE: func(cmd *cobra.Command, args []string) error {
		names, err := auth.List()
		if err != nil {
			return err
		}

		current, err := auth.Current()
		if err != nil {
			return err
		}

		out := cmd.OutOrStdout()
		if len(names) == 0 {
			fmt.Fprintln(out, "No accounts found.")
			return nil
		}

		for _, name := range names {
			marker := " "
			if name == current {
				marker = "*"
			}

			creds, err := auth.Load(name)
			if err != nil {
				return err
			}

			summary := accountSummary(creds)
			if summary == "" {
				fmt.Fprintf(out, "%s %s\n", marker, name)
				continue
			}

			fmt.Fprintf(out, "%s %s (%s)\n", marker, name, summary)
		}

		return nil
	},
}

var authSwitchCmd = &cobra.Command{
	Use:   "switch <name>",
	Short: "Switch the current account",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if _, err := auth.Load(args[0]); err != nil {
			return err
		}

		if err := auth.SetCurrent(args[0]); err != nil {
			return err
		}

		name := auth.Slugify(args[0])
		fmt.Fprintf(cmd.OutOrStdout(), "Switched to %s.\n", name)
		return nil
	},
}

var authStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check authentication status",
	RunE: func(cmd *cobra.Command, args []string) error {
		account, err := resolveAccount(cmd)
		if err != nil {
			return err
		}
		creds, err := auth.Load(account)
		if err != nil {
			return err
		}

		if strings.TrimSpace(account) == "" {
			account, err = auth.Current()
			if err != nil {
				return err
			}
		} else {
			account = auth.Slugify(account)
		}

		client := api.NewClient(creds)
		resp, err := client.Call(cmd.Context(), "auth.test", nil, api.CallOptions{Paginate: false})
		if err != nil {
			return err
		}

		user := fallbackString(stringValue(resp["user"]), creds.UserName)
		team := fallbackString(stringValue(resp["team"]), creds.TeamName)

		out := cmd.OutOrStdout()
		if user == "" && team == "" {
			fmt.Fprintf(out, "Authenticated (account: %s).\n", account)
			return nil
		}

		if user != "" && team != "" {
			fmt.Fprintf(out, "Authenticated as %s on %s (account: %s).\n", user, team, account)
			return nil
		}

		if user != "" {
			fmt.Fprintf(out, "Authenticated as %s (account: %s).\n", user, account)
			return nil
		}

		fmt.Fprintf(out, "Authenticated on %s (account: %s).\n", team, account)
		return nil
	},
}

var authLogoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Delete stored credentials",
	RunE: func(cmd *cobra.Command, args []string) error {
		account, err := resolveAccount(cmd)
		if err != nil {
			return err
		}
		if strings.TrimSpace(account) == "" {
			account, err = auth.Current()
			if err != nil {
				return err
			}
		}
		account = auth.Slugify(account)
		if account == "" {
			return errors.New("no account selected; use --account, SK_ACCOUNT, or sk auth switch")
		}

		current, err := auth.Current()
		if err != nil {
			return err
		}

		if err := auth.Delete(account); err != nil {
			return err
		}

		if current == account {
			if err := auth.SetCurrent(""); err != nil {
				return err
			}
		}

		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "Logged out of %s.\n", account)
		return nil
	},
}

func init() {
	authCmd.AddCommand(authLoginCmd)
	authCmd.AddCommand(authListCmd)
	authCmd.AddCommand(authSwitchCmd)
	authCmd.AddCommand(authStatusCmd)
	authCmd.AddCommand(authLogoutCmd)
}

func prompt(label string) (string, error) {
	fmt.Fprintf(os.Stdout, "%s: ", label)
	if term.IsTerminal(int(os.Stdin.Fd())) {
		input, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stdout)
		if err != nil {
			return "", err
		}
		text := strings.TrimSpace(string(input))
		if text == "" {
			return "", errors.New("value is required")
		}
		return text, nil
	}

	reader := bufio.NewReader(os.Stdin)
	text, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("value is required")
	}
	return text, nil
}

func stringValue(v any) string {
	if v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func loginAccountName(cmd *cobra.Command, team string) (string, error) {
	if account, changed, err := flagAccount(cmd); err != nil {
		return "", err
	} else if changed {
		name := auth.Slugify(account)
		if name == "" {
			return "", errors.New("account name is required")
		}
		return name, nil
	}

	if strings.TrimSpace(team) != "" {
		name := auth.Slugify(team)
		if name == "" {
			return "default", nil
		}
		return name, nil
	}

	return "default", nil
}

func accountSummary(creds auth.Credentials) string {
	if creds.UserName != "" && creds.TeamName != "" {
		return fmt.Sprintf("%s on %s", creds.UserName, creds.TeamName)
	}
	if creds.UserName != "" {
		return creds.UserName
	}
	if creds.TeamName != "" {
		return "on " + creds.TeamName
	}
	return ""
}

func fallbackString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
