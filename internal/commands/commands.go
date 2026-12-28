package commands

import "github.com/bwmarrin/discordgo"

func str(name, description string, required bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: name, Description: description, Required: required}
}
func integer(name, description string, required bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: name, Description: description, Required: required}
}
func choice(name, description string, values ...string) *discordgo.ApplicationCommandOption {
	o := str(name, description, true)
	for _, v := range values {
		o.Choices = append(o.Choices, &discordgo.ApplicationCommandOptionChoice{Name: v, Value: v})
	}
	return o
}
func Definitions() []*discordgo.ApplicationCommand {
	filter := str("filter", "Choose a search source (optional for links)", false)
	for _, p := range SearchProviders {
		filter.Choices = append(filter.Choices, &discordgo.ApplicationCommandOptionChoice{Name: p.Name, Value: p.ID})
	}
	filter.Required = false
	insert := integer("insert", "Queue position, 1 plays next (default: append)", false)
	minInsert := float64(1)
	insert.MinValue, insert.MaxValue = &minInsert, 201
	type def struct {
		name, desc string
		opts       []*discordgo.ApplicationCommandOption
	}
	defs := []def{
		{"play", "Play an audio attachment, URL or search", []*discordgo.ApplicationCommandOption{filter, str("query", "Audio URL or search", false), insert, {Type: discordgo.ApplicationCommandOptionAttachment, Name: "audio", Description: "Your audio attachment"}, str("album", "Album name for lyrics matching", false)}},
		{"pause", "Pause playback", nil}, {"resume", "Resume playback", nil}, {"skip", "Skip the current track", nil},
		{"previous", "Play the previous track", nil}, {"stop", "Stop playback and clear the queue", nil},
		{"queue", "Show the queue", nil}, {"shuffle", "Shuffle the queue", nil},
		{"loop", "Set repeat mode", []*discordgo.ApplicationCommandOption{choice("mode", "Repeat mode", "off", "track", "queue")}},
		{"seek", "Seek within the current track", []*discordgo.ApplicationCommandOption{integer("seconds", "Position in seconds", true)}},
		{"volume", "Set playback volume from 0 to 200", []*discordgo.ApplicationCommandOption{integer("percent", "Volume percentage", true)}},
		{"remove", "Remove a queued track", []*discordgo.ApplicationCommandOption{integer("position", "Queue position starting at 1", true)}},
		{"move", "Move a queued track", []*discordgo.ApplicationCommandOption{integer("from", "Current position", true), integer("to", "New position", true)}},
		{"clear", "Clear the waiting queue", nil},
		{"autoplay", "Set server autoplay", []*discordgo.ApplicationCommandOption{{Type: discordgo.ApplicationCommandOptionBoolean, Name: "enabled", Description: "Enable autoplay", Required: true}}},
		{"nowplaying", "Show the interactive player", nil},
		{"lyrics", "Show synchronized lyrics or supply licensed lyrics", []*discordgo.ApplicationCommandOption{str("text", "Licensed or original lyrics in LRC or plain text", false)}},
		{"filter", "Set audio filter", []*discordgo.ApplicationCommandOption{choice("mode", "Filter mode", "off", "bass", "nightcore")}},
		{"playlist", "Manage your personal playlists", []*discordgo.ApplicationCommandOption{choice("action", "Playlist action", "list", "save", "play", "delete"), str("name", "Playlist name", false)}},
		{"247", "Set persistent voice connection", []*discordgo.ApplicationCommandOption{{Type: discordgo.ApplicationCommandOptionBoolean, Name: "enabled", Description: "Keep the voice connection", Required: true}}},
		{"disconnect", "Disconnect from voice", nil}, {"help", "List NimoLyrics commands", nil},
		{"settings", "View or configure server settings", []*discordgo.ApplicationCommandOption{{Type: discordgo.ApplicationCommandOptionRole, Name: "dj_role", Description: "Add a DJ role", Required: false}, {Type: discordgo.ApplicationCommandOptionBoolean, Name: "clear_roles", Description: "Clear DJ roles", Required: false}}},
	}
	out := make([]*discordgo.ApplicationCommand, 0, len(defs))
	for _, d := range defs {
		out = append(out, &discordgo.ApplicationCommand{Name: d.name, Description: d.desc, Options: d.opts})
	}
	return out
}
