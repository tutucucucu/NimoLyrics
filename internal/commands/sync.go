package commands

import (
	"reflect"

	"github.com/bwmarrin/discordgo"
)

// CommandAPI is implemented by a DiscordGo session.
type CommandAPI interface {
	ApplicationCommands(string, string, ...discordgo.RequestOption) ([]*discordgo.ApplicationCommand, error)
	ApplicationCommandCreate(string, string, *discordgo.ApplicationCommand, ...discordgo.RequestOption) (*discordgo.ApplicationCommand, error)
	ApplicationCommandEdit(string, string, string, *discordgo.ApplicationCommand, ...discordgo.RequestOption) (*discordgo.ApplicationCommand, error)
}

type SyncResult struct{ Created, Updated, Unchanged int }

// Sync updates only changed commands, preserving IDs and avoiding needless
// Discord command version changes on every restart.
func Sync(api CommandAPI, appID, guildID string, desired []*discordgo.ApplicationCommand) (SyncResult, error) {
	var result SyncResult
	existing, err := api.ApplicationCommands(appID, guildID)
	if err != nil {
		return result, err
	}
	byName := make(map[string]*discordgo.ApplicationCommand)
	for _, c := range existing {
		if c.Type == 0 || c.Type == discordgo.ChatApplicationCommand {
			byName[c.Name] = c
		}
	}
	for _, want := range desired {
		old := byName[want.Name]
		if old == nil {
			if _, err = api.ApplicationCommandCreate(appID, guildID, want); err != nil {
				return result, err
			}
			result.Created++
		} else if old.Description != want.Description || !reflect.DeepEqual(optionSpecs(old.Options), optionSpecs(want.Options)) {
			if _, err = api.ApplicationCommandEdit(appID, guildID, old.ID, want); err != nil {
				return result, err
			}
			result.Updated++
		} else {
			result.Unchanged++
		}
	}
	return result, nil
}

// Discord may return empty arrays where the local definitions have nil slices.
// Compare the fields we manage, ignoring server-owned IDs and metadata.
type optionSpec struct {
	Type                   discordgo.ApplicationCommandOptionType
	Name, Description      string
	Required, Autocomplete bool
	Choices                []choiceSpec
	Options                []optionSpec
	ChannelTypes           []discordgo.ChannelType
	MinValue               *float64
	MaxValue               float64
	MinLength              *int
	MaxLength              int
}
type choiceSpec struct {
	Name  string
	Value any
}

func optionSpecs(options []*discordgo.ApplicationCommandOption) []optionSpec {
	var out []optionSpec
	for _, o := range options {
		if o == nil {
			continue
		}
		v := optionSpec{Type: o.Type, Name: o.Name, Description: o.Description,
			Required: o.Required, Autocomplete: o.Autocomplete, Options: optionSpecs(o.Options),
			MinValue: o.MinValue, MaxValue: o.MaxValue, MinLength: o.MinLength, MaxLength: o.MaxLength}
		v.ChannelTypes = append(v.ChannelTypes, o.ChannelTypes...)
		for _, c := range o.Choices {
			if c != nil {
				v.Choices = append(v.Choices, choiceSpec{Name: c.Name, Value: c.Value})
			}
		}
		out = append(out, v)
	}
	return out
}
