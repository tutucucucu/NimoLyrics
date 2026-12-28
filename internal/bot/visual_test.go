package bot

import (
	"errors"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/nimolyrics/nimolyrics/internal/lyrics"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

func TestPlayerControlLabels(t *testing.T) {
	p := player.New()
	p.Current = &player.Item{}
	labels := map[string]string{
		"nimo:previous": "Previous", "nimo:pause": "Pause", "nimo:skip": "Skip",
		"nimo:stop": "Stop", "nimo:shuffle": "Shuffle", "nimo:loop": "Loop",
		"nimo:lyrics": "Lyrics", "nimo:queue": "Queue",
	}
	for _, row := range controls(p) {
		for _, component := range row.(discordgo.ActionsRow).Components {
			button := component.(discordgo.Button)
			if button.Label != labels[button.CustomID] || button.Emoji != nil {
				t.Fatalf("unexpected label for %s", button.CustomID)
			}
			delete(labels, button.CustomID)
		}
	}
	if len(labels) != 0 {
		t.Fatal("missing controls", labels)
	}
	p.Paused = true
	pause := controls(p)[0].(discordgo.ActionsRow).Components[1].(discordgo.Button)
	if pause.Label != "Resume" {
		t.Fatal("paused player must show Resume")
	}
	p.Paused = false
	for _, tc := range []struct {
		loop  string
		style discordgo.ButtonStyle
	}{
		{"off", discordgo.SecondaryButton},
		{"track", discordgo.PrimaryButton},
		{"queue", discordgo.PrimaryButton},
	} {
		p.Loop = tc.loop
		row := controls(p)[1].(discordgo.ActionsRow)
		shuffle := row.Components[0].(discordgo.Button)
		loop := row.Components[1].(discordgo.Button)
		if shuffle.CustomID != "nimo:shuffle" || shuffle.Label != "Shuffle" || shuffle.Emoji != nil ||
			loop.CustomID != "nimo:loop" || loop.Label != "Loop" || loop.Emoji != nil || loop.Style != tc.style {
			t.Fatalf("unexpected controls for loop %q", tc.loop)
		}
	}
}

func TestLyricRendering(t *testing.T) {
	d := lyrics.Document{Precision: lyrics.LineSync, Provider: "Unison", SourceURL: "https://unison.betterlyrics.org/song/abc", Credits: []lyrics.Credit{{Name: "Writer", URL: "https://unison.betterlyrics.org/curator/id"}}, Lines: []lyrics.Line{{Text: "Paper sails"}, {Text: "Lantern glows"}}}
	e := lyricEmbed(&d, 0)
	if !strings.Contains(e.Description, "Lantern glows") || len(e.Fields) != 1 || !strings.Contains(e.Fields[0].Value, "Writer") {
		t.Fatal(e)
	}
	d.Precision = lyrics.Plain
	d.Lines = []lyrics.Line{{Text: strings.Repeat("a", 6001)}}
	if len(plainPages(&d)) != 3 {
		t.Fatal("plain pagination failed")
	}
}

func TestLyricsAdvanceInFiveLineBlocks(t *testing.T) {
	d := lyrics.Document{Precision: lyrics.LineSync}
	for i := 0; i < 12; i++ {
		d.Lines = append(d.Lines, lyrics.Line{Text: string(rune('A' + i)), Start: int64(i * 1000)})
	}
	for _, tc := range []struct {
		pos          int64
		block        int
		want, absent string
	}{
		{-1, 0, "A", "F"},
		{4999, 0, "E", "F"},
		{5000, 1, "F", "A"},
		{9999, 1, "J", "K"},
		{10000, 2, "K", "J"},
		{2000, 0, "A", "F"},
	} {
		block := lyricBlock(lyrics.Active(d.Lines, tc.pos))
		if block != tc.block {
			t.Fatalf("position %d: block %d, want %d", tc.pos, block, tc.block)
		}
		e := lyricEmbed(&d, block)
		if !strings.Contains(e.Description, tc.want) || strings.Contains(e.Description, tc.absent) ||
			strings.Count(e.Description, "\n") > lyricLinesPerPage {
			t.Fatalf("position %d: unexpected block %q", tc.pos, e.Description)
		}
	}
}
func TestErrorsDoNotExposeSecrets(t *testing.T) {
	if strings.Contains(publicError(errors.New("password=secret")), "secret") {
		t.Fatal("secret exposed")
	}
}
