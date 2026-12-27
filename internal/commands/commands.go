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
	type def struct {
		name, desc string
		opts       []*discordgo.ApplicationCommandOption
	}
	defs := []def{
		{"play", "Play an authorized audio URL or configured search", []*discordgo.ApplicationCommandOption{str("query", "Audio URL or search", false), {Type: discordgo.ApplicationCommandOptionAttachment, Name: "audio", Description: "Your authorized audio attachment"}, str("album", "Album name for lyrics matching", false), {Type: discordgo.ApplicationCommandOptionBoolean, Name: "authorized", Description: "Confirm permission to play the attachment"}}},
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
		{"lyrics", "Show synchronized lyrics or supply authorized lyrics", []*discordgo.ApplicationCommandOption{str("text", "Your authorized lyrics in LRC or plain text", false), {Type: discordgo.ApplicationCommandOptionBoolean, Name: "authorized", Description: "Confirm permission to display supplied lyrics", Required: false}, {Type: discordgo.ApplicationCommandOptionBoolean, Name: "authorize", Description: "Confirm or revoke this server's permission to retrieve and display lyrics", Required: false}}},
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
