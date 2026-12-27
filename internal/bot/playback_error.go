package bot

import "strings"

// Keep diagnostics useful without logging URLs, tokens or stack traces from
// third-party source errors.
func playbackFailureKind(message, cause string) string {
	s := strings.ToLower(message + " " + cause)
	switch {
	case strings.Contains(s, "429") || strings.Contains(s, "rate limit") || strings.Contains(s, "too many requests"):
		return "rate_limited"
	case strings.Contains(s, "403") || strings.Contains(s, "forbidden"):
		return "source_forbidden"
	case strings.Contains(s, "401") || strings.Contains(s, "unauthorized"):
		return "source_unauthorized"
	case strings.Contains(s, "not available in your country") || strings.Contains(s, "geo-restrict") || strings.Contains(s, "geoblock"):
		return "region_unavailable"
	case strings.Contains(s, "timed out") || strings.Contains(s, "timeout"):
		return "source_timeout"
	case strings.Contains(s, "voice") || strings.Contains(s, "discord websocket"):
		return "voice_connection"
	case strings.Contains(s, "404") || strings.Contains(s, "not found") || strings.Contains(s, "unavailable"):
		return "source_unavailable"
	default:
		return "unknown"
	}
}

func playbackFailureMessage(kind string) string {
	switch kind {
	case "rate_limited":
		return "The audio source rate-limited Lavalink. Please try again later."
	case "source_forbidden", "source_unauthorized":
		return "The audio source denied Lavalink access. Check the node's authorized source configuration."
	case "region_unavailable", "source_unavailable":
		return "This track is unavailable from the audio source."
	case "source_timeout":
		return "The audio source timed out. Please try again later."
	case "voice_connection":
		return "Lavalink lost the voice connection. Try /disconnect and /play again."
	case "early_end":
		return "Lavalink ended this track before its expected duration. Check the node's source logs."
	case "load_failed":
		return "Lavalink couldn't load this track. Check the node's source logs."
	default:
		return "Lavalink couldn't play this track. The operator can check the playback_failure log for details."
	}
}
