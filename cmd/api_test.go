package cmd

import (
	"strings"
	"testing"
)

func TestParseAPIArgs(t *testing.T) {
	method, params, opts, err := parseAPIArgs([]string{
		"conversations.list",
		"--channel",
		"C123",
		"--no-paginate",
		"--limit",
		"50",
		"--jq",
		".ok",
		"--raw",
	})
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if method != "conversations.list" {
		t.Fatalf("unexpected method: %s", method)
	}
	if opts.Paginate {
		t.Fatalf("expected paginate false")
	}
	if opts.Limit != 50 {
		t.Fatalf("unexpected limit: %d", opts.Limit)
	}
	if opts.JQ != ".ok" {
		t.Fatalf("unexpected jq: %s", opts.JQ)
	}
	if !opts.Raw {
		t.Fatalf("expected raw")
	}
	if params["channel"][0] != "C123" {
		t.Fatalf("unexpected params: %+v", params)
	}
	if _, ok := params["limit"]; ok {
		t.Fatalf("did not expect limit param injection")
	}
}

func TestHasHelpArg(t *testing.T) {
	if !hasHelpArg([]string{"--help"}) {
		t.Fatalf("expected help detection")
	}
	if !hasHelpArg([]string{"foo", "-h"}) {
		t.Fatalf("expected help detection")
	}
	if hasHelpArg([]string{"foo", "bar"}) {
		t.Fatalf("did not expect help detection")
	}
}

func TestParseParam(t *testing.T) {
	key, value, consumed, err := parseParam("--foo=bar", nil, 0)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if key != "foo" || value != "bar" || consumed {
		t.Fatalf("unexpected parse: %s %s %v", key, value, consumed)
	}

	key, value, consumed, err = parseParam("--foo", []string{"--foo", "bar"}, 0)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if key != "foo" || value != "bar" || !consumed {
		t.Fatalf("unexpected parse: %s %s %v", key, value, consumed)
	}

	_, _, _, err = parseParam("--foo", []string{"--foo"}, 0)
	if err == nil {
		t.Fatalf("expected error for missing value")
	}
}

func TestApplyJQ(t *testing.T) {
	input := map[string]any{"ok": true, "count": 3}
	result, err := applyJQ(".count", input)
	if err != nil {
		t.Fatalf("applyJQ failed: %v", err)
	}
	switch v := result.(type) {
	case int:
		if v != 3 {
			t.Fatalf("unexpected result: %+v", result)
		}
	case float64:
		if v != 3 {
			t.Fatalf("unexpected result: %+v", result)
		}
	default:
		t.Fatalf("unexpected result type: %T", result)
	}

	result, err = applyJQ(".missing", input)
	if err != nil {
		t.Fatalf("applyJQ failed: %v", err)
	}
	if result != nil {
		t.Fatalf("expected nil result, got: %+v", result)
	}
}

func TestParseAPIArgsErrors(t *testing.T) {
	_, _, _, err := parseAPIArgs([]string{})
	if err == nil {
		t.Fatalf("expected error")
	}

	_, _, _, err = parseAPIArgs([]string{"method", "--flag", "--other"})
	if err == nil || !strings.Contains(err.Error(), "requires a value") {
		t.Fatalf("unexpected error: %v", err)
	}
}
