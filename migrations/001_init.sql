CREATE TABLE IF NOT EXISTS guild_settings (
 guild_id text PRIMARY KEY,
 autoplay boolean NOT NULL DEFAULT false,
 volume integer NOT NULL DEFAULT 100 CHECK (volume BETWEEN 0 AND 200),
 stay_connected boolean NOT NULL DEFAULT false,
 dj_roles text[] NOT NULL DEFAULT '{}'
);
CREATE TABLE IF NOT EXISTS playlists (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 owner_id text NOT NULL,
 name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
 UNIQUE(owner_id,name)
);
CREATE TABLE IF NOT EXISTS playlist_tracks (
 playlist_id bigint NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
 position integer NOT NULL,
 track jsonb NOT NULL,
 PRIMARY KEY(playlist_id,position)
);
CREATE TABLE IF NOT EXISTS listening_history (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 guild_id text NOT NULL,
 track_key text NOT NULL,
 track jsonb NOT NULL,
 played_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS history_guild_recent ON listening_history(guild_id,id DESC);
CREATE TABLE IF NOT EXISTS queue_snapshots (
 guild_id text PRIMARY KEY,
 queue jsonb NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS provided_lyrics (
 track_key text PRIMARY KEY,
 text_content text NOT NULL,
 updated_by text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
);
