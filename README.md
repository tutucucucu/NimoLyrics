# NimoLyrics

A lightweight Go Discord music bot using DiscordGo, an external Lavalink v4 node and PostgreSQL. Lyrics are displayed in Discord one line at a time. The normalized model also preserves word and syllable timing for a future browser dashboard.

## Requirements

- Go 1.25 or newer
- A Discord application and bot token
- An authorized external Lavalink v4 node with compatible Discord voice support
- A Supabase PostgreSQL database or compatible PostgreSQL server
- Permission to use the audio sources and lyrics you enable

## Build and run

```sh
go mod download
go build -trimpath -ldflags="-s -w" -o bin/nimolyrics ./cmd/nimolyrics
./bin/nimolyrics
```

On Windows use `go build -o bin/nimolyrics.exe ./cmd/nimolyrics`. Set the variables in [.env.example](.env.example) in your process environment or hosting dashboard before starting. The application does not automatically load a .env file. Never commit tokens or database passwords.

Invite the bot with the `bot` and `applications.commands` scopes. Grant View Channel, Send Messages, Embed Links, Connect and Speak in the relevant channels. Guild and voice-state intents are used. Set `DISCORD_GUILD_ID` for fast development registration in one server, or leave it empty for global commands.

## Configuration

| Variable | Purpose |
| --- | --- |
| `DISCORD_TOKEN` | Required bot token |
| `DATABASE_URL` | Required PostgreSQL connection URL |
| `LAVALINK_URLS`, `LAVALINK_PASSWORDS` | Comma-separated paired node URLs and passwords |
| `AUDIO_ALLOWED_HOSTS` | Exact HTTPS hosts authorized for direct audio URLs |
| `LAVALINK_SEARCH_PREFIX` | Optional authorized node search source prefix |
| `LYRICS_PROVIDERS` | Optional comma-separated `better,unison,qq,lrclib` |
| `LYRICS_AUTHORIZED_TRACKS` | Exact `sourceName:identifier` keys for tracks whose lyrics may be displayed |
| `LYRICS_CATALOG_AUTHORIZED` | Set to `true` only if you have rights to all results from enabled lyrics providers |
| `UNISON_ELIGIBLE` | Set to `true` only after confirming Unison license eligibility |
| `BETTER_LYRICS_API_KEY` | Optional key issued to your own application |
| `IDLE_TIMEOUT` | Idle voice disconnect delay, default `5m` |
| `PORT` | Health listener port, default `8080` |
| `GOMEMLIMIT`, `GOMAXPROCS` | Defaults to approximately 65 MiB and one CPU worker |

### Music search and links

To enable YouTube Music text search, set `LAVALINK_SEARCH_PREFIX=ytmsearch:` on a node that supports it. For Spotify, Apple Music and YouTube Music links, set `AUDIO_ALLOWED_HOSTS=open.spotify.com,music.apple.com,music.youtube.com,www.youtube.com,youtube.com,youtu.be`. The bot passes approved HTTPS links to Lavalink. The node must support the relevant source or plugin and be authorized to play the content. Spotify and Apple Music may return metadata or require the operator's licensed playback integration. Availability depends on the node and region.

External lyrics are disabled by default. Operators can configure licensed track keys or a licensed catalog. Use `/lyrics` to look up lyrics or `/lyrics text:...` to supply original or licensed text for the guild. A configured DJ or server manager can upload text. See [lyrics and licensing](docs/lyrics.md).

## Commands

`/play`, `/pause`, `/resume`, `/skip`, `/previous`, `/stop`, `/queue`, `/shuffle`, `/loop`, `/seek`, `/volume`, `/remove`, `/move`, `/clear`, `/autoplay`, `/nowplaying`, `/lyrics`, `/filter`, `/playlist`, `/247`, `/disconnect`, `/help`, `/settings`.

`/play filter:YouTube Music query:original demo` selects a search source. The optional filter offers YouTube Music, YouTube, Apple Music, Spotify, Deezer and SoundCloud. Text search must be enabled with `LAVALINK_SEARCH_PREFIX`. The selected source must be available on the active node. Source prefixes follow the [LavaSrc documentation](https://github.com/topi314/LavaSrc#supported-urls-and-queries).

For a link, use `/play query:<HTTPS URL>` without a filter. Direct URLs still use `AUDIO_ALLOWED_HOSTS`. Attachments use `/play audio:<file>` without a confirmation checkbox. Source permissions and lyrics catalog authorization remain enforced independently.

Successful additions return a private track card with artwork, artist, duration, requester and queue position. Use `/insert query:original demo` or `/insert query:<HTTPS URL>` to place a track next in the waiting queue. `/play` appends to the queue and offers only `query`, `filter` and `audio`. Playlist tracks are inserted together in their original order. When idle, the first added track starts immediately and any remaining tracks are placed first in the waiting queue.

An empty text search offers another source through a private dropdown. The original query is retained for five minutes and only its requester can retry it. A node error does not trigger a source switch. Search source branding appears in the player footer using domain favicons served by Google. `/filter mode:bass` remains the separate audio effect command.

The player includes buttons for playback, queue, lyrics and loop controls. Configure DJ roles with `/settings`. With no roles configured, members in the bot's voice channel can control playback. Server managers can configure roles. Personal playlists are saved from the current queue. Start playback with `/play` before adding a saved playlist. After a restart, `/play` without a query resumes the persisted queue from its beginning. Autoplay searches the configured source for the current artist, then the genre when supplied by the node, and excludes recently played and queued tracks. Search results depend on the node's authorized source.

Attachments are passed to Lavalink for playback. Discord attachment URLs may expire, so saved attachments can require a new upload. Configure the node to allow only approved sources, enforce outbound network restrictions and reject private addresses and unsafe redirects. Only use content you have permission to play.

## Testing

```sh
gofmt -w cmd internal migrations
go vet ./...
go test ./...
go test -race ./...
go test ./internal/lyrics -bench . -benchmem
```

Set `NIMOLYRICS_TEST_DATABASE_URL` to a **dedicated test database** to run PostgreSQL integration tests. CI supplies a disposable PostgreSQL service. Discord and Lavalink end-to-end testing requires a real bot, authorized node and voice channel.

## Deployment

See [Pella deployment](docs/pella.md) for source builds, environment variables and free-tier limitations. A multi-stage Dockerfile also builds a static Linux binary. The dashboard directory contains a standalone future Next.js karaoke component. No dashboard server is required or deployed by the bot.

See [verification results](docs/verification.md) for local benchmarks and outstanding live checks.

## Architecture

- `cmd/nimolyrics` starts the service and health listener.
- `internal/bot` handles gateway events, interactions, player UI and lyric updates.
- `internal/lavalink` connects to authorized nodes and uses the v4 REST and WebSocket APIs.
- `internal/player` isolates queues and playback state per guild.
- `internal/lyrics` normalizes TTML, QRC and LRC and coordinates provider fallback.
- `internal/autoplay`, `internal/database`, `internal/config` and `internal/commands` contain the remaining services.
- `migrations` contains embedded, versioned SQL migrations.

## License

MIT. Third-party lyrics, audio, artwork and services have independent rights and terms.
