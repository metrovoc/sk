package browserlogin

import (
	"context"
	"encoding/base64"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
)

func TestIsSlackCredentialURL(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://slack.com/api/auth.test", true},
		{"https://edgeapi.slack.com/api/client.boot", true},
		{"https://edgeapi.slack.com/cache/T1/client.boot", true},
		{"wss://wss-primary.slack.com/?token=xoxc-123", true},
		{"https://app.slack.com/client/T1/C1", false},
		{"https://example.com/api/auth.test", false},
		{"https://slack.com.example.com/api/auth.test", false},
		{"http://slack.com/api/auth.test", false},
	}
	for _, test := range tests {
		if got := isSlackCredentialURL(test.url); got != test.want {
			t.Errorf("isSlackCredentialURL(%q) = %v, want %v", test.url, got, test.want)
		}
	}
}

func TestTokenFromRequest(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		postData string
		headers  network.Headers
		want     string
	}{
		{
			name:     "form body",
			postData: "token=xoxc-123-456&channel=C1",
			want:     "xoxc-123-456",
		},
		{
			name:     "encoded body",
			postData: "token=xoxc-123%2D456",
			want:     "xoxc-123-456",
		},
		{
			name: "query",
			url:  "https://slack.com/api/auth.test?token=xoxc-789-012",
			want: "xoxc-789-012",
		},
		{
			name:    "authorization header",
			headers: network.Headers{"Authorization": "Bearer xoxc-345-678"},
			want:    "xoxc-345-678",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := tokenFromRequest(test.url, test.postData, test.headers); got != test.want {
				t.Fatalf("tokenFromRequest() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestPostDataFromEntries(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("token=xoxc-123-456"))
	got := postDataFromEntries([]*network.PostDataEntry{{Bytes: encoded}})
	if got != "token=xoxc-123-456" {
		t.Fatalf("postDataFromEntries = %q", got)
	}
}

func TestAvailableDebuggingPortIsNonZero(t *testing.T) {
	port, err := availableDebuggingPort()
	if err != nil {
		t.Fatalf("availableDebuggingPort failed: %v", err)
	}
	if port <= 0 {
		t.Fatalf("availableDebuggingPort = %d", port)
	}
}

func TestTokenCaptureStopAndWaitDrainsPendingFallback(t *testing.T) {
	capture := newTokenCapture()
	capture.add("xoxc-workspace-1")
	if !capture.beginFallback() {
		t.Fatal("beginFallback returned false")
	}

	if err := capture.waitUntilQuiet(context.Background(), time.Millisecond); err != nil {
		t.Fatalf("waitUntilQuiet failed: %v", err)
	}

	type stopResult struct {
		tokens []string
		err    error
	}
	result := make(chan stopResult, 1)
	go func() {
		tokens, err := capture.stopAndWait(context.Background())
		result <- stopResult{tokens: tokens, err: err}
	}()

	select {
	case got := <-result:
		t.Fatalf("stopAndWait returned while fallback was pending: %#v", got)
	case <-time.After(25 * time.Millisecond):
	}

	capture.finishFallback("xoxc-workspace-2", nil)
	var got stopResult
	select {
	case got = <-result:
	case <-time.After(time.Second):
		t.Fatal("stopAndWait did not finish after fallback settled")
	}
	if got.err != nil {
		t.Fatalf("stopAndWait failed: %v", got.err)
	}
	want := []string{"xoxc-workspace-1", "xoxc-workspace-2"}
	if !reflect.DeepEqual(got.tokens, want) {
		t.Fatalf("captured tokens = %#v, want %#v", got.tokens, want)
	}
}

func TestTokenCaptureWaitUntilQuietHonorsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := newTokenCapture().waitUntilQuiet(ctx, time.Millisecond)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("waitUntilQuiet error = %v, want context canceled", err)
	}
}

func TestTokenCaptureWaitUntilQuietResetsForNewToken(t *testing.T) {
	capture := newTokenCapture()
	capture.add("xoxc-workspace-1")

	result := make(chan error, 1)
	go func() {
		result <- capture.waitUntilQuiet(context.Background(), 100*time.Millisecond)
	}()

	time.Sleep(60 * time.Millisecond)
	capture.add("xoxc-workspace-2")
	select {
	case err := <-result:
		t.Fatalf("waitUntilQuiet returned before the reset quiet period: %v", err)
	case <-time.After(60 * time.Millisecond):
	}

	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("waitUntilQuiet failed: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("waitUntilQuiet did not finish after the reset quiet period")
	}
}

func TestTokenCaptureDoesNotDropAfterBurst(t *testing.T) {
	capture := newTokenCapture()
	for range 128 {
		capture.add(tokenFromRequest("https://slack.com/api/test", "channel=C1", nil))
	}
	capture.add("xoxc-2")
	capture.add("xoxc-1")
	capture.add("xoxc-2")

	got, err := capture.stopAndWait(context.Background())
	if err != nil {
		t.Fatalf("stopAndWait failed: %v", err)
	}
	want := []string{"xoxc-1", "xoxc-2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("captured tokens = %#v, want %#v", got, want)
	}
}

func TestTokenCaptureKeepsDelayedWorkspace(t *testing.T) {
	capture := newTokenCapture()
	capture.add("xoxc-workspace-1")
	capture.add("xoxc-workspace-2")

	got, err := capture.stopAndWait(context.Background())
	if err != nil {
		t.Fatalf("stopAndWait failed: %v", err)
	}
	want := []string{"xoxc-workspace-1", "xoxc-workspace-2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("captured tokens = %#v, want %#v", got, want)
	}
}

func TestTokenCaptureIgnoresRejectedTokens(t *testing.T) {
	capture := newTokenCapture()
	capture.add("xoxc-stale")
	if _, err := capture.stopAndWait(context.Background()); err != nil {
		t.Fatalf("stopAndWait failed: %v", err)
	}

	capture.reject([]string{"xoxc-stale"})
	capture.add("xoxc-stale")
	capture.add("xoxc-fresh")

	got, err := capture.stopAndWait(context.Background())
	if err != nil {
		t.Fatalf("stopAndWait failed: %v", err)
	}
	want := []string{"xoxc-fresh"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("captured tokens = %#v, want %#v", got, want)
	}
}

func TestTokenCaptureContinuesAcceptingAfterStopAndWait(t *testing.T) {
	capture := newTokenCapture()
	capture.add("xoxc-stale")
	if _, err := capture.stopAndWait(context.Background()); err != nil {
		t.Fatalf("stopAndWait failed: %v", err)
	}

	// Simulate fresh token arriving during validation before reject() is called.
	capture.add("xoxc-fresh")
	capture.reject([]string{"xoxc-stale"})

	got, err := capture.stopAndWait(context.Background())
	if err != nil {
		t.Fatalf("stopAndWait failed: %v", err)
	}
	want := []string{"xoxc-fresh"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("captured tokens = %#v, want %#v", got, want)
	}
}

func TestTokenCaptureRequeueDoesNotBlacklist(t *testing.T) {
	capture := newTokenCapture()
	capture.add("xoxc-valid")
	first, err := capture.stopAndWait(context.Background())
	if err != nil {
		t.Fatalf("stopAndWait failed: %v", err)
	}
	capture.requeue(first)

	second, err := capture.stopAndWait(context.Background())
	if err != nil {
		t.Fatalf("stopAndWait failed: %v", err)
	}
	want := []string{"xoxc-valid"}
	if !reflect.DeepEqual(second, want) {
		t.Fatalf("captured tokens = %#v, want %#v", second, want)
	}
}

func TestExtractSlackCookies(t *testing.T) {
	d, dbd, err := extractSlackCookies([]*network.Cookie{
		{Name: "d", Value: "xoxd-abc"},
		{Name: "dbd", Value: "dbd-xyz"},
	})
	if err != nil {
		t.Fatalf("extractSlackCookies failed: %v", err)
	}
	if d != "xoxd-abc" || dbd != "dbd-xyz" {
		t.Fatalf("got d=%q dbd=%q, want xoxd-abc / dbd-xyz", d, dbd)
	}

	d, dbd, err = extractSlackCookies([]*network.Cookie{
		{Name: "d", Value: "xoxd-only"},
	})
	if err != nil {
		t.Fatalf("extractSlackCookies failed without dbd: %v", err)
	}
	if d != "xoxd-only" || dbd != "" {
		t.Fatalf("got d=%q dbd=%q, want xoxd-only / empty", d, dbd)
	}

	if _, _, err := extractSlackCookies([]*network.Cookie{{Name: "dbd", Value: "dbd-only"}}); err == nil {
		t.Fatal("expected error when d cookie is missing")
	}
}

func TestWorkspaceStartURL(t *testing.T) {
	for input, want := range map[string]string{
		"": slackClientURL,
		"https://acme.enterprise.slack.com/path?q=1": "https://acme.enterprise.slack.com/",
		"http://acme.slack.com":                      "", "https://slack.com.example.org": "",
		"https://user@acme.slack.com": "", "https://acme.slack.com:1234": "",
	} {
		got, err := workspaceStartURL(input)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%q: got %q, %v", input, got, err)
		}
	}
}
