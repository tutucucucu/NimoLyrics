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

func TestSafePlaybackDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		message, cause string
		want           int
	}{
		{"HTTP 403 https://example.test/?token=secret", "", 403},
		{"", "HTTP/1.1 429 Too many requests", 429},
		{"status code: 502", "", 502},
		{"unknown secret", "", 0},
	} {
		if got := diagnosticHTTPStatus(tc.message, tc.cause); got != tc.want {
			t.Errorf("status = %d, want %d", got, tc.want)
		}
	}
	if diagnosticSource("https://example.test/?token=secret") != "other" ||
		diagnosticSeverity("secret") != "unknown" {
		t.Fatal("untrusted diagnostic value was not filtered")
	}
}
