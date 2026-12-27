package bot

import (
	"errors"
	"strings"
	"testing"

	"github.com/nimolyrics/nimolyrics/internal/lyrics"
)

func TestLyricRendering(t *testing.T) {
	d := lyrics.Document{Precision: lyrics.LineSync, Provider: "Unison", SourceURL: "https://unison.betterlyrics.org/song/abc", Credits: []lyrics.Credit{{Name: "Writer", URL: "https://unison.betterlyrics.org/curator/id"}}, Lines: []lyrics.Line{{Text: "Paper sails"}, {Text: "Lantern glows"}}}
	e := lyricEmbed(&d, 1)
	if !strings.Contains(e.Description, "▶ **Lantern glows**") || len(e.Fields) != 1 || !strings.Contains(e.Fields[0].Value, "Writer") {
		t.Fatal(e)
	}
	d.Precision = lyrics.Plain
	d.Lines = []lyrics.Line{{Text: strings.Repeat("a", 6001)}}
	if len(plainPages(&d)) != 3 {
		t.Fatal("plain pagination failed")
	}
}
func TestErrorsDoNotExposeSecrets(t *testing.T) {
	if strings.Contains(publicError(errors.New("password=secret")), "secret") {
		t.Fatal("secret exposed")
	}
}
