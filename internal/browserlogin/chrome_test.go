package browserlogin

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
)

func TestIsSlackAPIURL(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://slack.com/api/auth.test", true},
		{"https://edgeapi.slack.com/api/client.boot", true},
		{"https://app.slack.com/client/T1/C1", false},
		{"https://example.com/api/auth.test", false},
	}
	for _, test := range tests {
		if got := isSlackAPIURL(test.url); got != test.want {
			t.Errorf("isSlackAPIURL(%q) = %v, want %v", test.url, got, test.want)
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

func TestCollectTokensDeduplicatesAndSorts(t *testing.T) {
	incoming := make(chan interceptedRequest, 4)
	incoming <- interceptedRequest{rawURL: "https://slack.com/api/test?token=xoxc-2"}
	incoming <- interceptedRequest{rawURL: "https://slack.com/api/test?token=xoxc-1"}
	incoming <- interceptedRequest{rawURL: "https://slack.com/api/test?token=xoxc-2"}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := collectTokens(ctx, incoming, time.Millisecond)
	if err != nil {
		t.Fatalf("collectTokens failed: %v", err)
	}
	want := []string{"xoxc-1", "xoxc-2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collectTokens = %#v, want %#v", got, want)
	}
}
