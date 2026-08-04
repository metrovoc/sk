package cmd

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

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

func TestWaitForEnter(t *testing.T) {
	if err := waitForEnter(context.Background(), bytes.NewBufferString("\n")); err != nil {
		t.Fatalf("waitForEnter failed: %v", err)
	}
}

func TestWaitForEnterHonorsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := waitForEnter(ctx, blockingReader{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("waitForEnter error = %v, want context canceled", err)
	}
}

type blockingReader struct{}

func (blockingReader) Read([]byte) (int, error) {
	time.Sleep(time.Second)
	return 0, nil
}

func TestSelectBrowserWorkspaceReturnsOnlyCandidate(t *testing.T) {
	want := auth.Credentials{TeamName: "Acme"}
	got, err := selectBrowserWorkspace(testAccountCommand(t), []auth.Credentials{want})
	if err != nil {
		t.Fatalf("selectBrowserWorkspace failed: %v", err)
	}
	if got.TeamName != want.TeamName {
		t.Fatalf("selected %q, want %q", got.TeamName, want.TeamName)
	}
}

func TestSelectBrowserWorkspacePromptsForMultipleCandidates(t *testing.T) {
	cmd := testAccountCommand(t)
	cmd.SetIn(bytes.NewBufferString("2\n"))
	cmd.SetOut(&bytes.Buffer{})
	candidates := []auth.Credentials{{TeamName: "One"}, {TeamName: "Two"}}
	got, err := selectBrowserWorkspace(cmd, candidates)
	if err != nil {
		t.Fatalf("selectBrowserWorkspace failed: %v", err)
	}
	if got.TeamName != "Two" {
		t.Fatalf("selected %q, want Two", got.TeamName)
	}
}

func TestSelectBrowserWorkspaceRejectsInvalidSelection(t *testing.T) {
	cmd := testAccountCommand(t)
	cmd.SetIn(bytes.NewBufferString("3\n"))
	cmd.SetOut(&bytes.Buffer{})
	_, err := selectBrowserWorkspace(cmd, []auth.Credentials{{TeamName: "One"}, {TeamName: "Two"}})
	if err == nil {
		t.Fatal("expected invalid selection error")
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
