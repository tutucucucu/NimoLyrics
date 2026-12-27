package database

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nimolyrics/nimolyrics/internal/player"
	"github.com/nimolyrics/nimolyrics/migrations"
)

type DB struct{ pool *pgxpool.Pool }
type Settings struct {
	Autoplay, StayConnected bool
	Volume                  int
	DJRoles                 []string
}

func Open(ctx context.Context, dsn string) (*DB, error) {
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		return nil, errors.New("invalid database configuration")
	}
	cfg.MaxConns = 2
	cfg.MinConns = 0
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	if schema := os.Getenv("DATABASE_SCHEMA"); schema != "" {
		if schema != "nimolyrics" {
			return nil, errors.New("invalid database schema")
		}
		cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, "SET search_path TO nimolyrics, pg_catalog")
			return err
		}
	}
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		return nil, errors.New("database initialization failed")
	}
	if e = pool.Ping(ctx); e != nil {
		pool.Close()
		return nil, errors.New("database connection failed")
	}
	db := &DB{pool}
	if e = db.Migrate(ctx); e != nil {
		pool.Close()
		return nil, errors.New("database migration failed")
	}
	return db, nil
}
func (d *DB) Close() { d.pool.Close() }
func (d *DB) Migrate(ctx context.Context) error {
	tx, e := d.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(781231945)"); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS nimolyrics_migrations (version integer PRIMARY KEY)"); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM nimolyrics_migrations WHERE version=1)").Scan(&exists); e != nil {
		return e
	}
	if !exists {
		if _, e = tx.Exec(ctx, migrations.Initial); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "INSERT INTO nimolyrics_migrations(version) VALUES(1)"); e != nil {
			return e
		}
	}
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM nimolyrics_migrations WHERE version=2)").Scan(&exists); e != nil {
		return e
	}
	if !exists {
		if _, e = tx.Exec(ctx, migrations.LyricsPermissions); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "INSERT INTO nimolyrics_migrations(version) VALUES(2)"); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

// LyricsPermission returns a guild's explicit decision for a track, if present.
func (d *DB) LyricsPermission(ctx context.Context, guild, key string) (allowed, found bool, err error) {
	err = d.pool.QueryRow(ctx, "SELECT allowed FROM lyrics_permissions WHERE guild_id=$1 AND track_key=$2", guild, key).Scan(&allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	return allowed, err == nil, err
}

func (d *DB) SetLyricsPermission(ctx context.Context, guild, key, user string, allowed bool) error {
	_, err := d.pool.Exec(ctx, `INSERT INTO lyrics_permissions(guild_id,track_key,allowed,updated_by) VALUES($1,$2,$3,$4)
 ON CONFLICT(guild_id,track_key) DO UPDATE SET allowed=EXCLUDED.allowed,updated_by=EXCLUDED.updated_by,updated_at=now()`, guild, key, allowed, user)
	return err
}
func (d *DB) Settings(ctx context.Context, g string) (Settings, error) {
	s := Settings{Volume: 100}
	e := d.pool.QueryRow(ctx, "SELECT autoplay,stay_connected,volume,dj_roles FROM guild_settings WHERE guild_id=$1", g).Scan(&s.Autoplay, &s.StayConnected, &s.Volume, &s.DJRoles)
	if errors.Is(e, pgx.ErrNoRows) {
		return s, nil
	}
	return s, e
}
func (d *DB) SaveSettings(ctx context.Context, g string, s Settings) error {
	if s.DJRoles == nil {
		s.DJRoles = []string{}
	}
	_, e := d.pool.Exec(ctx, `INSERT INTO guild_settings(guild_id,autoplay,stay_connected,volume,dj_roles) VALUES($1,$2,$3,$4,$5)
 ON CONFLICT(guild_id) DO UPDATE SET autoplay=EXCLUDED.autoplay,stay_connected=EXCLUDED.stay_connected,volume=EXCLUDED.volume,dj_roles=EXCLUDED.dj_roles`, g, s.Autoplay, s.StayConnected, s.Volume, s.DJRoles)
	return e
}
func (d *DB) SaveQueue(ctx context.Context, g string, items []player.Item) error {
	b, e := json.Marshal(items)
	if e != nil {
		return e
	}
	_, e = d.pool.Exec(ctx, `INSERT INTO queue_snapshots(guild_id,queue) VALUES($1,$2) ON CONFLICT(guild_id) DO UPDATE SET queue=EXCLUDED.queue,updated_at=now()`, g, string(b))
	return e
}
func (d *DB) Queue(ctx context.Context, g string) ([]player.Item, error) {
	var b []byte
	e := d.pool.QueryRow(ctx, "SELECT queue FROM queue_snapshots WHERE guild_id=$1", g).Scan(&b)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var items []player.Item
	e = json.Unmarshal(b, &items)
	if len(items) > 201 {
		items = items[:201]
	}
	return items, e
}
func (d *DB) History(ctx context.Context, g string, item player.Item) error {
	b, e := json.Marshal(item)
	if e != nil {
		return e
	}
	_, e = d.pool.Exec(ctx, `INSERT INTO listening_history(guild_id,track_key,track) VALUES($1,$2,$3)`, g, player.Key(item.Track), string(b))
	if e != nil {
		return e
	}
	_, e = d.pool.Exec(ctx, `DELETE FROM listening_history WHERE guild_id=$1 AND id NOT IN
 (SELECT id FROM listening_history WHERE guild_id=$1 ORDER BY id DESC LIMIT 500)`, g)
	return e
}
func (d *DB) SavePlaylist(ctx context.Context, owner, name string, items []player.Item) error {
	tx, e := d.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var id int64
	e = tx.QueryRow(ctx, `INSERT INTO playlists(owner_id,name) VALUES($1,$2) ON CONFLICT(owner_id,name)
 DO UPDATE SET name=EXCLUDED.name RETURNING id`, owner, name).Scan(&id)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "DELETE FROM playlist_tracks WHERE playlist_id=$1", id); e != nil {
		return e
	}
	for i, item := range items {
		b, e := json.Marshal(item)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "INSERT INTO playlist_tracks(playlist_id,position,track) VALUES($1,$2,$3)", id, i, string(b)); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}
func (d *DB) Playlists(ctx context.Context, owner string) ([]string, error) {
	rows, e := d.pool.Query(ctx, "SELECT name FROM playlists WHERE owner_id=$1 ORDER BY name LIMIT 200", owner)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if e = rows.Scan(&n); e != nil {
			return nil, e
		}
		names = append(names, n)
	}
	return names, rows.Err()
}
func (d *DB) Playlist(ctx context.Context, owner, name string) ([]player.Item, error) {
	rows, e := d.pool.Query(ctx, `SELECT t.track FROM playlist_tracks t JOIN playlists p ON p.id=t.playlist_id WHERE p.owner_id=$1 AND p.name=$2 ORDER BY t.position LIMIT 200`, owner, name)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var items []player.Item
	for rows.Next() {
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		var item player.Item
		if e = json.Unmarshal(b, &item); e != nil {
			return nil, e
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (d *DB) DeletePlaylist(ctx context.Context, owner, name string) error {
	_, e := d.pool.Exec(ctx, "DELETE FROM playlists WHERE owner_id=$1 AND name=$2", owner, name)
	return e
}
func (d *DB) ProvidedLyrics(ctx context.Context, key string) (string, error) {
	var s string
	e := d.pool.QueryRow(ctx, "SELECT text_content FROM provided_lyrics WHERE track_key=$1", key).Scan(&s)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", nil
	}
	return s, e
}
func (d *DB) PutLyrics(ctx context.Context, key, text, user string) error {
	_, e := d.pool.Exec(ctx, `INSERT INTO provided_lyrics(track_key,text_content,updated_by) VALUES($1,$2,$3)
 ON CONFLICT(track_key) DO UPDATE SET text_content=EXCLUDED.text_content,updated_by=EXCLUDED.updated_by,updated_at=now()`, key, text, user)
	return e
}
