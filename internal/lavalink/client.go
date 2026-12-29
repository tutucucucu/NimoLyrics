package lavalink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nimolyrics/nimolyrics/internal/config"
)

var ErrUnavailable = errors.New("Lavalink is unavailable")

type HTTPError struct{ Status int }

// LoadError carries source diagnostics for classification. Error deliberately
// omits third-party text, which may contain signed URLs or credentials.
type LoadError struct {
	Message  string `json:"message"`
	Cause    string `json:"cause"`
	Severity string `json:"severity"`
}

func (e *LoadError) Error() string { return "source could not load track" }

func (e HTTPError) Error() string { return fmt.Sprintf("lavalink HTTP %d", e.Status) }

type Client struct {
	nodes   []config.Node
	http    *http.Client
	log     *slog.Logger
	mu      sync.RWMutex
	node    int
	session string
}

func New(nodes []config.Node, log *slog.Logger) *Client {
	return &Client{nodes: nodes, http: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, log: log, node: -1}
}
func (c *Client) Ready() bool { c.mu.RLock(); defer c.mu.RUnlock(); return c.session != "" }
func (c *Client) snapshot() (config.Node, string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.node < 0 || c.session == "" {
		return config.Node{}, "", ErrUnavailable
	}
	return c.nodes[c.node], c.session, nil
}

// Run maintains one node connection and rotates through the configured nodes on failure.
// onReady is called after each new session so callers can restore voice and player state.
func (c *Client) Run(ctx context.Context, userID string, onReady func(), onEvent func(Event)) {
	index := 0
	delay := 3 * time.Second
	for ctx.Err() == nil {
		err := c.connect(ctx, index, userID, onReady, onEvent)
		c.mu.Lock()
		wasReady := c.session != ""
		c.session = ""
		c.node = -1
		c.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		c.log.Warn("lavalink connection lost", "node_index", index, "error", err)
		if wasReady {
			delay = 3 * time.Second
		}
		index = (index + 1) % len(c.nodes)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if !wasReady && delay < time.Minute {
			delay *= 2
			if delay > time.Minute {
				delay = time.Minute
			}
		}
	}
}
func (c *Client) connect(ctx context.Context, index int, userID string, onReady func(), onEvent func(Event)) error {
	n := c.nodes[index]
	u, err := url.Parse(n.URL)
	if err != nil {
		return err
	}
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/v4/websocket"
	h := http.Header{}
	h.Set("Authorization", n.Password)
	h.Set("User-Id", userID)
	h.Set("Client-Name", "NimoLyrics/1.0")
	conn, resp, err := websocket.DefaultDialer.DialContext(ctx, u.String(), h)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		if resp != nil {
			return fmt.Errorf("websocket handshake HTTP %d", resp.StatusCode)
		}
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) {
			return errors.New("websocket DNS lookup failed")
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return errors.New("websocket connection timed out")
		}
		return errors.New("websocket network or TLS connection failed")
	}
	defer conn.Close()
	done := make(chan struct{})
	defer close(done)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(60 * time.Second)) })
	go func() {
		ping := time.NewTicker(20 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-ctx.Done():
				conn.Close()
				return
			case <-done:
				return
			case <-ping.C:
				if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
					conn.Close()
					return
				}
			}
		}
	}()
	conn.SetReadLimit(2 << 20)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return errors.New("websocket read failed")
		}
		var head struct {
			Op        string `json:"op"`
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(data, &head) != nil {
			continue
		}
		if head.Op == "ready" && head.SessionID != "" {
			c.mu.Lock()
			c.node = index
			c.session = head.SessionID
			c.mu.Unlock()
			c.log.Info("lavalink ready", "node_index", index)
			// Do not block reading websocket frames while restoring players.
			go onReady()
			continue
		}
		var e Event
		if json.Unmarshal(data, &e) == nil && e.GuildID != "" {
			onEvent(e)
		}
	}
}
func (c *Client) request(ctx context.Context, n config.Node, method, path string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return e
		}
		r = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, n.URL+path, r)
	if e != nil {
		return errors.New("invalid node request")
	}
	req.Header.Set("Authorization", n.Password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := c.http.Do(req)
	if e != nil {
		return errors.New("lavalink request failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return HTTPError{Status: res.StatusCode}
	}
	if out != nil {
		if e = json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out); e != nil {
			return errors.New("invalid lavalink response")
		}
	}
	return nil
}
func (c *Client) Load(ctx context.Context, id string) ([]Track, error) {
	n, _, e := c.snapshot()
	if e != nil {
		return nil, e
	}
	var res struct {
		LoadType string          `json:"loadType"`
		Data     json.RawMessage `json:"data"`
	}
	if e = c.request(ctx, n, "GET", "/v4/loadtracks?identifier="+url.QueryEscape(id), nil, &res); e != nil {
		return nil, e
	}
	switch res.LoadType {
	case "track":
		var t Track
		e = json.Unmarshal(res.Data, &t)
		if e == nil && t.Encoded != "" {
			return []Track{t}, nil
		}
	case "search":
		var ts []Track
		e = json.Unmarshal(res.Data, &ts)
		return ts, e
	case "playlist":
		var p struct {
			Tracks []Track `json:"tracks"`
		}
		e = json.Unmarshal(res.Data, &p)
		return p.Tracks, e
	case "empty":
		return nil, nil
	case "error":
		var failure LoadError
		if json.Unmarshal(res.Data, &failure) != nil {
			return nil, errors.New("invalid track response")
		}
		return nil, &failure
	}
	return nil, errors.New("invalid track response")
}

func (c *Client) Sources(ctx context.Context) ([]string, error) {
	n, _, err := c.snapshot()
	if err != nil {
		return nil, err
	}
	var info struct {
		Sources []string `json:"sourceManagers"`
	}
	err = c.request(ctx, n, "GET", "/v4/info", nil, &info)
	return info.Sources, err
}
func (c *Client) Update(ctx context.Context, guild string, body any) error {
	n, s, e := c.snapshot()
	if e != nil {
		return e
	}
	return c.request(ctx, n, "PATCH", "/v4/sessions/"+url.PathEscape(s)+"/players/"+url.PathEscape(guild), body, nil)
}
func (c *Client) Player(ctx context.Context, guild string) (RemotePlayer, error) {
	n, s, e := c.snapshot()
	if e != nil {
		return RemotePlayer{}, e
	}
	var p RemotePlayer
	e = c.request(ctx, n, "GET", "/v4/sessions/"+url.PathEscape(s)+"/players/"+url.PathEscape(guild), nil, &p)
	var status HTTPError
	if errors.As(e, &status) && status.Status == http.StatusNotFound {
		return RemotePlayer{}, nil
	}
	return p, e
}
func (c *Client) Destroy(ctx context.Context, guild string) error {
	n, s, e := c.snapshot()
	if e != nil {
		return e
	}
	return c.request(ctx, n, "DELETE", "/v4/sessions/"+url.PathEscape(s)+"/players/"+url.PathEscape(guild), nil, nil)
}
