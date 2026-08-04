package browserlogin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

const slackClientURL = "https://app.slack.com/client"

var xoxcPattern = regexp.MustCompile(`xoxc-[A-Za-z0-9-]+`)

// Credentials contains the browser-session values needed by Slack Web API calls.
type Credentials struct {
	Token  string
	Cookie string
}

// ChromeOptions configures Chrome-assisted authentication.
type ChromeOptions struct {
	ProfileDir string
	Timeout    time.Duration
}

type interceptedRequest struct {
	id          network.RequestID
	rawURL      string
	headers     network.Headers
	hasPostData bool
}

// DefaultChromeProfileDir returns the persistent Chrome profile managed by sk.
func DefaultChromeProfileDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".sk", "browser", "chrome"), nil
}

// Chrome opens Slack in a dedicated, persistent Chrome profile and captures the
// browser-session credentials from Slack API traffic after the user signs in.
func Chrome(ctx context.Context, opts ChromeOptions) ([]Credentials, error) {
	profileDir := opts.ProfileDir
	if profileDir == "" {
		var err error
		profileDir, err = DefaultChromeProfileDir()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(profileDir, 0700); err != nil {
		return nil, fmt.Errorf("create Chrome profile: %w", err)
	}
	if err := os.Chmod(profileDir, 0700); err != nil {
		return nil, fmt.Errorf("secure Chrome profile: %w", err)
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancelTimeout := context.WithTimeout(ctx, timeout)
	defer cancelTimeout()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.UserDataDir(profileDir),
		chromedp.Flag("headless", false),
		chromedp.Flag("no-first-run", true),
		chromedp.Flag("no-default-browser-check", true),
	)
	allocatorCtx, cancelAllocator := chromedp.NewExecAllocator(ctx, allocatorOptions...)
	defer cancelAllocator()

	browserCtx, cancelBrowser := chromedp.NewContext(allocatorCtx)
	defer cancelBrowser()

	requests := make(chan interceptedRequest, 64)
	chromedp.ListenTarget(browserCtx, func(event any) {
		request, ok := event.(*network.EventRequestWillBeSent)
		if !ok || !isSlackAPIURL(request.Request.URL) {
			return
		}
		select {
		case requests <- interceptedRequest{
			id:          request.RequestID,
			rawURL:      request.Request.URL,
			headers:     request.Request.Headers,
			hasPostData: request.Request.HasPostData,
		}:
		default:
		}
	})

	if err := chromedp.Run(browserCtx, network.Enable(), chromedp.Navigate(slackClientURL)); err != nil {
		return nil, fmt.Errorf("open Slack in Chrome: %w", err)
	}

	captured, err := collectTokens(browserCtx, requests, 2*time.Second)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("browser login timed out before Slack credentials were detected")
		}
		return nil, err
	}

	cookie, err := slackCookie(browserCtx)
	if err != nil {
		return nil, err
	}

	credentials := make([]Credentials, 0, len(captured))
	for _, token := range captured {
		credentials = append(credentials, Credentials{Token: token, Cookie: cookie})
	}
	return credentials, nil
}

func collectTokens(ctx context.Context, incoming <-chan interceptedRequest, settle time.Duration) ([]string, error) {
	seen := make(map[string]struct{})
	var timer *time.Timer
	var timerC <-chan time.Time

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case request := <-incoming:
			postData := ""
			if request.hasPostData {
				_ = chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
					var err error
					postData, err = network.GetRequestPostData(request.id).Do(ctx)
					return err
				}))
			}
			token := tokenFromRequest(request.rawURL, postData, request.headers)
			if token == "" {
				continue
			}
			if _, exists := seen[token]; exists {
				continue
			}
			seen[token] = struct{}{}
			if timer == nil {
				timer = time.NewTimer(settle)
				timerC = timer.C
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(settle)
			}
		case <-timerC:
			values := make([]string, 0, len(seen))
			for token := range seen {
				values = append(values, token)
			}
			sort.Strings(values)
			return values, nil
		}
	}
}

func slackCookie(ctx context.Context) (string, error) {
	var cookies []*network.Cookie
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		cookies, err = network.GetCookies().WithURLs([]string{
			"https://slack.com/",
			"https://app.slack.com/",
		}).Do(ctx)
		return err
	}))
	if err != nil {
		return "", fmt.Errorf("read Slack cookie: %w", err)
	}
	for _, cookie := range cookies {
		if cookie.Name == "d" && strings.HasPrefix(cookie.Value, "xoxd-") {
			return cookie.Value, nil
		}
	}
	return "", errors.New("Slack d cookie was not found in the browser session")
}

func isSlackAPIURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return (host == "slack.com" || strings.HasSuffix(host, ".slack.com")) && strings.Contains(parsed.Path, "/api/")
}

func tokenFromRequest(rawURL, postData string, headers network.Headers) string {
	if token := tokenFromText(postData); token != "" {
		return token
	}
	if parsed, err := url.Parse(rawURL); err == nil {
		if token := tokenFromText(parsed.RawQuery); token != "" {
			return token
		}
	}
	for name, value := range headers {
		if !strings.EqualFold(name, "authorization") {
			continue
		}
		if token := tokenFromText(fmt.Sprint(value)); token != "" {
			return token
		}
	}
	return ""
}

func tokenFromText(value string) string {
	if value == "" {
		return ""
	}
	if decoded, err := url.QueryUnescape(value); err == nil {
		value = decoded
	}
	return xoxcPattern.FindString(value)
}
