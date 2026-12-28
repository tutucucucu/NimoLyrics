package bot

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/lyrics"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}
func clean(s string) string {
	return strings.NewReplacer("\x60", "’", "@", "＠", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]").Replace(s)
}
func stampTime(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	return fmt.Sprintf("%d:%02d", ms/60000, (ms/1000)%60)
}
func artURL(s string) string {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return s
}

func displayTrackTitle(t lavalink.Info) string {
	title := strings.TrimSpace(t.Title)
	if title != "" && !strings.EqualFold(title, "unknown") {
		return title
	}
	if t.Identifier != "" {
		return "Track " + t.Identifier
	}
	return "Track metadata unavailable"
}

func displayTrackArtist(t lavalink.Info) string {
	artist := strings.TrimSpace(t.Author)
	if artist == "" || strings.EqualFold(artist, "unknown") {
		return "Artist unavailable"
	}
	return artist
}

func trackAddedEmbed(item player.Item, count, position int, startsNow bool) *discordgo.MessageEmbed {
	t := item.Track.Info
	placement := fmt.Sprintf("#%d in queue", position)
	if startsNow {
		placement = "Playing now"
	}
	duration := stampTime(t.Length)
	if t.IsStream {
		duration = "Live"
	}
	e := &discordgo.MessageEmbed{
		Title:       "Track added",
		Description: "**" + clip(clean(displayTrackTitle(t)), 180) + "**\n" + clip(clean(displayTrackArtist(t)), 120),
		Color:       0x8065e9,
		Footer:      sourceBrand(t.SourceName, item.SearchProvider),
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Duration", Value: duration, Inline: true},
			{Name: "Position", Value: placement, Inline: true},
			{Name: "Requested by", Value: clip(clean(item.Requester), 100), Inline: true},
		},
	}
	if count > 1 {
		e.Title = fmt.Sprintf("%d tracks added", count)
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Tracks", Value: fmt.Sprintf("First track shown · %d more added", count-1)})
	}
	if artwork := artURL(t.ArtworkURL); artwork != "" {
		e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: artwork}
	}
	return e
}

func controls(p *player.Player) []discordgo.MessageComponent {
	disabled := func(id string) bool {
		return p.Current == nil && id != "queue" && !(id == "previous" && len(p.History) > 0)
	}
	btn := func(id, label string, style discordgo.ButtonStyle) discordgo.MessageComponent {
		return discordgo.Button{CustomID: "nimo:" + id, Label: label, Style: style, Disabled: disabled(id)}
	}
	loopStyle := discordgo.SecondaryButton
	if p.Loop == "track" || p.Loop == "queue" {
		loopStyle = discordgo.PrimaryButton
	}
	pause := "Pause"
	if p.Paused {
		pause = "Resume"
	}
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{btn("previous", "Previous", discordgo.SecondaryButton), btn("pause", pause, discordgo.PrimaryButton), btn("skip", "Skip", discordgo.SecondaryButton), btn("stop", "Stop", discordgo.DangerButton)}},
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{btn("shuffle", "Shuffle", discordgo.SecondaryButton), btn("loop", "Loop", loopStyle), btn("lyrics", "Lyrics", discordgo.SecondaryButton), btn("queue", "Queue", discordgo.SecondaryButton)}},
	}
}
func playerEmbed(p *player.Player) *discordgo.MessageEmbed {
	e := &discordgo.MessageEmbed{Title: "NimoLyrics • Music player", Color: 0x8065e9}
	if p.Current == nil {
		e.Description = "Nothing is playing."
		e.Fields = []*discordgo.MessageEmbedField{
			{Name: "Queue", Value: fmt.Sprint(len(p.Queue)), Inline: true},
			{Name: "Loop", Value: p.Loop, Inline: true},
			{Name: "Status", Value: "Idle", Inline: true},
		}
		return e
	}
	t := p.Current.Track.Info
	e.Footer = sourceBrand(t.SourceName, p.Current.SearchProvider)
	pos := p.PositionNow(time.Now())
	bar := "━━━━━━━━━━━━"
	if t.Length > 0 && !t.IsStream {
		n := int(pos * 12 / t.Length)
		if n > 12 {
			n = 12
		}
		if n < 0 {
			n = 0
		}
		bar = strings.Repeat("━", n) + "●" + strings.Repeat("─", 12-n)
	}
	duration := stampTime(t.Length)
	if t.IsStream {
		duration = "LIVE"
	}
	e.Description = "**" + clip(clean(displayTrackTitle(t)), 180) + "**\n" + clip(clean(displayTrackArtist(t)), 120) + "\n\n" + bar + "\n" + stampTime(pos) + " / " + duration
	if a := artURL(t.ArtworkURL); a != "" {
		e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: a}
	}
	status := "Off"
	if p.Autoplay {
		status = "On"
	}
	state := "Playing"
	if p.Paused {
		state = "Paused"
	} else if p.PendingEnd != "" {
		state = "Waiting for next track"
	} else if !t.IsStream && t.Length > 0 && pos >= t.Length {
		state = "Finishing"
	}
	e.Fields = []*discordgo.MessageEmbedField{
		{Name: "Requested by", Value: clip(clean(p.Current.Requester), 100), Inline: true},
		{Name: "Queue", Value: fmt.Sprint(len(p.Queue)), Inline: true},
		{Name: "Autoplay", Value: status, Inline: true}, {Name: "Volume", Value: fmt.Sprintf("%d%%", p.Volume), Inline: true},
		{Name: "Loop", Value: p.Loop, Inline: true}, {Name: "Status", Value: state, Inline: true},
	}
	return e
}
func (b *Bot) renderPlayer(g string, p *player.Player) {
	if p.MessageID == "" || p.TextChannel == "" {
		return
	}
	embeds := []*discordgo.MessageEmbed{playerEmbed(p)}
	components := controls(p)
	edit := discordgo.NewMessageEdit(p.TextChannel, p.MessageID)
	edit.Embeds = &embeds
	edit.Components = &components
	p.PlayerEdit = time.Now()
	if _, e := b.session.ChannelMessageEditComplex(edit); e != nil {
		b.log.Debug("player edit failed", "guild", g)
	}
}
func (b *Bot) sendPlayer(g, ch string, p *player.Player) error {
	msg, e := b.session.ChannelMessageSendComplex(ch, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{playerEmbed(p)}, Components: controls(p), AllowedMentions: &discordgo.MessageAllowedMentions{}})
	if e != nil {
		return e
	}
	// Only the latest player message is kept in sync. Retire the old
	// controls when moving the interface to a new message.
	if p.MessageID != "" && p.TextChannel != "" && p.MessageID != msg.ID {
		edit := discordgo.NewMessageEdit(p.TextChannel, p.MessageID)
		content := "The music player has moved to a newer message."
		emptyEmbeds := []*discordgo.MessageEmbed{}
		emptyComponents := []discordgo.MessageComponent{}
		edit.Content, edit.Embeds, edit.Components = &content, &emptyEmbeds, &emptyComponents
		_, _ = b.session.ChannelMessageEditComplex(edit)
	}
	p.TextChannel = ch
	p.MessageID = msg.ID
	p.PlayerEdit = time.Now()
	return nil
}
func queueText(p *player.Player) string {
	if len(p.Queue) == 0 {
		return "The queue is empty."
	}
	var s strings.Builder
	for i, t := range p.Queue {
		if i >= 15 {
			fmt.Fprintf(&s, "… and %d more", len(p.Queue)-i)
			break
		}
		fmt.Fprintf(&s, "%d. %s — %s\n", i+1, clip(clean(displayTrackTitle(t.Track.Info)), 80), clip(clean(displayTrackArtist(t.Track.Info)), 50))
	}
	return s.String()
}
func plainPages(d *lyrics.Document) []string {
	var text strings.Builder
	for _, l := range d.Lines {
		text.WriteString(clean(l.Text) + "\n")
	}
	r := []rune(text.String())
	var pages []string
	for len(r) > 3000 {
		pages = append(pages, string(r[:3000]))
		r = r[3000:]
	}
	if len(r) > 0 {
		pages = append(pages, string(r))
	}
	return pages
}

const lyricLinesPerPage = 5

// lyricBlock keeps the displayed text unchanged until the next group starts.
func lyricBlock(active int) int {
	if active < 0 {
		return 0
	}
	return active / lyricLinesPerPage
}

func lyricEmbed(d *lyrics.Document, index int) *discordgo.MessageEmbed {
	e := &discordgo.MessageEmbed{Title: "NimoLyrics • Lyrics", Color: 0xa187ff}
	var s strings.Builder
	if d.Precision == lyrics.Plain {
		pages := plainPages(d)
		if index >= 0 && index < len(pages) {
			s.WriteString(pages[index])
			e.Title = fmt.Sprintf("NimoLyrics • Lyrics %d/%d", index+1, len(pages))
		}
	} else {
		lo := index * lyricLinesPerPage
		hi := lo + lyricLinesPerPage
		if hi > len(d.Lines) {
			hi = len(d.Lines)
		}
		for i := lo; i < hi; i++ {
			line := clean(d.Lines[i].Text)
			s.WriteString(line + "\n")
		}
	}
	e.Description = clip(s.String(), 3700)
	credit := "[" + clean(d.Provider) + "](" + d.SourceURL + ")"
	if d.SourceURL == "" {
		credit = clean(d.Provider)
	}
	if d.Provider == string(lyrics.Unison) {
		credit = "[Lyrics from Unison](" + d.SourceURL + ")"
		for _, c := range d.Credits {
			credit += " · [" + clip(clean(c.Name), 40) + "](" + c.URL + ")"
		}
	}
	if d.SourceURL != "" {
		e.Fields = []*discordgo.MessageEmbedField{{Name: "Credits", Value: clip(credit, 1000)}}
	}
	return e
}
func (b *Bot) clearLyricsMessage(p *player.Player, message string) {
	edit := discordgo.NewMessageEdit(p.LyricsChannel, p.LyricsMessage)
	emptyEmbeds := []*discordgo.MessageEmbed{}
	emptyComponents := []discordgo.MessageComponent{}
	edit.Content = &message
	edit.Embeds = &emptyEmbeds
	edit.Components = &emptyComponents
	_, _ = b.session.ChannelMessageEditComplex(edit)
}

// An explicit guild denial overrides both the operator allowlist and supplied text.
func (b *Bot) lyricsPermission(ctx context.Context, guild, key string) (allowed, denied bool, err error) {
	allowed, found, err := b.lyricStore.LyricsPermission(ctx, guild, key)
	if err != nil {
		return false, false, err
	}
	if found {
		return allowed, !allowed, nil
	}
	return b.cfg.LyricsCatalogAuthorized || b.cfg.LyricsRights[key], false, nil
}

// openLyrics is shared by the slash command and the player button. The caller
// holds the player lock. Repeated requests reuse the guild's active session.
func (b *Bot) openLyrics(g, channel string, p *player.Player) string {
	if !p.LyricsActive || p.LyricsChannel == "" {
		p.LyricsChannel = channel
		p.LyricsMessage = ""
		p.LyricEdit = time.Time{}
	}
	p.LyricsActive = true
	if p.Lyrics != nil {
		b.renderLyrics(g, p, time.Now())
		return "Lyrics are already open."
	}
	if p.LyricLoading {
		return "Lyrics search is already running."
	}
	b.startLyrics(g, p)
	return "Searching for lyrics…"
}

// startLyrics is called with the player locked. Both the button and command
// use this worker, and track transitions cancel it through InvalidateLyrics.
func (b *Bot) startLyrics(g string, p *player.Player) {
	if p.Current == nil || p.PendingEnd != "" || p.LyricLoading || p.Lyrics != nil {
		return
	}
	ctx, cancel := context.WithTimeout(b.ctx, 30*time.Second)
	p.LyricGeneration++
	generation := p.LyricGeneration
	p.LyricCancel = cancel
	p.LyricLoading = true
	p.LyricTried = true
	go b.loadLyrics(ctx, cancel, g, p.Current.Track, generation)
}

func (b *Bot) loadLyrics(ctx context.Context, cancel context.CancelFunc, g string, t lavalink.Track, generation uint64) {
	defer cancel()
	key := player.Key(t)
	var doc lyrics.Document
	var err error
	allowed, denied, e := b.lyricsPermission(ctx, g, key)
	var supplied string
	if e == nil && !denied {
		supplied, e = b.lyricStore.ProvidedLyrics(ctx, g+":"+key)
	}
	reason := "No matching lyrics were found from the configured providers."
	if e == nil && !denied && supplied != "" {
		doc, err = lyrics.Parse(supplied, t.Info.Length)
		doc.Provider = "User-provided"
	} else if e == nil && allowed {
		doc, err = b.lyrics.Fetch(ctx, lyrics.Query{Title: t.Info.Title, Artist: t.Info.Author, Album: t.Info.Album, Duration: t.Info.Length, Key: key}, true)
	} else {
		err = fmt.Errorf("lyrics not authorized")
		reason = "Lyrics are unavailable for this track. The bot operator can configure licensed lyrics sources."
	}
	if e != nil {
		err = e
		reason = "Lyrics storage is temporarily unavailable."
	} else if !denied && supplied == "" && allowed {
		enabled := false
		for _, on := range b.lyrics.Enabled {
			enabled = enabled || on
		}
		if !enabled {
			reason = "Lyrics providers are disabled. Ask the bot operator to configure them."
		}
	}
	p := b.players.Get(g)
	p.Mu.Lock()
	defer p.Mu.Unlock()
	if p.Current == nil || p.LyricGeneration != generation || player.Key(p.Current.Track) != key {
		return
	}
	p.LyricCancel = nil
	p.LyricLoading = false
	if !p.LyricsActive {
		return
	}
	// Recheck after the network request in case permission changed while fetching.
	_, revoked, permissionErr := b.lyricsPermission(ctx, g, key)
	if revoked || permissionErr != nil {
		err = fmt.Errorf("lyrics permission unavailable")
		reason = "Lyrics permission is unavailable for this track."
	}
	if err != nil || len(doc.Lines) == 0 {
		b.log.Debug("lyrics unavailable", "guild", g)
		if p.LyricsActive && p.LyricsMessage == "" {
			if msg, e := b.session.ChannelMessageSend(p.LyricsChannel, reason); e == nil {
				p.LyricsMessage = msg.ID
			}
		} else if p.LyricsActive {
			b.clearLyricsMessage(p, reason)
		}
		return
	}
	p.Lyrics = &doc
	p.LyricIndex = -2
	b.renderLyrics(g, p, time.Now())
}
func (b *Bot) renderLyrics(g string, p *player.Player, now time.Time) {
	if p.Lyrics == nil || p.Current == nil {
		return
	}
	idx := lyricBlock(lyrics.Active(p.Lyrics.Lines, p.PositionNow(now)))
	var components []discordgo.MessageComponent
	if p.Lyrics.Precision == lyrics.Plain {
		idx = p.LyricPage
		if idx == p.LyricIndex {
			return
		}
		pages := len(plainPages(p.Lyrics))
		if pages > 1 {
			components = []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{CustomID: "nimo:lyricprev", Label: "Previous page", Style: discordgo.SecondaryButton, Disabled: idx == 0},
				discordgo.Button{CustomID: "nimo:lyricnext", Label: "Next page", Style: discordgo.SecondaryButton, Disabled: idx >= pages-1},
			}}}
		}
	}
	if idx == p.LyricIndex || now.Sub(p.LyricEdit) < 4*time.Second {
		return
	}
	embeds := []*discordgo.MessageEmbed{lyricEmbed(p.Lyrics, idx)}
	if p.LyricsMessage == "" {
		msg, e := b.session.ChannelMessageSendComplex(p.LyricsChannel, &discordgo.MessageSend{Embeds: embeds, Components: components, AllowedMentions: &discordgo.MessageAllowedMentions{}})
		if e != nil {
			return
		}
		p.LyricsMessage = msg.ID
	} else {
		edit := discordgo.NewMessageEdit(p.LyricsChannel, p.LyricsMessage)
		edit.Embeds = &embeds
		empty := ""
		edit.Content = &empty
		edit.Components = &components
		if _, e := b.session.ChannelMessageEditComplex(edit); e != nil {
			return
		}
	}
	p.LyricIndex = idx
	p.LyricEdit = now
}
