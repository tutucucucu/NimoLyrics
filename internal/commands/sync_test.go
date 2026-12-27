package commands

import (
	"errors"
	"testing"

	"github.com/bwmarrin/discordgo"
)

type fakeCommands struct {
	list           []*discordgo.ApplicationCommand
	creates, edits int
	fail           bool
}

func (f *fakeCommands) ApplicationCommands(_, _ string, _ ...discordgo.RequestOption) ([]*discordgo.ApplicationCommand, error) {
	if f.fail {
		return nil, errors.New("unavailable")
	}
	return f.list, nil
}
func (f *fakeCommands) ApplicationCommandCreate(_, _ string, c *discordgo.ApplicationCommand, _ ...discordgo.RequestOption) (*discordgo.ApplicationCommand, error) {
	f.creates++
	c.ID = "new"
	f.list = append(f.list, c)
	return c, nil
}
func (f *fakeCommands) ApplicationCommandEdit(_, _, id string, c *discordgo.ApplicationCommand, _ ...discordgo.RequestOption) (*discordgo.ApplicationCommand, error) {
	f.edits++
	c.ID = id
	for i, old := range f.list {
		if old.ID == id {
			f.list[i] = c
		}
	}
	return c, nil
}

func TestSyncOnlyChangesModifiedCommands(t *testing.T) {
	f := &fakeCommands{}
	r, err := Sync(f, "app", "guild", Definitions())
	if err != nil || r.Created != len(Definitions()) {
		t.Fatal(r, err)
	}
	// Discord commonly returns empty slices for absent option arrays.
	for _, c := range f.list {
		for _, o := range c.Options {
			if o.Options == nil {
				o.Options = []*discordgo.ApplicationCommandOption{}
			}
			if o.Choices == nil {
				o.Choices = []*discordgo.ApplicationCommandOptionChoice{}
			}
		}
	}
	r, err = Sync(f, "app", "guild", Definitions())
	if err != nil || r.Updated != 0 || r.Created != 0 || r.Unchanged != len(Definitions()) {
		t.Fatal(r, err)
	}
	f.list[0].Description = "old description"
	id := f.list[0].ID
	r, err = Sync(f, "app", "guild", Definitions())
	if err != nil || r.Updated != 1 || f.list[0].ID != id || f.edits != 1 {
		t.Fatal(r, err)
	}
}

func TestSyncReturnsFetchError(t *testing.T) {
	_, err := Sync(&fakeCommands{fail: true}, "app", "", Definitions())
	if err == nil {
		t.Fatal("expected error")
	}
}
