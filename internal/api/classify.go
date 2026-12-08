package api

import (
	"strings"
	"unicode"
)

type OpLevel int

const (
	OpRead OpLevel = iota
	OpWrite
	OpDanger
)

var readTokens = map[string]struct{}{
	"access":  {},
	"connect": {},
	"counts":  {},
	"get":     {},
	"history": {},
	"info":    {},
	"list":    {},
	"members": {},
	"perma":   {},
	"read":    {},
	"replies": {},
	"search":  {},
	"teams":   {},
	"test":    {},
}

var writeTokens = map[string]struct{}{
	"add":      {},
	"approve":  {},
	"assign":   {},
	"complete": {},
	"create":   {},
	"deny":     {},
	"disable":  {},
	"edit":     {},
	"enable":   {},
	"end":      {},
	"invite":   {},
	"join":     {},
	"mark":     {},
	"open":     {},
	"pin":      {},
	"post":     {},
	"rename":   {},
	"schedule": {},
	"send":     {},
	"set":      {},
	"snooze":   {},
	"unpin":    {},
	"update":   {},
	"upload":   {},
}

var dangerTokens = map[string]struct{}{
	"archive":   {},
	"close":     {},
	"delete":    {},
	"destroy":   {},
	"discard":   {},
	"kick":      {},
	"leave":     {},
	"purge":     {},
	"remove":    {},
	"reset":     {},
	"revoke":    {},
	"uninstall": {},
}

var methodOverrides = map[string]OpLevel{
	"users.lookupbyemail": OpRead,
	"search.messages":     OpRead,
	"search.files":        OpRead,
	"search.all":          OpRead,
}

func ClassifyMethod(method string) OpLevel {
	normalized := strings.ToLower(strings.TrimSpace(method))
	if normalized == "" {
		return OpWrite
	}

	if level, ok := methodOverrides[normalized]; ok {
		return level
	}

	last := lastSegment(normalized)
	verb := extractVerb(method)

	if hasClassificationToken(verb, last, dangerTokens) {
		return OpDanger
	}
	if hasClassificationToken(verb, last, readTokens) {
		return OpRead
	}
	if hasClassificationToken(verb, last, writeTokens) {
		return OpWrite
	}

	return OpWrite
}

func lastSegment(method string) string {
	parts := strings.Split(strings.TrimSpace(strings.ToLower(method)), ".")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func extractVerb(method string) string {
	parts := strings.Split(strings.TrimSpace(method), ".")
	if len(parts) == 0 {
		return ""
	}
	segment := parts[len(parts)-1]
	if segment == "" {
		return ""
	}

	for i, r := range segment {
		if unicode.IsUpper(r) {
			if i == 0 {
				return strings.ToLower(segment)
			}
			return strings.ToLower(segment[:i])
		}
	}

	return strings.ToLower(segment)
}

func hasClassificationToken(verb string, segment string, tokens map[string]struct{}) bool {
	if _, ok := tokens[verb]; ok {
		return true
	}
	for token := range tokens {
		if strings.HasPrefix(segment, token) {
			return true
		}
	}
	return false
}
