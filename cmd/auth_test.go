package cmd

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/metrovoc/sk/internal/auth"
	"github.com/metrovoc/sk/internal/browserlogin"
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

func TestLoginAccountNameUsesEnvironmentAccount(t *testing.T) {
	t.Setenv("SK_ACCOUNT", "UT BASE Alias")

	name, err := loginAccountName(testAccountCommand(t), "UT-BASE編集部")
	if err != nil {
		t.Fatalf("loginAccountName failed: %v", err)
	}
	if name != "ut-base-alias" {
		t.Fatalf("unexpected account name: %q", name)
	}
}

func TestBrowserProfileDirScopesNamedAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := browserProfileDir("UT BASE/../Other")
	if err != nil {
		t.Fatalf("browserProfileDir failed: %v", err)
	}
	want := filepath.Join(home, ".sk", "browser", "chrome", "accounts", "ut-base-other")
	if got != want {
		t.Fatalf("browserProfileDir = %q, want %q", got, want)
	}
}

func TestBrowserProfileDirKeepsLegacyDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := browserProfileDir("")
	if err != nil {
		t.Fatalf("browserProfileDir failed: %v", err)
	}
	want := filepath.Join(home, ".sk", "browser", "chrome")
	if got != want {
		t.Fatalf("browserProfileDir = %q, want %q", got, want)
	}
}

func TestBrowserProfileDirRejectsInvalidNamedAccount(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	if _, err := browserProfileDir("../"); err == nil {
		t.Fatal("expected invalid account error")
	}
}

func TestBrowserLoginCapturesAutomaticallyToNamedProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SK_ACCOUNT", "")

	cmd := testAccountCommand(t)
	cmd.Flags().String("workspace-url", "", "")
	cmd.Flags().Duration("browser-timeout", 5*time.Minute, "")
	if err := cmd.Flags().Set("account", "ut-base"); err != nil {
		t.Fatalf("set account flag failed: %v", err)
	}
	cmd.SetIn(bytes.NewBuffer(nil))
	cmd.SetOut(&bytes.Buffer{})

	if err := auth.Save("ut-base", auth.Credentials{Token: "xoxc-old", Cookie: "xoxd-old", WorkspaceURL: "https://example.slack.com/"}); err != nil {
		t.Fatal(err)
	}
	previousCapture := captureChromeCredentials
	previousAuthenticate := authenticateBrowserCredential
	t.Cleanup(func() {
		captureChromeCredentials = previousCapture
		authenticateBrowserCredential = previousAuthenticate
	})

	calls := 0
	captureChromeCredentials = func(ctx context.Context, opts browserlogin.ChromeOptions) ([]browserlogin.Credentials, error) {
		wantProfile := filepath.Join(home, ".sk", "browser", "chrome", "accounts", "ut-base")
		if opts.WorkspaceURL != "https://example.slack.com/" {
			t.Fatalf("workspace URL = %q", opts.WorkspaceURL)
		}
		if opts.ProfileDir != wantProfile {
			t.Fatalf("profile dir = %q, want %q", opts.ProfileDir, wantProfile)
		}
		candidate := browserlogin.Credentials{Token: "xoxc-1", Cookie: "xoxd-1", DBD: "dbd-1"}
		if !opts.Validate(ctx, candidate) {
			t.Fatal("valid candidate rejected")
		}
		return []browserlogin.Credentials{candidate}, nil
	}
	authenticateBrowserCredential = func(_ context.Context, creds auth.Credentials) (auth.Credentials, error) {
		calls++
		creds.TeamName = "UT-BASE編集部"
		creds.UserName = "member"
		return creds, nil
	}

	if err := browserLogin(cmd, "chrome"); err != nil {
		t.Fatalf("browserLogin failed: %v", err)
	}
	if calls != 1 {
		t.Fatalf("auth.test called %d times", calls)
	}
	saved, err := auth.Load("ut-base")
	if err != nil {
		t.Fatalf("load saved account failed: %v", err)
	}
	if saved.TeamName != "UT-BASE編集部" {
		t.Fatalf("saved team = %q", saved.TeamName)
	}
	if saved.DBD != "dbd-1" {
		t.Fatalf("saved dbd = %q, want dbd-1", saved.DBD)
	}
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

func TestReadLoginValuesFromPipe(t *testing.T) {
	for input, optional := range map[string]string{"first\nsecond": "", "first\nsecond\nthird\n": "third"} {
		stream := strings.NewReader(input)
		reader := bufio.NewReader(stream)
		for i, want := range []string{"first", "second", optional} {
			got, err := readLoginValue(stream, reader, io.Discard, "value", i < 2)
			if err != nil || got != want {
				t.Fatalf("field %d: got %q, %v", i, got, err)
			}
		}
	}
}
