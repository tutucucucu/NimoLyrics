package lavalink

type Info struct {
	Genre      string `json:"genre,omitempty"`
	Identifier string `json:"identifier"`
	IsSeekable bool   `json:"isSeekable"`
	Author     string `json:"author"`
	Length     int64  `json:"length"`
	IsStream   bool   `json:"isStream"`
	Position   int64  `json:"position"`
	Title      string `json:"title"`
	Album      string `json:"album,omitempty"`
	URI        string `json:"uri"`
	ArtworkURL string `json:"artworkUrl"`
	SourceName string `json:"sourceName"`
}
type Track struct {
	Encoded  string         `json:"encoded"`
	Info     Info           `json:"info"`
	UserData *TrackUserData `json:"userData,omitempty"`
}

// PlaybackID identifies an individual play, including repeats of the same track.
type TrackUserData struct {
	PlaybackID string `json:"nimoPlaybackId,omitempty"`
}
type Voice struct {
	Token     string `json:"token"`
	Endpoint  string `json:"endpoint"`
	SessionID string `json:"sessionId"`
	ChannelID string `json:"channelId"`
}
type Event struct {
	Op        string `json:"op"`
	Type      string `json:"type"`
	GuildID   string `json:"guildId"`
	Reason    string `json:"reason"`
	Track     Track  `json:"track"`
	Code      int    `json:"code"`
	Exception struct {
		Message  string `json:"message"`
		Cause    string `json:"cause"`
		Severity string `json:"severity"`
	} `json:"exception"`
	State struct {
		Time      int64 `json:"time"`
		Position  int64 `json:"position"`
		Connected bool  `json:"connected"`
	} `json:"state"`
}

type RemotePlayer struct {
	Track  *Track `json:"track"`
	Paused bool   `json:"paused"`
	State  struct {
		Time      int64 `json:"time"`
		Position  int64 `json:"position"`
		Connected bool  `json:"connected"`
	} `json:"state"`
}
