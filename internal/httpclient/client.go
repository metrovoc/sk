package httpclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/metrovoc/sk/internal/auth"
)

type Client struct {
	Creds auth.Credentials
	HTTP  *http.Client
	Sleep func(ctx context.Context, d time.Duration) error
}

func New(creds auth.Credentials, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	configured := *httpClient
	client := &Client{Creds: creds, HTTP: &configured, Sleep: sleepWithContext}
	configured.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		client.AddAuthHeaders(req)
		if httpClient.CheckRedirect != nil {
			return httpClient.CheckRedirect(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return client
}

func (c *Client) AddAuthHeaders(req *http.Request) {
	host := strings.ToLower(req.URL.Hostname())
	if req.URL.Scheme != "https" || (host != "slack.com" && !strings.HasSuffix(host, ".slack.com")) {
		req.Header.Del("Authorization")
		req.Header.Del("Cookie")
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.Creds.Token)
	cookie := "d=" + c.Creds.Cookie
	if dbd := strings.TrimSpace(c.Creds.DBD); dbd != "" {
		cookie += "; dbd=" + dbd
	}
	req.Header.Set("Cookie", cookie)
}

func (c *Client) DoWithRetry(req *http.Request, body io.ReadSeeker) (*http.Response, error) {
	const maxRetries = 5
	backoff := 1 * time.Second

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if body != nil && attempt > 0 {
			if _, err := body.Seek(0, io.SeekStart); err != nil {
				return nil, err
			}
		}

		cloned := req.Clone(req.Context())
		if body != nil {
			cloned.Body = io.NopCloser(body)
		}
		c.AddAuthHeaders(cloned)

		resp, err := c.HTTP.Do(cloned)
		if err != nil {
			if attempt == maxRetries {
				return nil, err
			}
			if err := c.Sleep(req.Context(), backoff); err != nil {
				return nil, err
			}
			backoff *= 2
			continue
		}

		if resp.StatusCode != http.StatusTooManyRequests {
			return resp, nil
		}

		retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
		resp.Body.Close()
		if attempt == maxRetries {
			return nil, errors.New("rate limited, retries exhausted")
		}
		if retryAfter <= 0 {
			retryAfter = backoff
			backoff *= 2
		}
		if err := c.Sleep(req.Context(), retryAfter); err != nil {
			return nil, err
		}
	}

	return nil, errors.New("request failed after retries")
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return 0
	}
	return time.Duration(parsed) * time.Second
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
