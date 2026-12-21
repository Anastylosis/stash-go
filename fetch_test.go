package stash

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchStreamsAndReportsType(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = io.WriteString(w, "\xff\xd8\xff sprite bytes")
	}))
	defer srv.Close()

	var buf bytes.Buffer
	ct, n, err := NewClient(srv.URL).Fetch(context.Background(), "/scene/abc_sprite.jpg", &buf)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if ct != "image/jpeg" {
		t.Errorf("content type = %q", ct)
	}
	if n != int64(buf.Len()) || buf.Len() == 0 {
		t.Errorf("wrote %d bytes, buffer holds %d", n, buf.Len())
	}
}

// Scene paths come back as absolute URLs the server built from the request it
// received, which behind a proxy can name a host this process cannot reach.
func TestFetchReRootsAbsoluteURLs(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.String()
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	_, _, err := NewClient(srv.URL).Fetch(context.Background(),
		"https://stash.example.com/scene/abc_sprite.jpg?t=1", io.Discard)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if path != "/scene/abc_sprite.jpg?t=1" {
		t.Errorf("fetched %q, want the path and query preserved", path)
	}
}

func TestFetchAuthenticates(t *testing.T) {
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("ApiKey")
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	if _, _, err := NewClient(srv.URL, WithAPIKey("secret")).Fetch(context.Background(), "/scene/1/screenshot", io.Discard); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if key != "secret" {
		t.Errorf("ApiKey = %q, want secret", key)
	}
}

// Sprites are generated lazily, so "this scene has none" is an ordinary
// answer a caller skips past rather than a failure.
func TestFetchReportsMissingAsErrNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.NotFound(w, nil)
	}))
	defer srv.Close()

	_, _, err := NewClient(srv.URL).Fetch(context.Background(), "/scene/abc_sprite.jpg", io.Discard)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestFetchReportsOtherStatuses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()

	_, _, err := NewClient(srv.URL).Fetch(context.Background(), "/scene/1/screenshot", io.Discard)
	var herr *HTTPError
	if !errors.As(err, &herr) || herr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("err = %v, want a 401 HTTPError", err)
	}
	if errors.Is(err, ErrNotFound) {
		t.Error("a 401 was reported as ErrNotFound")
	}
}

// net/http drops Authorization and Cookie when a redirect changes host, but
// not a header it does not know.
func TestRedirectToAnotherHostNeverCarriesTheKey(t *testing.T) {
	var keys []string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("ApiKey"))
	}))
	defer other.Close()
	elsewhere := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, WithAPIKey("secret"))

	if _, err := c.Execute(context.Background(), `{ version { version } }`, nil); !errors.Is(err, errRedirectHost) {
		t.Errorf("Execute: err = %v, want the redirect refused", err)
	}
	if len(keys) != 0 {
		t.Errorf("a GraphQL request reached the other host")
	}
	if _, _, err := c.Fetch(context.Background(), "/scene/1/screenshot", io.Discard); err != nil {
		t.Errorf("Fetch: %v", err)
	}
	if err := c.WatchScanComplete(context.Background(), func() error { return nil }); err == nil {
		t.Error("WatchScanComplete: want an error from a host that is no websocket")
	}
	for _, k := range keys {
		if k != "" {
			t.Errorf("the other host got the key %q", k)
		}
	}
	if len(keys) != 2 {
		t.Errorf("the other host saw %d requests, want the fetch and the websocket", len(keys))
	}
}

func TestRedirectOnTheSameHostKeepsTheKey(t *testing.T) {
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/graphql" {
			http.Redirect(w, r, "/stash/graphql", http.StatusPermanentRedirect)
			return
		}
		key = r.Header.Get("ApiKey")
		_, _ = io.WriteString(w, `{"data":{}}`)
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL, WithAPIKey("secret")).Execute(context.Background(), `{ version { version } }`, nil); err != nil {
		t.Fatal(err)
	}
	if key != "secret" {
		t.Errorf("key = %q", key)
	}
}

// Stash puts its own API key in a funscript URL and a signature in stream
// URLs; a cookie client has no key of its own to scrub by.
func TestFetchErrorsHideTheQuery(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", WithCookie(&http.Cookie{Name: "session", Value: "x"}))
	for _, u := range []string{
		"http://stash.test/scene/1/funscript?apikey=SERVERSECRET",
		"/scene/1/stream?cid=a&sig=SERVERSECRET",
		"http://stash.test/%zz?apikey=SERVERSECRET",
	} {
		_, _, err := c.Fetch(context.Background(), u, io.Discard)
		if err == nil {
			t.Fatalf("Fetch(%q): want an error", u)
		}
		if strings.Contains(err.Error(), "SERVERSECRET") {
			t.Errorf("error leaks the query: %v", err)
		}
	}
}

func TestTimeoutMidDownloadIsExplained(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, 1000))
		w.(http.Flusher).Flush()
		<-stop
	}))
	defer srv.Close()
	defer close(stop)
	c := NewClient(srv.URL, WithHTTPClient(&http.Client{Timeout: 100 * time.Millisecond}))
	_, _, err := c.Fetch(context.Background(), "/scene/1/stream", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "WithHTTPClient") {
		t.Errorf("err = %v, want the client's timeout named", err)
	}
}
