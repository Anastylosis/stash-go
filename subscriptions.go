package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/coder/websocket"
)

// See docs/usage.md#following-the-server-live.

// JobUpdate is one change in Stash's job queue.
type JobUpdate struct {
	// Type is "ADD", "UPDATE" or "REMOVE".
	Type string `json:"type"`
	Job  Job    `json:"job"`
}

// WatchJobs calls fn with every change in the job queue until ctx ends (nil
// returned), the server ends the stream, the connection fails, or fn returns
// an error (returned as is).
func (c *Client) WatchJobs(ctx context.Context, fn func(JobUpdate) error) error {
	return subscribe(ctx, c, `subscription { jobsSubscribe { type job {`+jobFields+`} } }`, "jobsSubscribe", fn)
}

// WatchLogs calls fn with each batch of new log entries; see [Client.WatchJobs].
func (c *Client) WatchLogs(ctx context.Context, fn func([]LogEntry) error) error {
	return subscribe(ctx, c, `subscription { loggingSubscribe { time level message } }`, "loggingSubscribe", fn)
}

// WatchScanComplete calls fn each time a scan finishes; see [Client.WatchJobs].
func (c *Client) WatchScanComplete(ctx context.Context, fn func() error) error {
	return subscribe(ctx, c, `subscription { scanCompleteSubscribe }`, "scanCompleteSubscribe",
		func(bool) error { return fn() })
}

type wsMessage struct {
	ID      string          `json:"id,omitempty"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// subscribe runs one subscription over graphql-transport-ws.
func subscribe[T any](ctx context.Context, c *Client, query, field string, fn func(T) error) error {
	what := "following " + field
	// The stream is over, not failed, when ctx ends or the server closes it.
	ended := func(err error) bool {
		return ctx.Err() != nil || websocket.CloseStatus(err) == websocket.StatusNormalClosure
	}
	conn, err := c.dialWebsocket(ctx)
	if err != nil {
		if ended(err) {
			return nil
		}
		return fmt.Errorf("stash: %s: %w", what, err)
	}
	defer func() { _ = conn.CloseNow() }()

	send := func(m wsMessage) error {
		b, _ := json.Marshal(m)
		return conn.Write(ctx, websocket.MessageText, b)
	}
	read := func() (wsMessage, error) {
		var m wsMessage
		_, b, err := conn.Read(ctx)
		if err != nil {
			return m, err
		}
		return m, json.Unmarshal(b, &m)
	}
	if err := send(wsMessage{Type: "connection_init", Payload: json.RawMessage(`{}`)}); err != nil {
		if ended(err) {
			return nil
		}
		return fmt.Errorf("stash: %s: %w", what, err)
	}
	for {
		m, err := read()
		if err != nil {
			if ended(err) {
				return nil
			}
			return fmt.Errorf("stash: %s: waiting for the server's ack: %w", what, err)
		}
		if m.Type == "connection_ack" {
			break
		}
		if m.Type == "ping" {
			_ = send(wsMessage{Type: "pong"})
		}
	}
	payload, _ := json.Marshal(graphqlRequest{Query: query})
	if err := send(wsMessage{ID: "1", Type: "subscribe", Payload: payload}); err != nil {
		if ended(err) {
			return nil
		}
		return fmt.Errorf("stash: %s: %w", what, err)
	}
	for {
		m, err := read()
		if err != nil {
			if ended(err) {
				_ = conn.Close(websocket.StatusNormalClosure, "")
				return nil
			}
			return fmt.Errorf("stash: %s: %w", what, c.redact(err))
		}
		switch m.Type {
		case "ping":
			_ = send(wsMessage{Type: "pong"})
		case "next":
			var p struct {
				Data   map[string]T   `json:"data"`
				Errors []GraphQLError `json:"errors"`
			}
			if err := json.Unmarshal(m.Payload, &p); err != nil {
				return fmt.Errorf("stash: decoding %s: %w", field, err)
			}
			if len(p.Errors) > 0 {
				return fmt.Errorf("stash: %s: %w", what, c.apiError(p.Errors, http.StatusOK))
			}
			if err := fn(p.Data[field]); err != nil {
				_ = send(wsMessage{ID: "1", Type: "complete"})
				return err
			}
		case "error":
			var errs []GraphQLError
			_ = json.Unmarshal(m.Payload, &errs)
			return fmt.Errorf("stash: %s: %w", what, c.apiError(errs, http.StatusOK))
		case "complete":
			return nil
		}
	}
}

func (c *Client) dialWebsocket(ctx context.Context) (*websocket.Conn, error) {
	u := c.endpoint
	switch {
	case strings.HasPrefix(u, "https://"):
		u = "wss://" + strings.TrimPrefix(u, "https://")
	case strings.HasPrefix(u, "http://"):
		u = "ws://" + strings.TrimPrefix(u, "http://")
	}
	// The stream outlives any request timeout, so it gets a copy of the
	// caller's client without one.
	hc := c.httpClient()
	hc.Timeout = 0
	header := http.Header{}
	probe, _ := http.NewRequest(http.MethodGet, c.endpoint, nil)
	c.authorize(probe)
	for k, v := range probe.Header {
		header[k] = v
	}
	conn, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{
		HTTPClient:   hc,
		HTTPHeader:   header,
		Subprotocols: []string{"graphql-transport-ws"},
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		if resp != nil && (resp.StatusCode < 200 || resp.StatusCode > 299) {
			return nil, &HTTPError{StatusCode: resp.StatusCode, Status: resp.Status}
		}
		return nil, c.redact(err)
	}
	if conn.Subprotocol() != "graphql-transport-ws" {
		_ = conn.Close(websocket.StatusProtocolError, "")
		return nil, errors.New("the server does not speak graphql-transport-ws")
	}
	conn.SetReadLimit(c.maxBytes)
	return conn, nil
}
