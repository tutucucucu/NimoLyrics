package migrations

import _ "embed"

//go:embed 001_init.sql
var Initial string

//go:embed 002_lyrics_permissions.sql
var LyricsPermissions string
