package database

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/nimolyrics/nimolyrics/internal/lavalink"
	"github.com/nimolyrics/nimolyrics/internal/player"
)

func TestPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("NIMOLYRICS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("dedicated test PostgreSQL URL not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, e := Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	id := fmt.Sprintf("test-%d", time.Now().UnixNano())
	defer func() {
		_, _ = db.pool.Exec(context.Background(), "DELETE FROM playlists WHERE owner_id=$1", id)
		_, _ = db.pool.Exec(context.Background(), "DELETE FROM guild_settings WHERE guild_id=$1", id)
		_, _ = db.pool.Exec(context.Background(), "DELETE FROM queue_snapshots WHERE guild_id=$1", id)
		_, _ = db.pool.Exec(context.Background(), "DELETE FROM listening_history WHERE guild_id=$1", id)
		_, _ = db.pool.Exec(context.Background(), "DELETE FROM provided_lyrics WHERE track_key=$1", id)
		_, _ = db.pool.Exec(context.Background(), "DELETE FROM lyrics_permissions WHERE guild_id IN ($1,$2)", id, id+"-other")
	}()
	s := Settings{Autoplay: true, Volume: 42, DJRoles: []string{"role"}}
	if e = db.SaveSettings(ctx, id, s); e != nil {
		t.Fatal(e)
	}
	got, e := db.Settings(ctx, id)
	if e != nil || !got.Autoplay || got.Volume != 42 || len(got.DJRoles) != 1 {
		t.Fatal(got, e)
	}
	item := player.Item{Track: lavalink.Track{Encoded: "fixture", Info: lavalink.Info{Title: "Paper Sails", Author: "Fixture"}}, Requester: id}
	if e = db.SaveQueue(ctx, id, []player.Item{item}); e != nil {
		t.Fatal(e)
	}
	q, e := db.Queue(ctx, id)
	if e != nil || len(q) != 1 || q[0].Track.Encoded != "fixture" {
		t.Fatal(q, e)
	}
	if e = db.SavePlaylist(ctx, id, "Test", q); e != nil {
		t.Fatal(e)
	}
	q, e = db.Playlist(ctx, id, "Test")
	if e != nil || len(q) != 1 {
		t.Fatal(q, e)
	}
	if e = db.History(ctx, id, item); e != nil {
		t.Fatal(e)
	}
	if e = db.PutLyrics(ctx, id, "[00:01.00]Paper sails", id); e != nil {
		t.Fatal(e)
	}
	if _, found, e := db.LyricsPermission(ctx, id, "fixture:1"); e != nil || found {
		t.Fatal("unexpected permission", found, e)
	}
	if e = db.SetLyricsPermission(ctx, id, "fixture:1", id, true); e != nil {
		t.Fatal(e)
	}
	if allowed, found, e := db.LyricsPermission(ctx, id, "fixture:1"); e != nil || !found || !allowed {
		t.Fatal("permission not saved", allowed, found, e)
	}
	if _, found, e := db.LyricsPermission(ctx, id+"-other", "fixture:1"); e != nil || found {
		t.Fatal("permission leaked across guilds", found, e)
	}
	if e = db.SetLyricsPermission(ctx, id, "fixture:1", id, false); e != nil {
		t.Fatal(e)
	}
	if allowed, found, e := db.LyricsPermission(ctx, id, "fixture:1"); e != nil || !found || allowed {
		t.Fatal("permission not revoked", allowed, found, e)
	}
}
