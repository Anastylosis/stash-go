package stash

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// wsServer speaks graphql-transport-ws: it acks, pings once, checks the
// subscription against the schema, then sends next for each payload and
// (unless hold) completes.
func wsServer(t *testing.T, payloads []string, hold bool, gotKey *string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotKey != nil {
			*gotKey = r.Header.Get("ApiKey")
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"graphql-transport-ws"}})
		if err != nil {
			t.Errorf("accept: %v", err)
			return
		}
		defer func() { _ = conn.CloseNow() }()
		ctx := r.Context()
		read := func() wsMessage {
			var m wsMessage
			_, b, err := conn.Read(ctx)
			if err == nil {
				_ = json.Unmarshal(b, &m)
			}
			return m
		}
		write := func(m wsMessage) { b, _ := json.Marshal(m); _ = conn.Write(ctx, websocket.MessageText, b) }
		if m := read(); m.Type != "connection_init" {
			t.Errorf("first message = %q", m.Type)
			return
		}
		write(wsMessage{Type: "ping"})
		if m := read(); m.Type != "pong" {
			t.Errorf("answer to ping = %q", m.Type)
		}
		write(wsMessage{Type: "connection_ack"})
		sub := read()
		var req graphqlRequest
		_ = json.Unmarshal(sub.Payload, &req)
		if msg := validateRequest(req.Query, nil); msg != "" {
			t.Errorf("subscription does not validate: %s\n%s", msg, req.Query)
		}
		for _, p := range payloads {
			write(wsMessage{ID: sub.ID, Type: "next", Payload: json.RawMessage(p)})
		}
		if hold {
			_ = read() // until the client completes or goes away
			return
		}
		write(wsMessage{ID: sub.ID, Type: "complete"})
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, WithAPIKey("secret"))
}

func TestWatchJobs(t *testing.T) {
	var key string
	c := wsServer(t, []string{
		`{"data":{"jobsSubscribe":{"type":"ADD","job":{"id":"1","status":"READY"}}}}`,
		`{"data":{"jobsSubscribe":{"type":"REMOVE","job":{"id":"1","status":"FINISHED"}}}}`,
	}, false, &key)
	var got []JobUpdate
	err := c.WatchJobs(context.Background(), func(u JobUpdate) error { got = append(got, u); return nil })
	if err != nil || len(got) != 2 || got[0].Type != "ADD" || got[1].Job.Status != JobFinished {
		t.Fatalf("got %+v, %v", got, err)
	}
	if key != "secret" {
		t.Errorf("ApiKey on the upgrade = %q", key)
	}
}

func TestWatchLogsAndScans(t *testing.T) {
	c := wsServer(t, []string{`{"data":{"loggingSubscribe":[{"time":"t","level":"Info","message":"m"}]}}`}, false, nil)
	var entries []LogEntry
	if err := c.WatchLogs(context.Background(), func(e []LogEntry) error { entries = append(entries, e...); return nil }); err != nil || len(entries) != 1 || entries[0].Message != "m" {
		t.Fatalf("got %+v, %v", entries, err)
	}
	c = wsServer(t, []string{`{"data":{"scanCompleteSubscribe":true}}`}, false, nil)
	n := 0
	if err := c.WatchScanComplete(context.Background(), func() error { n++; return nil }); err != nil || n != 1 {
		t.Fatalf("scans = %d, %v", n, err)
	}
}

func TestWatchStopsWhenTheCallbackFails(t *testing.T) {
	c := wsServer(t, []string{`{"data":{"scanCompleteSubscribe":true}}`}, true, nil)
	stop := errors.New("enough")
	if err := c.WatchScanComplete(context.Background(), func() error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("err = %v", err)
	}
}

func TestWatchReturnsNilWhenTheContextEnds(t *testing.T) {
	c := wsServer(t, nil, true, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := c.WatchJobs(ctx, func(JobUpdate) error { return nil }); err != nil {
		t.Fatalf("err = %v", err)
	}
}

func TestWatchReportsGraphQLErrors(t *testing.T) {
	c := wsServer(t, []string{`{"errors":[{"message":"boom"}]}`}, true, nil)
	var apiErr *APIError
	if err := c.WatchJobs(context.Background(), func(JobUpdate) error { return nil }); !errors.As(err, &apiErr) || apiErr.Messages()[0] != "boom" {
		t.Fatalf("err = %v", err)
	}
}

func TestWatchReportsAFailedUpgrade(t *testing.T) {
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	var httpErr *HTTPError
	if err := c.WatchJobs(context.Background(), func(JobUpdate) error { return nil }); !errors.As(err, &httpErr) || httpErr.StatusCode != 401 {
		t.Fatalf("err = %v", err)
	}
}

// #8: errors arriving over the websocket are scrubbed of the API key too.
func TestWatchScrubsTheAPIKeyFromErrors(t *testing.T) {
	c := wsServer(t, []string{`{"errors":[{"message":"bad key secret in request"}]}`}, true, nil)
	err := c.WatchJobs(context.Background(), func(JobUpdate) error { return nil })
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("err = %v", err)
	}
}

// #13: a clean close by the server ends the stream with nil, as documented.
func TestWatchReturnsNilWhenTheServerClosesCleanly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"graphql-transport-ws"}})
		if err != nil {
			return
		}
		ctx := r.Context()
		_, _, _ = conn.Read(ctx)
		b, _ := json.Marshal(wsMessage{Type: "connection_ack"})
		_ = conn.Write(ctx, websocket.MessageText, b)
		_, _, _ = conn.Read(ctx)
		_ = conn.Close(websocket.StatusNormalClosure, "bye")
	}))
	defer srv.Close()
	if err := NewClient(srv.URL).WatchJobs(context.Background(), func(JobUpdate) error { return nil }); err != nil {
		t.Fatalf("err = %v", err)
	}
}

// #13: a context that ends before the stream starts also returns nil.
func TestWatchReturnsNilWhenTheContextEndsBeforeTheAck(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := wsServer(t, nil, true, nil)
	if err := c.WatchJobs(ctx, func(JobUpdate) error { return nil }); err != nil {
		t.Fatalf("err = %v", err)
	}
}
