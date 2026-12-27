# Pella Free deployment

Pella documents Go source builds and a free bot plan with 100 MB RAM and 0.1 CPU. The free plan requires renewal from the Pella page about once a day. Verify the current plan and terms in the [official Go hosting guide](https://www.pella.app/go-hosting).

1. Connect the NimoLyrics GitHub repository to a Pella Go bot project.
2. Use `go build -trimpath -ldflags="-s -w" -o nimolyrics ./cmd/nimolyrics` as the build command and `./nimolyrics` as the start command if custom commands are needed. Pella can also select the main package directly.
3. Select Go 1.25 or newer and the Free plan. Set the secrets and configuration from the README in Pella Variables. Use the provided `PORT` if Pella sets it.
4. Supply an authorized external Lavalink v4 node and a Supabase connection URL. Prefer the Supabase shared session pooler for IPv4 environments. Use TLS and the database credentials from the Supabase connection panel.
5. Start the service and check `/healthz` and `/readyz`. The latter reports whether a Lavalink session is established. Test a permitted audio source in a test Discord guild.
6. Renew the free deployment when Pella requests it. No keep-alive service or restriction bypass is used.

The process defaults to one Go worker and a 65 MiB soft Go heap limit. The limit excludes some runtime and operating-system memory, so actual RSS must be measured on Pella. Each guild has bounded queue and history state, the PostgreSQL pool has at most two connections, and lyric fetches are limited to two concurrent operations. External Lavalink handles audio processing. No Java process runs on Pella.

The bot applies the embedded SQL migration at startup. The database account needs permission to create the application tables and indexes. Back up the database before upgrading. Deploy one bot process per Discord token unless a separate sharding design is introduced.

Node failover requires at least two independently authorized node URLs. A single node can reconnect but cannot provide redundancy. Lavalink source availability, voice protocol compatibility and free external capacity depend on the operator. No paid services or trial credits are required by the application.
