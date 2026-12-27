package config

import "testing"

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
