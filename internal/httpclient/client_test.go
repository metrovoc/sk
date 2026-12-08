package httpclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metrovoc/sk/internal/auth"
)

func TestAddAuthHeaders(t *testing.T) {
	creds := auth.Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	client := New(creds, nil)
	client.Sleep = func(ctx context.Context, d time.Duration) error { return nil }

	req, err := http.NewRequest(http.MethodGet, "https://files.slack.com", nil)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	client.AddAuthHeaders(req)

	if req.Header.Get("Authorization") != "Bearer xoxc-test" {
		t.Fatalf("unexpected authorization header: %s", req.Header.Get("Authorization"))
	}
	if req.Header.Get("Cookie") != "d=xoxd-test" {
		t.Fatalf("unexpected cookie header: %s", req.Header.Get("Cookie"))
	}
}

func TestAddAuthHeadersIncludesDBD(t *testing.T) {
	creds := auth.Credentials{Token: "xoxc-test", Cookie: "xoxd-test", DBD: "dbd-value"}
	client := New(creds, nil)

	req, err := http.NewRequest(http.MethodGet, "https://files.slack.com", nil)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	client.AddAuthHeaders(req)

	if req.Header.Get("Cookie") != "d=xoxd-test; dbd=dbd-value" {
		t.Fatalf("unexpected cookie header: %s", req.Header.Get("Cookie"))
	}
}

func TestDoWithRetrySuccess(t *testing.T) {
	creds := auth.Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := New(creds, server.Client())
	client.Sleep = func(ctx context.Context, d time.Duration) error { return nil }

	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	resp, err := client.DoWithRetry(req, nil)
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}
}

func TestDoWithRetryOn429(t *testing.T) {
	creds := auth.Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := atomic.AddInt32(&calls, 1)
		if count == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := New(creds, server.Client())
	client.Sleep = func(ctx context.Context, d time.Duration) error { return nil }

	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	resp, err := client.DoWithRetry(req, nil)
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", calls)
	}
}

type failOnceTransport struct {
	count int32
	next  http.RoundTripper
}

func (t *failOnceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if atomic.AddInt32(&t.count, 1) == 1 {
		return nil, errors.New("network error")
	}
	return t.next.RoundTrip(req)
}

func TestDoWithRetryNetworkError(t *testing.T) {
	creds := auth.Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	transport := &failOnceTransport{next: http.DefaultTransport}
	client := New(creds, &http.Client{Transport: transport})
	client.Sleep = func(ctx context.Context, d time.Duration) error { return nil }

	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	resp, err := client.DoWithRetry(req, nil)
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	resp.Body.Close()
	if atomic.LoadInt32(&transport.count) != 2 {
		t.Fatalf("expected 2 attempts, got %d", transport.count)
	}
}

type alwaysFailTransport struct {
	count int32
}

func (t *alwaysFailTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	atomic.AddInt32(&t.count, 1)
	return nil, errors.New("network error")
}

func TestDoWithRetryGivesUp(t *testing.T) {
	creds := auth.Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	transport := &alwaysFailTransport{}
	client := New(creds, &http.Client{Transport: transport})
	client.Sleep = func(ctx context.Context, d time.Duration) error { return nil }

	req, err := http.NewRequest(http.MethodGet, "https://files.slack.com", nil)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	_, err = client.DoWithRetry(req, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if atomic.LoadInt32(&transport.count) != 6 {
		t.Fatalf("expected 6 attempts, got %d", transport.count)
	}
}

func TestAuthHeadersStrippedOutsideSlackHTTPS(t *testing.T) {
	client := New(auth.Credentials{Token: "test"}, nil)
	for _, address := range []string{"https://example.com", "https://slack.com.example.org", "http://slack.com"} {
		req, err := http.NewRequest(http.MethodGet, address, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", "test")
		req.Header.Set("Authorization", "test")
		if err := client.HTTP.CheckRedirect(req, nil); err != nil {
			t.Fatal(err)
		}
		if req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Errorf("credentials retained for %s", address)
		}
	}
}
