package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/nimolyrics/nimolyrics/internal/commands"
	"github.com/nimolyrics/nimolyrics/internal/database"
	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

type options map[string]*discordgo.ApplicationCommandInteractionDataOption

func (o options) text(k string) string {
	if v := o[k]; v != nil {
		if s, ok := v.Value.(string); ok {
			return s
		}
	}
	return ""
}
func (o options) num(k string) int {
	if v := o[k]; v != nil {
		if n, ok := v.Value.(float64); ok {
			return int(n)
		}
		if n, ok := v.Value.(int64); ok {
			return int(n)
		}
	}
	return 0
}
func (o options) boolean(k string) bool {
	if v := o[k]; v != nil {
		b, _ := v.Value.(bool)
		return b
	}
	return false
}
func (o options) has(k string) bool { return o[k] != nil }
func (b *Bot) interaction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	var name string
	opts := options{}
	var data discordgo.ApplicationCommandInteractionData
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		data = i.ApplicationCommandData()
		name = data.Name
		for _, o := range data.Options {
			opts[o.Name] = o
		}
	case discordgo.InteractionMessageComponent:
		id := i.MessageComponentData().CustomID
		if !strings.HasPrefix(id, "nimo:") {
			return
		}
		name = strings.TrimPrefix(id, "nimo:")
	default:
		return
	}
	// Acknowledge before any network or database operation.
	if e := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseDeferredChannelMessageWithSource, Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral}}); e != nil {
		return
	}
	ctx, cancel := context.WithTimeout(b.ctx, 35*time.Second)
	defer cancel()
	reply := func(msg string) {
		_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &msg, AllowedMentions: &discordgo.MessageAllowedMentions{}})
	}
	if i.GuildID == "" || i.Member == nil || i.Member.User == nil {
		reply("Use this command in a server.")
		return
	}
	searchRetry := strings.HasPrefix(name, "search:")
	if searchRetry {
		r, ok := b.takeSearch(strings.TrimPrefix(name, "search:"), i.Member.User.ID, i.GuildID)
		values := i.MessageComponentData().Values
		if !ok || len(values) != 1 {
			reply("Pencarian ini sudah kedaluwarsa. Gunakan /play lagi.")
			return
		}
		name = "play"
		if r.insert != 0 {
			opts["insert"] = &discordgo.ApplicationCommandInteractionDataOption{Name: "insert", Type: discordgo.ApplicationCommandOptionInteger, Value: int64(r.insert)}
		}
		for key, value := range map[string]string{"query": r.query, "album": r.album, "filter": values[0]} {
			opts[key] = &discordgo.ApplicationCommandInteractionDataOption{Name: key, Type: discordgo.ApplicationCommandOptionString, Value: value}
		}
	}
	if name == "help" {
		var names []string
		for _, c := range commands.Definitions() {
			names = append(names, "/"+c.Name)
		}
		reply("NimoLyrics\n" + strings.Join(names, " · "))
		return
	}
	g := i.GuildID
	p, e := b.get(ctx, g)
	if e != nil {
		reply("Server storage is unavailable.")
		return
	}
	p.Mu.Lock()
	defer p.Mu.Unlock()
	if i.Type == discordgo.InteractionMessageComponent && !searchRetry {
		expected := p.MessageID
		if name == "lyricprev" || name == "lyricnext" {
			expected = p.LyricsMessage
		}
		if i.Message == nil || expected == "" || i.Message.ID != expected {
			reply("This player message is outdated. Use /nowplaying or /lyrics.")
			return
		}
	}
	user := i.Member.User.ID
	admin := i.Member.Permissions&(1<<5) != 0 || i.Member.Permissions&(1<<3) != 0
	dj := admin || len(p.SettingsRoles) == 0
	skipPrivileged := admin
	for _, r := range i.Member.Roles {
		for _, allowed := range p.SettingsRoles {
			if r == allowed {
				dj = true
				skipPrivileged = true
			}
		}
	}
	vs, voiceErr := s.State.VoiceState(g, user)
	readOnly := name == "queue" || name == "nowplaying" || name == "lyrics" || name == "lyricprev" || name == "lyricnext" || name == "settings" || (name == "playlist" && opts.text("action") != "play")
	if name != "skip" && !readOnly && !dj {
		reply("A configured DJ role is required.")
		return
	}
	if !readOnly && name != "skip" && name != "247" && name != "disconnect" && name != "autoplay" && name != "volume" && (voiceErr != nil || vs.ChannelID == "") {
		reply("Join a voice channel first.")
		return
	}
	if p.VoiceChannel != "" && !readOnly && name != "skip" && name != "disconnect" && (voiceErr != nil || vs.ChannelID != p.VoiceChannel) {
		reply("Join the bot's voice channel first.")
		return
	}
	if name == "disconnect" && p.VoiceChannel != "" && !admin && (voiceErr != nil || vs.ChannelID != p.VoiceChannel) {
		reply("Join the bot's voice channel first.")
		return
	}
	var err error
	message := "Done."
	var responseCard *discordgo.MessageEmbed
	changed := false
	switch name {
	case "play", "insert":
		if name == "insert" {
			if !opts.has("query") {
				err = errors.New("provide an audio query or attachment")
				break
			}
			opts["insert"] = &discordgo.ApplicationCommandInteractionDataOption{Name: "insert", Type: discordgo.ApplicationCommandOptionInteger, Value: int64(1)}
		}
		if !opts.has("query") && !opts.has("audio") {
			if voiceErr != nil || vs.ChannelID == "" {
				err = errors.New("join a voice channel first")
				break
			}
			if p.Current != nil || len(p.Queue) == 0 {
				err = errors.New("provide an audio query or attachment")
				break
			}
			if err = b.ensureVoice(ctx, g, vs.ChannelID, p); err != nil {
				break
			}
			if err = p.Start(ctx, b.ll, g, p.Queue[0], 0); err != nil {
				break
			}
			p.Queue = p.Queue[1:]
			changed = true
			_ = b.sendPlayer(g, i.ChannelID, p)
			message = "Restored the saved queue."
			break
		}
		var id string
		providerID := ""
		if opts.has("audio") {
			if opts.has("query") || data.Resolved == nil {
				err = errors.New("provide an attachment without a query")
				break
			}
			a := data.Resolved.Attachments[opts.text("audio")]
			if a == nil || a.Size > 25<<20 || !(strings.HasPrefix(a.ContentType, "audio/") || strings.HasPrefix(a.ContentType, "video/")) {
				err = errors.New("provide an audio attachment up to 25 MiB")
				break
			}
			id = a.URL
		} else {
			searchConfig := b.cfg
			if isSearchQuery(opts.text("query")) {
				providerID = searchProviderID(b.cfg.SearchPrefix)
				if selected := opts.text("filter"); selected != "" {
					provider, ok := commands.Provider(selected)
					if !ok {
						reply("Unknown search provider.")
						return
					}
					sources, sourceErr := b.ll.Sources(ctx)
					if sourceErr != nil {
						reply("Search sources are temporarily unavailable.")
						return
					}
					supported := false
					for _, source := range sources {
						if source == provider.Source {
							supported = true
						}
					}
					if !supported {
						reply(provider.Name + " is not available on the current node.")
						return
					}
					searchConfig.SearchPrefix, providerID = provider.Prefix, provider.ID
				}
			}
			id, err = searchConfig.Identifier(opts.text("query"))
			if err != nil {
				break
			}
		}
		if voiceErr != nil || vs.ChannelID == "" {
			err = errors.New("join a voice channel first")
			break
		}
		if p.VoiceChannel != "" && p.VoiceChannel != vs.ChannelID {
			err = errors.New("join the bot's voice channel first")
			break
		}
		var tracks []lavalink.Track
		tracks, err = b.ll.Load(ctx, id)
		if err != nil {
			if providerID != "" && isSearchQuery(opts.text("query")) {
				kind, status, severity := "node_request", 0, "unknown"
				var failure *lavalink.LoadError
				var httpErr lavalink.HTTPError
				if errors.As(err, &failure) {
					kind = playbackFailureKind(failure.Message, failure.Cause)
					status = diagnosticHTTPStatus(failure.Message, failure.Cause)
					severity = diagnosticSeverity(failure.Severity)
				} else if errors.As(err, &httpErr) {
					status = httpErr.Status
				}
				b.log.Warn("provider search failed", "provider", providerID, "category", kind, "http_status", status, "severity", severity)
				b.offerSearch(ctx, i, opts, providerID, true)
				return
			}
			break
		}
		if len(tracks) == 0 {
			if !opts.has("audio") && isSearchQuery(opts.text("query")) {
				b.offerSearch(ctx, i, opts, providerID, false)
				return
			}
			err = errors.New("no tracks found")
			break
		}
		if !opts.has("audio") && !strings.Contains(opts.text("query"), "://") && len(tracks) > 1 {
			tracks = tracks[:1]
		}
		if len(tracks) > 200 {
			tracks = tracks[:200]
		}
		if album := opts.text("album"); album != "" {
			for j := range tracks {
				tracks[j].Info.Album = clip(album, 200)
			}
		}
		items := make([]player.Item, 0, len(tracks))
		for _, t := range tracks {
			if t.Encoded != "" {
				items = append(items, player.Item{Track: t, Requester: i.Member.User.Username, RequesterID: user, SearchProvider: providerID})
			}
		}
		if len(items) == 0 {
			err = errors.New("no playable tracks")
			break
		}
		position := len(p.Queue) + 1
		if opts.has("insert") {
			position = opts.num("insert")
		}
		if position < 1 || position > len(p.Queue)+1 {
			err = errors.New("invalid queue position")
			break
		}
		waiting := len(items)
		startsNow := p.Current == nil
		if startsNow {
			waiting--
		}
		if len(p.Queue)+waiting > 200 {
			err = errors.New("queue limit is 200 tracks")
			break
		}
		if err = b.ensureVoice(ctx, g, vs.ChannelID, p); err != nil {
			break
		}
		first, addedCount := items[0], len(items)
		if p.Current == nil {
			err = p.Start(ctx, b.ll, g, items[0], 0)
			if err != nil {
				break
			}
			items = items[1:]
		}
		err = p.Insert(position, items...)
		changed = err == nil
		if err == nil {
			if e := b.sendPlayer(g, i.ChannelID, p); e != nil {
				b.log.Debug("player message failed", "guild", g)
			}
			responseCard = trackAddedEmbed(first, addedCount, position, startsNow)
			message = ""
		}
	case "pause", "resume":
		pause := name == "pause"
		if i.Type == discordgo.InteractionMessageComponent {
			pause = !p.Paused
		}
		err = p.Pause(ctx, b.ll, g, pause)
		changed = err == nil
	case "skip":
		message, changed, err = b.voteSkip(ctx, g, p, user, skipPrivileged)
	case "previous":
		err = p.Previous(ctx, b.ll, g)
		changed = err == nil
	case "stop":
		err = p.Stop(ctx, b.ll, g)
		changed = err == nil
	case "shuffle":
		p.Shuffle()
		changed = true
	case "loop":
		mode := opts.text("mode")
		if mode == "" {
			switch p.Loop {
			case "off":
				mode = "track"
			case "track":
				mode = "queue"
			default:
				mode = "off"
			}
		}
		if mode != "off" && mode != "track" && mode != "queue" {
			err = errors.New("invalid loop mode")
			break
		}
		p.Loop = mode
		changed = true
		message = "Loop: " + mode
	case "seek":
		err = p.Seek(ctx, b.ll, g, int64(opts.num("seconds"))*1000)
		changed = err == nil
	case "volume":
		v := opts.num("percent")
		if v < 0 || v > 200 {
			err = errors.New("volume must be 0–200")
			break
		}
		if p.VoiceChannel != "" {
			err = b.ll.Update(ctx, g, map[string]any{"volume": v})
			if err != nil {
				break
			}
		}
		p.Volume = v
		err = b.saveSettings(ctx, g, p)
		changed = err == nil
	case "remove", "move":
		from := opts.num("position") - 1
		if name == "move" {
			from = opts.num("from") - 1
		}
		to := opts.num("to") - 1
		if from < 0 || from >= len(p.Queue) || (name == "move" && (to < 0 || to >= len(p.Queue))) {
			err = errors.New("invalid queue position")
			break
		}
		item := p.Queue[from]
		p.Queue = append(p.Queue[:from], p.Queue[from+1:]...)
		if name == "move" {
			p.Queue = append(p.Queue, player.Item{})
			copy(p.Queue[to+1:], p.Queue[to:])
			p.Queue[to] = item
		}
		changed = true
	case "clear":
		p.Queue = nil
		changed = true
	case "autoplay":
		enabled := opts.boolean("enabled")
		if p.Autoplay != enabled {
			p.InvalidateAutoplay()
		}
		p.Autoplay = enabled
		err = b.saveSettings(ctx, g, p)
		changed = err == nil
		message = fmt.Sprintf("Autoplay: %t", p.Autoplay)
	case "247":
		p.StayConnected = opts.boolean("enabled")
		err = b.saveSettings(ctx, g, p)
		changed = err == nil
		message = fmt.Sprintf("Stay connected: %t", p.StayConnected)
	case "filter":
		mode := opts.text("mode")
		switch mode {
		case "off", "bass", "nightcore":
		default:
			err = errors.New("invalid filter")
			break
		}
		if err != nil {
			break
		}
		pos := p.PositionNow(time.Now())
		err = b.ll.Update(ctx, g, map[string]any{"filters": player.Filters(mode)})
		if err == nil {
			p.Position = pos
			p.Updated = time.Now()
			p.Filter = mode
			changed = true
		}
	case "queue":
		message = queueText(p)
	case "nowplaying":
		if err = b.sendPlayer(g, i.ChannelID, p); err == nil {
			message = "Player posted."
		}
	case "lyrics":
		if p.Current == nil || p.PendingEnd != "" {
			err = errors.New("nothing is playing")
			break
		}
		if opts.has("text") {
			if !admin && (!dj || len(p.SettingsRoles) == 0) {
				err = errors.New("DJ access required")
				break
			}
			text := opts.text("text")
			if len(text) > 20000 || strings.TrimSpace(text) == "" {
				err = errors.New("lyrics must be 1–20000 bytes")
				break
			}
			err = b.db.PutLyrics(ctx, g+":"+player.Key(p.Current.Track), text, user)
			if err != nil {
				break
			}
			p.InvalidateLyrics()
		}
		message = b.openLyrics(g, i.ChannelID, p)
	case "lyricprev", "lyricnext":
		if p.Lyrics == nil || p.Lyrics.Precision != "plain" {
			err = errors.New("plain lyrics are unavailable")
			break
		}
		if name == "lyricprev" && p.LyricPage > 0 {
			p.LyricPage--
		}
		if name == "lyricnext" && p.LyricPage+1 < len(plainPages(p.Lyrics)) {
			p.LyricPage++
		}
		p.LyricEdit = time.Time{}
		p.LyricIndex = -2
		b.renderLyrics(g, p, time.Now())
	case "playlist":
		action, name := opts.text("action"), strings.TrimSpace(opts.text("name"))
		if action != "list" && (name == "" || len(name) > 80) {
			err = errors.New("provide a playlist name up to 80 bytes")
			break
		}
		switch action {
		case "list":
			var names []string
			names, err = b.db.Playlists(ctx, user)
			message = strings.Join(names, " · ")
			if message == "" {
				message = "No playlists yet."
			}
		case "save":
			items := append([]player.Item(nil), p.Queue...)
			if p.Current != nil {
				items = append([]player.Item{*p.Current}, items...)
			}
			if len(items) > 200 {
				items = items[:200]
			}
			err = b.db.SavePlaylist(ctx, user, name, items)
		case "delete":
			err = b.db.DeletePlaylist(ctx, user, name)
		case "play":
			if !dj {
				err = errors.New("DJ access required")
				break
			}
			var items []player.Item
			items, err = b.db.Playlist(ctx, user, name)
			if err != nil {
				break
			}
			if len(items) == 0 {
				err = errors.New("playlist not found or empty")
				break
			}
			if p.Current == nil {
				err = errors.New("start playback with /play first")
				break
			}
			err = p.Enqueue(items...)
			changed = err == nil
		default:
			err = errors.New("invalid playlist action")
		}
	case "settings":
		if opts.has("dj_role") || opts.has("clear_roles") {
			if !admin {
				err = errors.New("Manage Server permission required")
				break
			}
			if opts.boolean("clear_roles") {
				p.SettingsRoles = nil
			}
			if r := opts.text("dj_role"); r != "" {
				found := false
				for _, v := range p.SettingsRoles {
					if v == r {
						found = true
					}
				}
				if !found {
					p.SettingsRoles = append(p.SettingsRoles, r)
				}
			}
			err = b.saveSettings(ctx, g, p)
		}
		message = fmt.Sprintf("Volume %d%% · Autoplay %t · Stay connected %t · DJ roles %d", p.Volume, p.Autoplay, p.StayConnected, len(p.SettingsRoles))
	case "disconnect":
		b.disconnect(ctx, g, p)
		changed = true
	default:
		err = errors.New("unknown command")
	}
	if err != nil {
		b.log.Debug("command failed", "command", name, "guild", g)
		reply(publicError(err))
		return
	}
	if changed {
		b.persist(ctx, g, p)
		b.renderPlayer(g, p)
	}
	if responseCard != nil {
		embeds := []*discordgo.MessageEmbed{responseCard}
		_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &message, Embeds: &embeds, AllowedMentions: &discordgo.MessageAllowedMentions{}})
		return
	}
	reply(clip(message, 1800))
}

// Only application-authored validation messages may be returned to Discord.
func publicError(err error) string {
	switch err.Error() {
	case "provide an attachment without a query",
		"provide an audio attachment up to 25 MiB",
		"join a voice channel first", "join the bot's voice channel first",
		"provide an audio query or attachment", "no tracks found",
		"no playable tracks", "queue limit is 200 tracks",
		"volume must be 0–200", "invalid queue position",
		"invalid loop mode", "invalid filter", "nothing is playing",
		"invalid seek position", "no previous track",
		"lyrics must be 1–20000 bytes", "plain lyrics are unavailable",
		"voice channel unavailable", "listener information unavailable",
		"provide a playlist name up to 80 bytes",
		"playlist not found or empty", "start playback with /play first",
		"DJ access required", "Manage Server permission required",
		"settings could not be saved", "invalid playlist action",
		"invalid track query", "audio host is not authorized",
		"search is disabled; provide an authorized audio URL":
		return err.Error()
	}
	return "The command could not be completed. Check the bot configuration and try again."
}
func (b *Bot) saveSettings(ctx context.Context, g string, p *player.Player) error {
	if e := b.db.SaveSettings(ctx, g, database.Settings{Volume: p.Volume, Autoplay: p.Autoplay, StayConnected: p.StayConnected, DJRoles: p.SettingsRoles}); e != nil {
		return errors.New("settings could not be saved")
	}
	return nil
}
