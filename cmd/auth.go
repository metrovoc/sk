package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/metrovoc/sk/internal/api"
	"github.com/metrovoc/sk/internal/auth"
	"github.com/metrovoc/sk/internal/browserlogin"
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

Recommended:
  sk auth login --browser chrome

This opens Slack in a Chrome profile managed by sk and captures credentials
automatically after you sign in. To enter credentials manually:

How to get your tokens:
  1. Open Slack in browser → DevTools (F12)
  2. Network tab → find any API request → copy token value (xoxc-...)
  3. Application tab → Cookies → copy "d" value (xoxd-...)

Credentials are stored in ~/.sk/accounts/*.json (mode 0600).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		browser, err := cmd.Flags().GetString("browser")
		if err != nil {
			return err
		}
		if cmd.Flags().Changed("workspace-url") && browser == "" {
			return errors.New("--workspace-url requires --browser chrome")
		}
		if browser != "" {
			return browserLogin(cmd, browser)
		}

		out := cmd.OutOrStdout()
		fmt.Fprintln(out, "To authenticate, open Slack in your browser and get:")
		fmt.Fprintln(out, "1) xoxc token from Local Storage -> key: token")
		fmt.Fprintln(out, "2) xoxd cookie from Application -> Cookies -> d")
		fmt.Fprintln(out, "3) dbd cookie from Application -> Cookies -> dbd (optional, required by newer sessions)")
		fmt.Fprintln(out, "Paste the values below.")

		input := cmd.InOrStdin()
		reader := bufio.NewReader(input)
		prompt := func(label string, required bool) (string, error) {
			return readLoginValue(input, reader, out, label, required)
		}
		token, err := prompt("xoxc token", true)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(token, "xoxc-") {
			return errors.New("token must start with xoxc-")
		}

		cookie, err := prompt("xoxd cookie", true)
		if err != nil {
			return err
		}
		cookie = strings.TrimPrefix(cookie, "d=")
		if !strings.HasPrefix(cookie, "xoxd-") {
			return errors.New("cookie must start with xoxd-")
		}

		dbd, err := prompt("dbd cookie (optional)", false)
		if err != nil {
			return err
		}
		dbd = strings.TrimPrefix(dbd, "dbd=")

		return authenticateAndSave(cmd, auth.Credentials{Token: token, Cookie: cookie, DBD: dbd})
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
			return sessionError(err, account)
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
	authLoginCmd.Flags().String("browser", "", "capture credentials from a browser session (supported: chrome)")
	authLoginCmd.Flags().String("workspace-url", "", "Slack workspace URL to open for browser sign-in")
	authLoginCmd.Flags().Duration("browser-timeout", 5*time.Minute, "maximum time to wait for browser login")
	authCmd.AddCommand(authLoginCmd)
	authCmd.AddCommand(authListCmd)
	authCmd.AddCommand(authSwitchCmd)
	authCmd.AddCommand(authStatusCmd)
	authCmd.AddCommand(authLogoutCmd)
}

var captureChromeCredentials = browserlogin.Chrome
var authenticateBrowserCredential = authenticateWithContext

func browserLogin(cmd *cobra.Command, browser string) error {
	if !strings.EqualFold(browser, "chrome") {
		return fmt.Errorf("unsupported browser %q; supported browser: chrome", browser)
	}
	timeout, err := cmd.Flags().GetDuration("browser-timeout")
	if err != nil {
		return err
	}
	if timeout <= 0 {
		return errors.New("--browser-timeout must be greater than zero")
	}

	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Opening Slack in Chrome. After signing in, open your workspace in the original Slack tab.")
	account, err := resolveAccount(cmd)
	if err != nil {
		return err
	}
	profileDir, err := browserProfileDir(account)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Waiting for Slack to finish signing in and capture the workspace automatically...")
	workspaceURL, err := cmd.Flags().GetString("workspace-url")
	if err != nil {
		return err
	}
	if workspaceURL == "" && account != "" {
		if saved, err := auth.Load(account); err == nil {
			workspaceURL = saved.WorkspaceURL
		}
	}
	var candidates []auth.Credentials
	_, err = captureChromeCredentials(cmd.Context(), browserlogin.ChromeOptions{
		ProfileDir:   profileDir,
		WorkspaceURL: workspaceURL,
		Timeout:      timeout,
		Validate: func(ctx context.Context, candidate browserlogin.Credentials) bool {
			creds, err := authenticateBrowserCredential(ctx, auth.Credentials{
				Token:  candidate.Token,
				Cookie: candidate.Cookie,
				DBD:    candidate.DBD,
			})
			if err != nil {
				return false
			}
			candidates = append(candidates, creds)
			return true
		},
	})
	if err != nil {
		return err
	}

	if len(candidates) == 0 {
		return errors.New("Slack credentials were detected but none passed auth.test")
	}

	selected, err := selectBrowserWorkspace(cmd, candidates)
	if err != nil {
		return err
	}
	return saveAuthenticated(cmd, selected)
}

func browserProfileDir(account string) (string, error) {
	profileDir, err := browserlogin.DefaultChromeProfileDir()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(account) == "" {
		return profileDir, nil
	}
	account = auth.Slugify(account)
	if account == "" {
		return "", errors.New("account name is required")
	}
	return filepath.Join(profileDir, "accounts", account), nil
}

func authenticateAndSave(cmd *cobra.Command, creds auth.Credentials) error {
	authenticated, err := authenticate(cmd, creds)
	if err != nil {
		return err
	}
	return saveAuthenticated(cmd, authenticated)
}

func authenticate(cmd *cobra.Command, creds auth.Credentials) (auth.Credentials, error) {
	return authenticateWithContext(cmd.Context(), creds)
}

func authenticateWithContext(ctx context.Context, creds auth.Credentials) (auth.Credentials, error) {
	client := api.NewClient(creds)
	resp, err := client.Call(ctx, "auth.test", nil, api.CallOptions{Paginate: false})
	if err != nil {
		return auth.Credentials{}, err
	}
	creds.WorkspaceURL = stringValue(resp["url"])
	creds.TeamName = stringValue(resp["team"])
	creds.TeamID = stringValue(resp["team_id"])
	creds.UserName = stringValue(resp["user"])
	creds.UserID = stringValue(resp["user_id"])
	return creds, nil
}

func saveAuthenticated(cmd *cobra.Command, creds auth.Credentials) error {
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
	fmt.Fprintf(cmd.OutOrStdout(), "Logged in as %s on %s (account: %s).\n", fallbackString(creds.UserName, "unknown user"), fallbackString(creds.TeamName, "unknown team"), name)
	return nil
}

func selectBrowserWorkspace(cmd *cobra.Command, candidates []auth.Credentials) (auth.Credentials, error) {
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Slack workspaces detected:")
	for index, candidate := range candidates {
		fmt.Fprintf(out, "  %d. %s (%s)\n", index+1, fallbackString(candidate.TeamName, candidate.TeamID), fallbackString(candidate.UserName, candidate.UserID))
	}
	fmt.Fprint(out, "Select workspace: ")
	reader := bufio.NewReader(cmd.InOrStdin())
	value, err := reader.ReadString('\n')
	if err != nil {
		return auth.Credentials{}, err
	}
	selection, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || selection < 1 || selection > len(candidates) {
		return auth.Credentials{}, fmt.Errorf("workspace selection must be between 1 and %d", len(candidates))
	}
	return candidates[selection-1], nil
}

func readLoginValue(input io.Reader, reader *bufio.Reader, out io.Writer, label string, required bool) (string, error) {
	fmt.Fprintf(out, "%s: ", label)
	var text string
	var err error
	if file, ok := input.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		var data []byte
		data, err = term.ReadPassword(int(file.Fd()))
		fmt.Fprintln(out)
		text = string(data)
	} else {
		text, err = reader.ReadString('\n')
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	text = strings.TrimSpace(text)
	if required && text == "" {
		return "", fmt.Errorf("%s is required", label)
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
	account, err := resolveAccount(cmd)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(account) != "" {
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

func sessionError(err error, account string) error {
	if !errors.Is(err, api.ErrSessionRejected) {
		return err
	}
	if account == "" {
		account, _ = auth.Current()
	}
	command := "sk"
	if name := auth.Slugify(account); name != "" {
		command += " -a " + name
	}
	return fmt.Errorf("%w. Sign in again with %s auth login --browser chrome", err, command)
}
