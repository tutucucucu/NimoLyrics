package commands

type SearchProvider struct {
	ID, Name, Prefix, Source, Domain string
}

var SearchProviders = []SearchProvider{
	{"ytm", "YouTube Music", "ytmsearch:", "youtube", "music.youtube.com"},
	{"yt", "YouTube", "ytsearch:", "youtube", "www.youtube.com"},
	{"am", "Apple Music", "amsearch:", "applemusic", "music.apple.com"},
	{"stf", "Spotify", "spsearch:", "spotify", "open.spotify.com"},
	{"dz", "Deezer", "dzsearch:", "deezer", "www.deezer.com"},
	{"sc", "SoundCloud", "scsearch:", "soundcloud", "soundcloud.com"},
}

func Provider(id string) (SearchProvider, bool) {
	for _, p := range SearchProviders {
		if p.ID == id {
			return p, true
		}
	}
	return SearchProvider{}, false
}
