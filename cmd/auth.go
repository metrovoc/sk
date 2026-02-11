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

Credentials are stored in ~/.sk/credentials.json (mode 0600).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Fprintln(os.Stdout, "To authenticate, open Slack in your browser and get:")
		fmt.Fprintln(os.Stdout, "1) xoxc token from Local Storage -> key: token")
		fmt.Fprintln(os.Stdout, "2) xoxd cookie from Application -> Cookies -> d")
		fmt.Fprintln(os.Stdout, "Paste the values below.")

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
		if err := auth.Save(creds); err != nil {
			return err
		}

		fmt.Fprintln(os.Stdout, "Credentials saved.")
		return nil
	},
}

var authStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check authentication status",
	RunE: func(cmd *cobra.Command, args []string) error {
		creds, err := auth.Load()
		if err != nil {
			return err
		}

		client := api.NewClient(creds)
		resp, err := client.Call(cmd.Context(), "auth.test", nil, api.CallOptions{Paginate: false})
		if err != nil {
			return err
		}

		user := stringValue(resp["user"])
		team := stringValue(resp["team"])
		if user == "" && team == "" {
			fmt.Fprintln(os.Stdout, "Authenticated.")
			return nil
		}

		if user != "" && team != "" {
			fmt.Fprintf(os.Stdout, "Authenticated as %s on %s.\n", user, team)
			return nil
		}

		if user != "" {
			fmt.Fprintf(os.Stdout, "Authenticated as %s.\n", user)
			return nil
		}

		fmt.Fprintf(os.Stdout, "Authenticated on %s.\n", team)
		return nil
	},
}

var authLogoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Delete stored credentials",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := auth.Delete(); err != nil {
			return err
		}
		fmt.Fprintln(os.Stdout, "Credentials deleted.")
		return nil
	},
}

func init() {
	authCmd.AddCommand(authLoginCmd)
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
