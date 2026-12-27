# Lyrics, rights and attribution

Provider order is Better Lyrics, Unison, Better Lyrics QQ, LRCLIB, then available plain text. Every external provider is disabled until explicitly enabled. A track requires an operator allowlist entry or a guild permission attestation. User-provided text is scoped to its guild and requires an authorization confirmation.

While a track is playing, a member with Manage Server permission can use
`/lyrics authorize:True` to record permission for that track in that server.
Only do this if the server has permission to retrieve and display the lyrics.
Then run `/lyrics` to display them. Use `/lyrics authorize:False` to revoke
permission. A guild denial overrides the operator allowlist and supplied text.
The permission is an attestation, not a license from a provider. Provider terms
still apply. The operator can alternatively set `LYRICS_AUTHORIZED_TRACKS`
to a comma-separated list of authorized track keys.

The official [Better Lyrics API](https://docs.betterlyrics.org/reference/get-lyrics) serves TTML from `/getLyrics` and QRC from `/qq/getLyrics`. The app sends title, artist, album and duration. A missing album can reduce cache hits. The public API may return 401 for uncached TTML. The bot respects 429 and Retry-After and never uses internal extension endpoints. Better Lyrics is linked in the credits.

[Unison](https://github.com/better-lyrics/unison#who-can-use-unison) restricts use to eligible personal, nonprofit, public or open-source projects under its terms. Open-source deployments must publish full source under an OSI-approved license and make Unison lyrics free to every user. Companies and other businesses are excluded. Enable `UNISON_ELIGIBLE=true` only after verifying eligibility. The app displays linked Unison and submitter credits, plus editor credits when available. Results lacking required attribution are rejected. The small in-memory Unison cache revalidates via ETag and honors no-store. Other providers are not cached across tracks.

[LRCLIB](https://lrclib.net/docs) provides synced and plain lyrics. Its public availability does not grant rights to the underlying text. Operators must obtain appropriate permissions for every provider and track. Consult the [Better Lyrics terms](https://github.com/better-lyrics/better-lyrics/blob/master/TERMS.md) and provider-specific terms before enabling access.

TTML, QRC, enhanced LRC and standard LRC are parsed locally into milliseconds. Discord displays only the active line and surrounding lines, with a minimum four-second edit interval. Playback position is corrected by Lavalink updates and local elapsed time. The browser component in `dashboard/components` can animate word or syllable progress from a local playback clock without network requests. A future dashboard must authenticate users and enforce the same rights and attribution checks before returning documents.

No lyrics are fabricated when a provider misses. Provider failures fall through to the next enabled provider. Original synthetic fixtures are used in tests.
