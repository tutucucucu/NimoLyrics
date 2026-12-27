package bot

import (
	"strings"
	"testing"
)

func TestPlaybackFailureClassification(t *testing.T) {
	for _, tc := range []struct{ message, cause, want string }{
		{"HTTP 403 https://example.test/?token=secret", "", "source_forbidden"},
		{"", "Too many requests (429)", "rate_limited"},
		{"Connection timed out", "", "source_timeout"},
		{"Discord voice websocket closed", "", "voice_connection"},
		{"unrecognized secret", "", "unknown"},
	} {
		got := playbackFailureKind(tc.message, tc.cause)
		if got != tc.want || strings.Contains(playbackFailureMessage(got), "secret") {
			t.Fatalf("classification %q: got %q", tc.want, got)
		}
	}
}
