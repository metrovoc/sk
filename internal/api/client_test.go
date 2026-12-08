package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metrovoc/sk/internal/auth"
)

func newTestClient(server *httptest.Server) *Client {
	creds := auth.Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	client := newClientWithBaseURL(creds, server.URL+"/api/", server.Client())
	client.httpc.Sleep = func(ctx context.Context, d time.Duration) error { return nil }
	return client
}

func writeJSON(t *testing.T, w http.ResponseWriter, payload any) {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		t.Fatalf("write failed: %v", err)
	}
}

func TestCallSimple(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth.test" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(t, w, map[string]any{"ok": true, "user": "u"})
	}))
	defer server.Close()

	client := newTestClient(server)
	resp, err := client.Call(context.Background(), "auth.test", nil, CallOptions{Paginate: false})
	if err != nil {
		t.Fatalf("call failed: %v", err)
	}
	if resp["user"].(string) != "u" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestCallPagination(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/conversations.list" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		count := atomic.AddInt32(&calls, 1)
		if count == 1 {
			writeJSON(t, w, map[string]any{
				"ok":                true,
				"channels":          []any{"c1", "c2"},
				"response_metadata": map[string]any{"next_cursor": "abc"},
			})
			return
		}
		writeJSON(t, w, map[string]any{
			"ok":                true,
			"channels":          []any{"c3"},
			"response_metadata": map[string]any{"next_cursor": ""},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	resp, err := client.Call(context.Background(), "conversations.list", nil, CallOptions{Paginate: true})
	if err != nil {
		t.Fatalf("call failed: %v", err)
	}
	channels, _ := resp["channels"].([]any)
	if len(channels) != 3 {
		t.Fatalf("unexpected channels length: %d", len(channels))
	}
}

func TestCallPaginationLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/users.list" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.FormValue("cursor") == "" {
			writeJSON(t, w, map[string]any{
				"ok":                true,
				"members":           []any{"u1", "u2"},
				"response_metadata": map[string]any{"next_cursor": "next"},
			})
			return
		}
		writeJSON(t, w, map[string]any{
			"ok":                true,
			"members":           []any{"u3", "u4"},
			"response_metadata": map[string]any{"next_cursor": ""},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	resp, err := client.Call(context.Background(), "users.list", nil, CallOptions{Paginate: true, Limit: 3})
	if err != nil {
		t.Fatalf("call failed: %v", err)
	}
	items, _ := resp["members"].([]any)
	if len(items) != 3 {
		t.Fatalf("unexpected members length: %d", len(items))
	}
}

func TestCallNoPaginate(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		writeJSON(t, w, map[string]any{
			"ok":                true,
			"channels":          []any{"c1"},
			"response_metadata": map[string]any{"next_cursor": "abc"},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	resp, err := client.Call(context.Background(), "conversations.list", nil, CallOptions{Paginate: false})
	if err != nil {
		t.Fatalf("call failed: %v", err)
	}
	channels, _ := resp["channels"].([]any)
	if len(channels) != 1 {
		t.Fatalf("unexpected channels length: %d", len(channels))
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("expected 1 call, got %d", calls)
	}
}

func TestDetectArrayField(t *testing.T) {
	resp := map[string]any{
		"members": []any{"a"},
	}
	if got := detectArrayField(resp); got != "members" {
		t.Fatalf("unexpected field: %s", got)
	}

	resp = map[string]any{
		"things":   []any{"a"},
		"channels": []any{"b"},
	}
	if got := detectArrayField(resp); got != "channels" {
		t.Fatalf("unexpected field: %s", got)
	}
}

func TestNextCursor(t *testing.T) {
	resp := map[string]any{
		"response_metadata": map[string]any{
			"next_cursor": "abc",
		},
	}
	if got := nextCursor(resp); got != "abc" {
		t.Fatalf("unexpected cursor: %s", got)
	}
}

func TestSlackError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{"ok": false, "error": "invalid_auth"})
	}))
	defer server.Close()

	client := newTestClient(server)
	_, err := client.Call(context.Background(), "auth.test", nil, CallOptions{Paginate: false})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSessionRejection(t *testing.T) {
	for _, tc := range []struct {
		status       int
		method, body string
		rejected     bool
	}{
		{401, "users.list", "", true}, {403, "auth.test", "", true},
		{403, "users.list", "", false}, {200, "users.list", `{"ok":false,"error":"invalid_auth"}`, true},
		{200, "users.list", `{"ok":false,"error":"missing_scope"}`, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			w.Write([]byte(tc.body))
		}))
		_, err := newTestClient(server).Call(context.Background(), tc.method, nil, CallOptions{})
		server.Close()
		if err == nil || errors.Is(err, ErrSessionRejected) != tc.rejected {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}
