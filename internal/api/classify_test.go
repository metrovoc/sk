package api

import "testing"

func TestExtractVerb(t *testing.T) {
	tests := []struct {
		method string
		want   string
	}{
		{method: "chat.postMessage", want: "post"},
		{method: "conversations.list", want: "list"},
		{method: "admin.conversations.restrictAccess.addGroup", want: "add"},
	}

	for _, tc := range tests {
		if got := extractVerb(tc.method); got != tc.want {
			t.Fatalf("extractVerb(%q) = %q, want %q", tc.method, got, tc.want)
		}
	}
}

func TestClassifyMethodKnown(t *testing.T) {
	tests := []struct {
		method string
		want   OpLevel
	}{
		{method: "conversations.list", want: OpRead},
		{method: "users.info", want: OpRead},
		{method: "search.messages", want: OpRead},
		{method: "search.files", want: OpRead},
		{method: "search.all", want: OpRead},
		{method: "search.unknown", want: OpWrite},
		{method: "chat.postMessage", want: OpWrite},
		{method: "files.uploadV2", want: OpWrite},
		{method: "chat.delete", want: OpDanger},
		{method: "conversations.archive", want: OpDanger},
	}

	for _, tc := range tests {
		if got := ClassifyMethod(tc.method); got != tc.want {
			t.Fatalf("ClassifyMethod(%q) = %v, want %v", tc.method, got, tc.want)
		}
	}
}

func TestClassifyMethodFallbackWrite(t *testing.T) {
	if got := ClassifyMethod("foo.barBaz"); got != OpWrite {
		t.Fatalf("ClassifyMethod fallback = %v, want %v", got, OpWrite)
	}
}

func TestClassifyMethodOverride(t *testing.T) {
	if got := ClassifyMethod("users.lookupByEmail"); got != OpRead {
		t.Fatalf("ClassifyMethod override = %v, want %v", got, OpRead)
	}
}
