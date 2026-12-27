package config

import "testing"

func TestLyricsCatalogAuthorization(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "fixture")
	t.Setenv("DATABASE_URL", "postgres://fixture")
	t.Setenv("LAVALINK_URLS", "https://node.example.org")
	t.Setenv("LAVALINK_PASSWORDS", "fixture")
	t.Setenv("LYRICS_CATALOG_AUTHORIZED", "false")
	c, err := Load()
	if err != nil || c.LyricsCatalogAuthorized {
		t.Fatal("catalog access should be disabled", err)
	}
	t.Setenv("LYRICS_CATALOG_AUTHORIZED", "true")
	c, err = Load()
	if err != nil || !c.LyricsCatalogAuthorized {
		t.Fatal("catalog access should be enabled", err)
	}
	t.Setenv("LYRICS_CATALOG_AUTHORIZED", "invalid")
	if _, err = Load(); err == nil {
		t.Fatal("invalid catalog authorization must be rejected")
	}
}

func TestLavalinkTransportOptIn(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "fixture")
	t.Setenv("DATABASE_URL", "postgres://fixture")
	t.Setenv("LAVALINK_URLS", "http://node.example.org:4000")
	t.Setenv("LAVALINK_PASSWORDS", "fixture")
	t.Setenv("ALLOW_INSECURE_LAVALINK", "false")
	if _, err := Load(); err == nil {
		t.Fatal("HTTP must be rejected by default")
	}
	t.Setenv("ALLOW_INSECURE_LAVALINK", "true")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLOW_INSECURE_LAVALINK", "invalid")
	if _, err := Load(); err == nil {
		t.Fatal("invalid opt-in must be rejected")
	}
}

func TestIdentifierRestrictions(t *testing.T) {
	c := Config{AudioHosts: map[string]bool{"audio.example.org": true}, SearchPrefix: "testsearch:"}
	for _, s := range []string{"http://audio.example.org/a", "https://127.0.0.1/a", "file:///tmp/a", "https://audio.example.org.evil.test/a", "https://user@audio.example.org/a", "ytsearch:secret"} {
		if _, e := c.Identifier(s); e == nil {
			t.Errorf("accepted %s", s)
		}
	}
	if v, e := c.Identifier("https://audio.example.org/a"); e != nil || v == "" {
		t.Fatal(v, e)
	}
	if v, e := c.Identifier("original fixture"); e != nil || v != "testsearch:original fixture" {
		t.Fatal(v, e)
	}
}

func TestMusicServiceLinks(t *testing.T) {
	c := Config{AudioHosts: map[string]bool{
		"open.spotify.com": true, "music.apple.com": true,
		"music.youtube.com": true, "www.youtube.com": true, "youtu.be": true,
	}, SearchPrefix: "ytmsearch:"}
	for _, link := range []string{
		"https://open.spotify.com/track/fixture",
		"https://music.apple.com/us/album/fixture/123",
		"https://music.youtube.com/watch?v=fixture",
		"https://www.youtube.com/watch?v=fixture",
		"https://youtu.be/fixture",
	} {
		if got, err := c.Identifier(link); err != nil || got != link {
			t.Errorf("link %q: %q, %v", link, got, err)
		}
	}
	for _, link := range []string{"https://open.spotify.com.evil.test/track/x", "https://music.apple.com@127.0.0.1/x", "http://music.youtube.com/watch?v=x"} {
		if _, err := c.Identifier(link); err == nil {
			t.Errorf("accepted unsafe link %q", link)
		}
	}
	if got, err := c.Identifier("original fixture"); err != nil || got != "ytmsearch:original fixture" {
		t.Fatal(got, err)
	}
}
