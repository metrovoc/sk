package browserlogin

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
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
	DBD    string
}

// ChromeOptions configures Chrome-assisted authentication.
type ChromeOptions struct {
	WorkspaceURL string
	ProfileDir   string
	Timeout      time.Duration
	// Validate, when set, filters captured credentials. Rejected tokens are
	// ignored and capture continues until a valid one appears or Timeout ends,
	// so a stale session left in the profile does not end the login early.
	Validate func(context.Context, Credentials) bool
}

type tokenCapture struct {
	mu       sync.Mutex
	tokens   map[string]struct{}
	rejected map[string]struct{}
	pending  int
	idle     chan struct{}
	changed  chan struct{}
	firstErr error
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
	startURL, err := workspaceStartURL(opts.WorkspaceURL)
	if err != nil {
		return nil, err
	}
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

	capture := newTokenCapture()
	browserCtx, cancelBrowser, err := launchChrome(ctx, profileDir, startURL, capture)
	if err != nil {
		return nil, err
	}
	defer cancelBrowser()

	var lastCookie, lastDBD string
	for {
		if err := capture.waitUntilQuiet(browserCtx, time.Second); err != nil {
			return nil, browserLoginWaitError(err)
		}

		captured, err := capture.stopAndWait(browserCtx)
		if err != nil {
			return nil, err
		}
		if len(captured) == 0 {
			if opts.Validate != nil {
				continue
			}
			return nil, errors.New("no Slack credentials were detected; wait for the selected workspace to finish loading")
		}

		cookie, dbd, err := slackCookies(browserCtx)
		if err != nil {
			if opts.Validate == nil {
				return nil, err
			}
			capture.requeue(captured)
			select {
			case <-browserCtx.Done():
				return nil, browserLoginWaitError(browserCtx.Err())
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		if cookie != lastCookie || dbd != lastDBD {
			capture.clearRejected()
			lastCookie = cookie
			lastDBD = dbd
		}

		credentials := make([]Credentials, 0, len(captured))
		rejected := make([]string, 0, len(captured))
		for _, token := range captured {
			creds := Credentials{Token: token, Cookie: cookie, DBD: dbd}
			if opts.Validate == nil || opts.Validate(browserCtx, creds) {
				credentials = append(credentials, creds)
			} else {
				rejected = append(rejected, token)
			}
		}
		if len(credentials) > 0 {
			return credentials, nil
		}
		capture.reject(rejected)
	}
}

func workspaceStartURL(raw string) (string, error) {
	if raw == "" {
		return slackClientURL, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return "", errors.New("workspace URL must be an HTTPS Slack address")
	}
	host := strings.ToLower(u.Hostname())
	if host != "slack.com" && !strings.HasSuffix(host, ".slack.com") {
		return "", errors.New("workspace URL must be on slack.com")
	}
	return "https://" + host + "/", nil
}

func launchChrome(ctx context.Context, profileDir, startURL string, capture *tokenCapture) (context.Context, context.CancelFunc, error) {
	var lastErr error
	for range 3 {
		debuggingPort, err := availableDebuggingPort()
		if err != nil {
			return nil, nil, err
		}
		allocatorOptions := []chromedp.ExecAllocatorOption{
			chromedp.NoFirstRun,
			chromedp.NoDefaultBrowserCheck,
			chromedp.UserDataDir(profileDir),
			chromedp.Flag("remote-debugging-address", "127.0.0.1"),
			chromedp.Flag("remote-debugging-port", strconv.Itoa(debuggingPort)),
		}
		allocatorCtx, cancelAllocator := chromedp.NewExecAllocator(ctx, allocatorOptions...)
		browserCtx, cancelBrowser := chromedp.NewContext(allocatorCtx)
		listenForCredentials(browserCtx, capture)

		if err := chromedp.Run(browserCtx, network.Enable(), chromedp.Navigate(startURL)); err == nil {
			return browserCtx, func() {
				cancelBrowser()
				cancelAllocator()
			}, nil
		} else {
			lastErr = err
		}
		cancelBrowser()
		cancelAllocator()
	}
	return nil, nil, fmt.Errorf("open Slack in Chrome after 3 attempts: %w", lastErr)
}

func listenForCredentials(browserCtx context.Context, capture *tokenCapture) {
	chromedp.ListenTarget(browserCtx, func(event any) {
		request, ok := event.(*network.EventRequestWillBeSent)
		if !ok || request.Request == nil || !isSlackCredentialURL(request.Request.URL) {
			return
		}

		postData := postDataFromEntries(request.Request.PostDataEntries)
		if token := tokenFromRequest(request.Request.URL, postData, request.Request.Headers); token != "" {
			capture.add(token)
			return
		}
		if !request.Request.HasPostData || len(request.Request.PostDataEntries) > 0 || !capture.beginFallback() {
			return
		}

		requestID := request.RequestID
		rawURL := request.Request.URL
		headers := request.Request.Headers
		go func() {
			var postData string
			err := chromedp.Run(browserCtx, chromedp.ActionFunc(func(ctx context.Context) error {
				var err error
				postData, err = network.GetRequestPostData(requestID).Do(ctx)
				return err
			}))
			capture.finishFallback(tokenFromRequest(rawURL, postData, headers), err)
		}()
	})
}

func availableDebuggingPort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("allocate Chrome debugging port: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		return 0, fmt.Errorf("release Chrome debugging port: %w", err)
	}
	return port, nil
}

func newTokenCapture() *tokenCapture {
	idle := make(chan struct{})
	close(idle)
	return &tokenCapture{
		tokens:   make(map[string]struct{}),
		rejected: make(map[string]struct{}),
		idle:     idle,
		changed:  make(chan struct{}, 1),
	}
}

func (capture *tokenCapture) add(token string) {
	if token == "" {
		return
	}
	capture.mu.Lock()
	defer capture.mu.Unlock()
	if _, exists := capture.tokens[token]; exists {
		return
	}
	if _, rejected := capture.rejected[token]; rejected {
		return
	}
	capture.tokens[token] = struct{}{}
	capture.notify()
}

func (capture *tokenCapture) beginFallback() bool {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	if capture.pending == 0 {
		capture.idle = make(chan struct{})
	}
	capture.pending++
	return true
}

func (capture *tokenCapture) finishFallback(token string, err error) {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	_, rejected := capture.rejected[token]
	if token != "" && !rejected {
		if _, exists := capture.tokens[token]; !exists {
			capture.tokens[token] = struct{}{}
			capture.notify()
		}
	} else if err != nil && capture.firstErr == nil {
		capture.firstErr = err
	}
	capture.pending--
	if capture.pending == 0 {
		close(capture.idle)
	}
}

func (capture *tokenCapture) waitUntilQuiet(ctx context.Context, quietPeriod time.Duration) error {
	if quietPeriod <= 0 {
		quietPeriod = time.Second
	}

	var timer *time.Timer
	var quiet <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for {
		capture.mu.Lock()
		hasToken := len(capture.tokens) > 0
		capture.mu.Unlock()
		if hasToken && timer == nil {
			timer = time.NewTimer(quietPeriod)
			quiet = timer.C
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-capture.changed:
			if timer == nil {
				timer = time.NewTimer(quietPeriod)
				quiet = timer.C
				continue
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(quietPeriod)
		case <-quiet:
			return nil
		}
	}
}

func (capture *tokenCapture) stopAndWait(ctx context.Context) ([]string, error) {
	capture.mu.Lock()
	idle := capture.idle
	capture.mu.Unlock()

	select {
	case <-ctx.Done():
		return nil, browserLoginWaitError(ctx.Err())
	case <-idle:
	}

	capture.mu.Lock()
	defer capture.mu.Unlock()
	values := make([]string, 0, len(capture.tokens))
	for token := range capture.tokens {
		values = append(values, token)
		delete(capture.tokens, token)
	}
	sort.Strings(values)
	if len(values) == 0 && capture.firstErr != nil {
		return nil, fmt.Errorf("read Slack request data: %w", capture.firstErr)
	}
	return values, nil
}

// requeue restores unvalidated tokens so they can be retried once cookies appear.
func (capture *tokenCapture) requeue(tokens []string) {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	added := false
	for _, token := range tokens {
		if token == "" {
			continue
		}
		if _, rejected := capture.rejected[token]; rejected {
			continue
		}
		if _, exists := capture.tokens[token]; !exists {
			capture.tokens[token] = struct{}{}
			added = true
		}
	}
	if added {
		capture.notify()
	}
}

// reject discards tokens that failed validation.
func (capture *tokenCapture) reject(tokens []string) {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	for _, token := range tokens {
		delete(capture.tokens, token)
		capture.rejected[token] = struct{}{}
	}
}

// clearRejected resets rejected tokens when session cookies change.
func (capture *tokenCapture) clearRejected() {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	clear(capture.rejected)
}

func (capture *tokenCapture) notify() {
	select {
	case capture.changed <- struct{}{}:
	default:
	}
}

func browserLoginWaitError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("browser login timed out before Slack confirmed the session. Retry and open your workspace in the original Slack tab after signing in")
	}
	return err
}

func slackCookies(ctx context.Context) (string, string, error) {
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
		return "", "", fmt.Errorf("read Slack cookies: %w", err)
	}
	return extractSlackCookies(cookies)
}

func extractSlackCookies(cookies []*network.Cookie) (string, string, error) {
	var dCookie, dbdCookie string
	for _, cookie := range cookies {
		if cookie == nil {
			continue
		}
		switch cookie.Name {
		case "d":
			if dCookie == "" && strings.HasPrefix(cookie.Value, "xoxd-") {
				dCookie = cookie.Value
			}
		case "dbd":
			if dbdCookie == "" && strings.TrimSpace(cookie.Value) != "" {
				dbdCookie = cookie.Value
			}
		}
	}
	if dCookie == "" {
		return "", "", errors.New("Slack d cookie was not found in the browser session")
	}
	return dCookie, dbdCookie, nil
}

func isSlackCredentialURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "wss" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "slack.com" && !strings.HasSuffix(host, ".slack.com") {
		return false
	}
	return scheme == "wss" || strings.Contains(parsed.Path, "/api/") || strings.Contains(parsed.Path, "/cache/")
}

func postDataFromEntries(entries []*network.PostDataEntry) string {
	var body strings.Builder
	for _, entry := range entries {
		if entry == nil || entry.Bytes == "" {
			continue
		}
		decoded, err := base64.StdEncoding.DecodeString(entry.Bytes)
		if err != nil {
			body.WriteString(entry.Bytes)
			continue
		}
		body.Write(decoded)
	}
	return body.String()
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
