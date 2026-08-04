package browserlogin

import (
	"context"
	"encoding/base64"
	"reflect"
	"testing"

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
