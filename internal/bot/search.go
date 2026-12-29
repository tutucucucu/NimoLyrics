package bot

import (
	"context"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/nimolyrics/nimolyrics/internal/commands"
)

type searchRequest struct {
	query, album, user, guild string
	expires                   time.Time
	insert                    int
}

func (b *Bot) takeSearch(id, user, guild string) (searchRequest, bool) {
	b.searchMu.Lock()
	defer b.searchMu.Unlock()
	r, ok := b.searches[id]
	if !ok || r.user != user || r.guild != guild || time.Now().After(r.expires) {
		return searchRequest{}, false
	}
	delete(b.searches, id)
	return r, true
}

func (b *Bot) offerSearch(ctx context.Context, i *discordgo.InteractionCreate, opts options, used string, failure bool) {
	sources, err := b.ll.Sources(ctx)
	if err != nil {
		msg := "Tidak ditemukan. Daftar sumber sementara tidak tersedia. Coba /play lagi."
		_, _ = b.session.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &msg})
		return
	}
	available := map[string]bool{}
	for _, source := range sources {
		available[source] = true
	}
	var choices []discordgo.SelectMenuOption
	for _, p := range commands.SearchProviders {
		if p.ID != used && available[p.Source] {
			choices = append(choices, discordgo.SelectMenuOption{Label: p.Name, Value: p.ID})
		}
	}
	msg := "Tidak ditemukan. Pilih sumber pencarian lain untuk query yang sama."
	if failure {
		msg = "Sumber pencarian gagal merespons. Pilih sumber lain untuk query yang sama."
	}
	var components []discordgo.MessageComponent
	if len(choices) == 0 {
		msg = "Tidak ditemukan. Node ini tidak menyediakan sumber pencarian alternatif."
		if failure {
			msg = "Sumber pencarian gagal merespons. Coba lagi nanti."
		}
	} else {
		b.searchMu.Lock()
		if b.searches == nil {
			b.searches = make(map[string]searchRequest)
		}
		now := time.Now()
		for key, request := range b.searches {
			if now.After(request.expires) {
				delete(b.searches, key)
			}
		}
		if len(b.searches) >= 100 {
			var oldest string
			var expiry time.Time
			for key, request := range b.searches {
				if oldest == "" || request.expires.Before(expiry) {
					oldest, expiry = key, request.expires
				}
			}
			delete(b.searches, oldest)
		}
		b.searches[i.ID] = searchRequest{query: opts.text("query"), album: opts.text("album"), user: i.Member.User.ID, guild: i.GuildID, expires: now.Add(5 * time.Minute), insert: opts.num("insert")}
		b.searchMu.Unlock()
		components = []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.SelectMenu{CustomID: "nimo:search:" + i.ID, Placeholder: "Cari di sumber lain", MaxValues: 1, Options: choices},
		}}}
	}
	_, _ = b.session.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &msg, Components: &components, AllowedMentions: &discordgo.MessageAllowedMentions{}})
}

func searchProviderID(prefix string) string {
	for _, p := range commands.SearchProviders {
		if p.Prefix == prefix {
			return p.ID
		}
	}
	return ""
}

func sourceBrand(source, provider string) *discordgo.MessageEmbedFooter {
	if provider != "" {
		if p, ok := commands.Provider(provider); ok {
			return &discordgo.MessageEmbedFooter{Text: "Search · " + p.Name, IconURL: "https://www.google.com/s2/favicons?domain=" + p.Domain + "&sz=64"}
		}
	}
	for _, p := range commands.SearchProviders {
		if p.Source == source && p.ID != "ytm" {
			return &discordgo.MessageEmbedFooter{Text: p.Name, IconURL: "https://www.google.com/s2/favicons?domain=" + p.Domain + "&sz=64"}
		}
	}
	return nil
}

func isSearchQuery(query string) bool {
	return !strings.Contains(query, "://")
}
