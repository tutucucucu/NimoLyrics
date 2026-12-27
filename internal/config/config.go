package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Node struct{ URL, Password string }
type Config struct {
	Token, GuildID, DatabaseURL, SearchPrefix, Port, LogLevel string
	Nodes                                                     []Node
	AudioHosts                                                map[string]bool
	LyricsEnabled                                             bool
	LyricsProviders                                           map[string]bool
	LyricsRights                                              map[string]bool
	LyricsCatalogAuthorized                                   bool
	BetterKey                                                 string
	IdleTimeout                                               time.Duration
}

func list(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func Load() (Config, error) {
	c := Config{Token: os.Getenv("DISCORD_TOKEN"), GuildID: os.Getenv("DISCORD_GUILD_ID"), DatabaseURL: os.Getenv("DATABASE_URL"), SearchPrefix: os.Getenv("LAVALINK_SEARCH_PREFIX"), Port: os.Getenv("PORT"), LogLevel: os.Getenv("LOG_LEVEL"), AudioHosts: map[string]bool{}, IdleTimeout: 5 * time.Minute}
	c.LyricsProviders = map[string]bool{}
	c.LyricsRights = map[string]bool{}
	if v := os.Getenv("LYRICS_CATALOG_AUTHORIZED"); v != "" {
		var err error
		c.LyricsCatalogAuthorized, err = strconv.ParseBool(v)
		if err != nil {
			return c, errors.New("invalid LYRICS_CATALOG_AUTHORIZED")
		}
	}
	c.BetterKey = os.Getenv("BETTER_LYRICS_API_KEY")
	for _, p := range list(os.Getenv("LYRICS_PROVIDERS")) {
		switch p {
		case "better", "qq", "lrclib":
			c.LyricsProviders[p] = true
		case "unison":
			if os.Getenv("UNISON_ELIGIBLE") != "true" {
				return c, errors.New("Unison requires confirmed license eligibility")
			}
			c.LyricsProviders[p] = true
		default:
			return c, errors.New("unknown lyrics provider")
		}
	}
	for _, k := range list(os.Getenv("LYRICS_AUTHORIZED_TRACKS")) {
		if k != "" {
			c.LyricsRights[k] = true
		}
	}
	if c.Token == "" || c.DatabaseURL == "" {
		return c, errors.New("DISCORD_TOKEN and DATABASE_URL are required")
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	p, e := strconv.Atoi(c.Port)
	if e != nil || p < 1 || p > 65535 {
		return c, errors.New("invalid PORT")
	}
	if v := os.Getenv("IDLE_TIMEOUT"); v != "" {
		d, e := time.ParseDuration(v)
		if e != nil || d < time.Second {
			return c, errors.New("invalid IDLE_TIMEOUT")
		}
		c.IdleTimeout = d
	}
	if v := os.Getenv("LRCLIB_ENABLED"); v != "" {
		b, e := strconv.ParseBool(v)
		if e != nil {
			return c, errors.New("invalid LRCLIB_ENABLED")
		}
		c.LyricsEnabled = b
	}
	urls, pws := list(os.Getenv("LAVALINK_URLS")), list(os.Getenv("LAVALINK_PASSWORDS"))
	allowHTTP := false
	if v := os.Getenv("ALLOW_INSECURE_LAVALINK"); v != "" {
		var err error
		allowHTTP, err = strconv.ParseBool(v)
		if err != nil {
			return c, errors.New("invalid ALLOW_INSECURE_LAVALINK")
		}
	}
	if len(urls) == 0 || len(urls) != len(pws) {
		return c, errors.New("Lavalink URLs and passwords must be paired")
	}
	for i, s := range urls {
		u, e := url.Parse(s)
		if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && (allowHTTP || u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) || pws[i] == "" {
			return c, fmt.Errorf("invalid Lavalink node %d (HTTPS required unless HTTP is explicitly enabled)", i+1)
		}
		c.Nodes = append(c.Nodes, Node{strings.TrimRight(s, "/"), pws[i]})
	}
	for _, h := range list(os.Getenv("AUDIO_ALLOWED_HOSTS")) {
		if h == "" || strings.ContainsAny(h, "/:@*") {
			return c, errors.New("invalid audio hostname")
		}
		c.AudioHosts[strings.ToLower(h)] = true
	}
	if c.SearchPrefix != "" && (len(c.SearchPrefix) > 32 || !strings.HasSuffix(c.SearchPrefix, ":") || strings.ContainsAny(c.SearchPrefix, " /\\")) {
		return c, errors.New("invalid search prefix")
	}
	return c, nil
}

// Identifier accepts only explicitly configured HTTPS audio hosts or a configured search source.
func (c Config) Identifier(input string) (string, error) {
	s := strings.TrimSpace(input)
	if s == "" || len(s) > 1000 {
		return "", errors.New("invalid track query")
	}
	if strings.Contains(s, "://") {
		u, e := url.Parse(s)
		if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || !c.AudioHosts[strings.ToLower(u.Hostname())] {
			return "", errors.New("audio host is not authorized")
		}
		return s, nil
	}
	if c.SearchPrefix == "" || strings.Contains(s, ":") {
		return "", errors.New("search is disabled; provide an authorized audio URL")
	}
	return c.SearchPrefix + s, nil
}
