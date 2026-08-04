package cmd

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestParseAPIArgs(t *testing.T) {
	method, params, opts, err := parseAPIArgs([]string{
		"conversations.list",
		"--account",
		"acme-corp",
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
	if opts.Account != "acme-corp" {
		t.Fatalf("unexpected account: %s", opts.Account)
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

func TestParseAPIArgsAcceptsAccountBeforeMethod(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "short", args: []string{"-a", "ut-base", "conversations.list", "--limit", "5"}},
		{name: "long", args: []string{"--account", "ut-base", "conversations.list", "--limit", "5"}},
		{name: "equals", args: []string{"--account=ut-base", "conversations.list", "--limit", "5"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			method, _, opts, err := parseAPIArgs(test.args)
			if err != nil {
				t.Fatalf("parse failed: %v", err)
			}
			if method != "conversations.list" {
				t.Fatalf("method = %q", method)
			}
			if opts.Account != "ut-base" {
				t.Fatalf("account = %q", opts.Account)
			}
			if opts.Limit != 5 {
				t.Fatalf("limit = %d", opts.Limit)
			}
		})
	}
}

func TestParseAPIArgsSafetyFlags(t *testing.T) {
	_, _, opts, err := parseAPIArgs([]string{"chat.postMessage", "-a", "personal", "--yes"})
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if opts.Account != "personal" {
		t.Fatalf("unexpected account: %q", opts.Account)
	}

	_, _, opts, err = parseAPIArgs([]string{"chat.postMessage", "--yes"})
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if !opts.Yes {
		t.Fatalf("expected --yes to be parsed")
	}

	_, _, opts, err = parseAPIArgs([]string{"chat.delete", "--confirm", "chat.delete"})
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if opts.Confirm != "chat.delete" {
		t.Fatalf("unexpected confirm: %q", opts.Confirm)
	}

	_, _, _, err = parseAPIArgs([]string{"chat.delete", "--confirm"})
	if err == nil || !strings.Contains(err.Error(), "--confirm requires a value") {
		t.Fatalf("unexpected error: %v", err)
	}

	_, _, _, err = parseAPIArgs([]string{"auth.test", "--account"})
	if err == nil || !strings.Contains(err.Error(), "--account requires a value") {
		t.Fatalf("unexpected error: %v", err)
	}

	_, _, _, err = parseAPIArgs([]string{"auth.test", "--account", ""})
	if err == nil || !strings.Contains(err.Error(), "--account requires a value") {
		t.Fatalf("unexpected error: %v", err)
	}

	_, _, _, err = parseAPIArgs([]string{"auth.test", "-a", ""})
	if err == nil || !strings.Contains(err.Error(), "--account requires a value") {
		t.Fatalf("unexpected error: %v", err)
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

	_, _, _, err = parseAPIArgs([]string{"-a", "ut-base"})
	if err == nil || !strings.Contains(err.Error(), "method is required") {
		t.Fatalf("unexpected error: %v", err)
	}

	_, _, _, err = parseAPIArgs([]string{"--account", "--raw", "method"})
	if err == nil || !strings.Contains(err.Error(), "--account requires a value") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEnsureAPISafetyWriteRejectedWithoutYes(t *testing.T) {
	var stderr bytes.Buffer
	err := ensureAPISafety(&stderr, "chat.postMessage", map[string][]string{"channel": {"C123"}}, apiOptions{})
	if err == nil {
		t.Fatal("expected error")
	}
	var coded interface{ ExitCode() int }
	if !errors.As(err, &coded) || coded.ExitCode() != 9 {
		t.Fatalf("expected exit code 9, got %v", err)
	}
	output := stderr.String()
	if !strings.Contains(output, "chat.postMessage is a write operation") {
		t.Fatalf("unexpected stderr: %s", output)
	}
	if !strings.Contains(output, "Re-run with --yes to execute.") {
		t.Fatalf("unexpected stderr: %s", output)
	}
}

func TestEnsureAPISafetyDangerRejectedWithoutConfirm(t *testing.T) {
	var stderr bytes.Buffer
	err := ensureAPISafety(&stderr, "chat.delete", map[string][]string{"channel": {"C123"}}, apiOptions{Yes: true})
	if err == nil {
		t.Fatal("expected error")
	}
	var coded interface{ ExitCode() int }
	if !errors.As(err, &coded) || coded.ExitCode() != 9 {
		t.Fatalf("expected exit code 9, got %v", err)
	}
	output := stderr.String()
	if !strings.Contains(output, "chat.delete is a destructive operation") {
		t.Fatalf("unexpected stderr: %s", output)
	}
	if !strings.Contains(output, "Re-run with --confirm chat.delete to execute.") {
		t.Fatalf("unexpected stderr: %s", output)
	}
}

func TestEnsureAPISafetyDangerWrongConfirm(t *testing.T) {
	var stderr bytes.Buffer
	err := ensureAPISafety(&stderr, "chat.delete", nil, apiOptions{Confirm: "chat.delet"})
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "✗ --confirm value \"chat.delet\" does not match method \"chat.delete\"." {
		t.Fatalf("unexpected error: %v", err)
	}
	if stderr.String() != "" {
		t.Fatalf("did not expect stderr output: %q", stderr.String())
	}
}

func TestEnsureAPISafetyReadPasses(t *testing.T) {
	var stderr bytes.Buffer
	err := ensureAPISafety(&stderr, "conversations.list", nil, apiOptions{})
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if stderr.String() != "" {
		t.Fatalf("did not expect stderr output: %q", stderr.String())
	}
}
