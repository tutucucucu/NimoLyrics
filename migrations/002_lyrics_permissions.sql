CREATE TABLE IF NOT EXISTS lyrics_permissions (
 guild_id text NOT NULL,
 track_key text NOT NULL,
 allowed boolean NOT NULL,
 updated_by text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (guild_id, track_key)
);
