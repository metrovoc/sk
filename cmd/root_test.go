package cmd

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestResolveAccountUsesExplicitFlag(t *testing.T) {
	cmd := testAccountCommand(t)
	if err := cmd.Flags().Set("account", "acme-corp"); err != nil {
		t.Fatalf("set flag failed: %v", err)
	}

	account, err := resolveAccount(cmd)
	if err != nil {
		t.Fatalf("resolveAccount failed: %v", err)
	}
	if account != "acme-corp" {
		t.Fatalf("unexpected account: %q", account)
	}
}

func TestResolveAccountFallsBackToEnv(t *testing.T) {
	t.Setenv("SK_ACCOUNT", "personal")
	cmd := testAccountCommand(t)

	account, err := resolveAccount(cmd)
	if err != nil {
		t.Fatalf("resolveAccount failed: %v", err)
	}
	if account != "personal" {
		t.Fatalf("unexpected account: %q", account)
	}
}

func TestResolveAccountRejectsBlankExplicitValue(t *testing.T) {
	cmd := testAccountCommand(t)
	if err := cmd.Flags().Set("account", ""); err != nil {
		t.Fatalf("set flag failed: %v", err)
	}

	_, err := resolveAccount(cmd)
	if err == nil || !strings.Contains(err.Error(), "--account requires a value") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func testAccountCommand(t *testing.T) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().StringP("account", "a", "", "")
	return cmd
}
