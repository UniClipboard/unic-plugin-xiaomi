// Package logic holds pure, SDK-independent business logic for the starter plugin.
// Keeping domain logic separate from plugin.go makes unit testing fast and keeps
// RPC/manifest plumbing isolated at the adapter boundary.
package logic

import (
	"errors"
	"strings"
)

// MaxScanBytes bounds how much text is inspected by the processor to stay well
// within the 200ms processor timeout even on large clipboard entries.
const MaxScanBytes = 64 << 10

// ErrUnknownAction is returned when an unsupported action ID is requested.
var ErrUnknownAction = errors.New("unknown action")

// MatchesKeyword reports whether the bounded prefix of text contains any
// non-empty keyword (case-insensitive).
func MatchesKeyword(text string, keywords []string) bool {
	if text == "" || len(keywords) == 0 {
		return false
	}
	if len(text) > MaxScanBytes {
		text = text[:MaxScanBytes]
	}
	lower := strings.ToLower(text)
	for _, kw := range keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		if strings.Contains(lower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

// TransformText applies one of the starter text Actions.
func TransformText(actionID, text string) (string, error) {
	switch actionID {
	case "trim":
		return strings.TrimSpace(text), nil
	case "upper":
		return strings.ToUpper(text), nil
	default:
		return "", ErrUnknownAction
	}
}
