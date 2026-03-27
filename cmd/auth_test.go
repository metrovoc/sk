package cmd

import (
	"testing"

	"github.com/metrovoc/sk/internal/auth"
)

func TestLoginAccountNameUsesExplicitAccountFlag(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	if err := auth.Save("personal", auth.Credentials{Token: "xoxc-1", Cookie: "xoxd-1"}); err != nil {
		t.Fatalf("save existing account failed: %v", err)
	}

	cmd := testAccountCommand(t)
	if err := cmd.Flags().Set("account", "personal"); err != nil {
		t.Fatalf("set flag failed: %v", err)
	}

	name, err := loginAccountName(cmd, "Acme Corp")
	if err != nil {
		t.Fatalf("loginAccountName failed: %v", err)
	}
	if name != "personal" {
		t.Fatalf("unexpected account name: %q", name)
	}
}

func TestLoginAccountNameUsesWorkspaceSlugWithoutDedup(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	if err := auth.Save("acme-corp", auth.Credentials{Token: "xoxc-1", Cookie: "xoxd-1"}); err != nil {
		t.Fatalf("save existing account failed: %v", err)
	}

	name, err := loginAccountName(testAccountCommand(t), "Acme Corp")
	if err != nil {
		t.Fatalf("loginAccountName failed: %v", err)
	}
	if name != "acme-corp" {
		t.Fatalf("unexpected account name: %q", name)
	}
}

func TestLoginAccountNameDefaultsWhenTeamMissing(t *testing.T) {
	name, err := loginAccountName(testAccountCommand(t), "")
	if err != nil {
		t.Fatalf("loginAccountName failed: %v", err)
	}
	if name != "default" {
		t.Fatalf("unexpected account name: %q", name)
	}
}
