// Package notify raises desktop notifications for chat lines that match a
// keyword, and provides the (platform-independent) matching logic. Delivery
// uses beeep, which maps to a native toast on Windows.
package notify

import (
	"strings"

	"github.com/gen2brain/beeep"
)

// Match reports whether text contains any of the keywords, case-insensitively.
// Empty keywords are ignored; with no keywords nothing matches.
func Match(text string, keywords []string) bool {
	lower := strings.ToLower(text)
	for _, kw := range keywords {
		kw = strings.TrimSpace(strings.ToLower(kw))
		if kw != "" && strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// Send shows a desktop notification.
func Send(title, message string) error {
	return beeep.Notify(title, message, nil)
}
