package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/metrovoc/sk/internal/auth"
	"github.com/metrovoc/sk/internal/httpclient"
)

const slackBaseURL = "https://slack.com/api/"

type CallOptions struct {
	Paginate bool
	Limit    int
}

type Client struct {
	creds auth.Credentials
	httpc *httpclient.Client
	base  string
}

func NewClient(creds auth.Credentials) *Client {
	return newClientWithBaseURL(creds, slackBaseURL, nil)
}

func newClientWithBaseURL(creds auth.Credentials, baseURL string, httpClient *http.Client) *Client {
	return &Client{
		creds: creds,
		httpc: httpclient.New(creds, httpClient),
		base:  strings.TrimRight(baseURL, "/") + "/",
	}
}

func (c *Client) Call(ctx context.Context, method string, params map[string][]string, opts CallOptions) (map[string]any, error) {
	if strings.TrimSpace(method) == "" {
		return nil, errors.New("method is required")
	}
	if params == nil {
		params = map[string][]string{}
	}

	var merged map[string]any
	var arrayField string
	var collected []any
	var lastResp map[string]any
	remaining := opts.Limit
	cursor := ""

	for {
		if cursor != "" {
			params["cursor"] = []string{cursor}
		}

		resp, err := c.callOnce(ctx, method, params)
		if err != nil {
			return nil, err
		}
		lastResp = resp

		if !opts.Paginate {
			return resp, nil
		}

		if merged == nil {
			merged = resp
		} else {
			merged = mergeNonArrayFields(merged, resp)
		}

		if arrayField == "" {
			arrayField = detectArrayField(resp)
		}

		if arrayField != "" {
			values, ok := resp[arrayField].([]any)
			if ok && len(values) > 0 {
				if opts.Limit > 0 {
					if remaining <= 0 {
						merged[arrayField] = collected
						return merged, nil
					}
					if len(values) > remaining {
						values = values[:remaining]
					}
					remaining -= len(values)
				}
				collected = append(collected, values...)
			}
		}

		next := nextCursor(resp)
		if next == "" {
			break
		}
		cursor = next
	}

	if merged == nil {
		return lastResp, nil
	}
	if arrayField != "" {
		merged[arrayField] = collected
	}
	return merged, nil
}

func (c *Client) callOnce(ctx context.Context, method string, params map[string][]string) (map[string]any, error) {
	endpoint := c.base + method
	data := url.Values{}
	for key, values := range params {
		for _, value := range values {
			data.Add(key, value)
		}
	}

	body := strings.NewReader(data.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpc.DoWithRetry(req, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return nil, fmt.Errorf("slack api http 401: %w", ErrSessionRejected)
	case http.StatusForbidden:
		if method == "auth.test" {
			return nil, fmt.Errorf("slack api http 403: %w", ErrSessionRejected)
		}
		return nil, errors.New("slack api http 403: access denied")
	}

	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("slack api http %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}

	var out map[string]any
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, err
	}
	if ok, _ := out["ok"].(bool); !ok {
		return nil, slackError(out)
	}
	return out, nil
}

var ErrSessionRejected = errors.New("Slack rejected the saved session")

func slackError(resp map[string]any) error {
	if errText, ok := resp["error"].(string); ok && errText != "" {
		switch errText {
		case "invalid_auth", "not_authed", "token_revoked", "token_expired":
			return fmt.Errorf("slack api error: %s: %w", errText, ErrSessionRejected)
		}
		return fmt.Errorf("slack api error: %s", errText)
	}
	return errors.New("slack api error")
}

func nextCursor(resp map[string]any) string {
	meta, ok := resp["response_metadata"].(map[string]any)
	if !ok {
		return ""
	}
	cursor, _ := meta["next_cursor"].(string)
	return strings.TrimSpace(cursor)
}

func detectArrayField(resp map[string]any) string {
	candidates := []string{}
	for key, value := range resp {
		if key == "response_metadata" {
			continue
		}
		if _, ok := value.([]any); ok {
			candidates = append(candidates, key)
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	if len(candidates) == 1 {
		return candidates[0]
	}

	preferred := []string{
		"channels",
		"messages",
		"members",
		"users",
		"files",
		"items",
		"entries",
		"results",
		"groups",
		"conversations",
		"ims",
		"replies",
		"reactions",
		"teams",
	}
	for _, name := range preferred {
		for _, candidate := range candidates {
			if candidate == name {
				return candidate
			}
		}
	}

	sort.Strings(candidates)
	return candidates[0]
}

func mergeNonArrayFields(dst map[string]any, src map[string]any) map[string]any {
	if dst == nil {
		dst = map[string]any{}
	}
	for key, value := range src {
		if _, ok := value.([]any); ok {
			continue
		}
		dst[key] = value
	}
	return dst
}
