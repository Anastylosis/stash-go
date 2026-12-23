// Package stash is a Go client for the GraphQL API of a Stash server
// (https://stashapp.cc). See README.md and docs/ for how to use it.
//
//	c := stash.NewClient("http://localhost:9999", stash.WithAPIKey(key))
//	scenes, _, err := c.FindScenes(ctx, stash.SceneFilter{}, 1, 100)
package stash

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TestedStashVersion is the Stash release this version is tested against.
const TestedStashVersion = "v0.32.1"

// DefaultMaxResponseBytes caps how much of a response is read.
const DefaultMaxResponseBytes = 50 << 20 // 50 MiB

// Sentinel errors for a filter naming something that does not exist, which
// Stash itself answers with an empty result.
var (
	ErrPerformerNotFound = errors.New("stash: no such performer")
	ErrStudioNotFound    = errors.New("stash: no such studio")
	ErrTagNotFound       = errors.New("stash: no such tag")

	// Stash takes a single tags criterion.
	errTwoTagFilters     = errors.New("stash: TagNames and ExcludeTagNames cannot both be set")
	errHasDateWithBounds = errors.New("stash: HasDate and DateAfter/DateBefore cannot both be set")
	errTwoResolutions    = errors.New("stash: only one of Resolution, ResolutionBelow and ResolutionAbove can be set")
	errQuoteInEndpoint   = errors.New("stash: a stash-box endpoint cannot contain a single quote")
)

// GraphQLError is one entry from a GraphQL errors array.
type GraphQLError struct {
	Message    string         `json:"message"`
	Path       []any          `json:"path,omitempty"`
	Extensions map[string]any `json:"extensions,omitempty"`
}

// APIError is one or more GraphQL errors in a response that succeeded at the
// HTTP level.
type APIError struct {
	Errors []GraphQLError
	// StatusCode is the HTTP status: 200 for errors from a resolver, 400 for a
	// query Stash rejected before running it.
	StatusCode int
}

// Messages returns the message strings.
func (e *APIError) Messages() []string {
	out := make([]string, len(e.Errors))
	for i, item := range e.Errors {
		out[i] = item.Message
	}
	return out
}

func (e *APIError) Error() string {
	switch len(e.Errors) {
	case 0:
		return "stash api: empty error array"
	case 1:
		return "stash api: " + e.Errors[0].Message
	default:
		return "stash api: " + strings.Join(e.Messages(), "; ")
	}
}

// HTTPError is a non-2xx response; Body holds the start of what the server said.
type HTTPError struct {
	StatusCode int
	Status     string
	Body       string
}

func (e *HTTPError) Error() string {
	if e.Body == "" {
		return "stash: unexpected status " + e.Status
	}
	return "stash: unexpected status " + e.Status + ": " + e.Body
}

const maxErrorBody = 2048

// Client talks to one Stash server. It is safe for concurrent use.
type Client struct {
	baseURL  string
	endpoint string
	apiKey   string
	cookie   *http.Cookie
	http     *http.Client
	maxBytes int64

	capsMu sync.Mutex
	caps   map[string]bool // nil until an introspection succeeds
}

// Option configures a Client.
type Option func(*Client)

// WithAPIKey authenticates as the given API key.
func WithAPIKey(key string) Option {
	return func(c *Client) { c.apiKey = key }
}

// WithCookie authenticates with a session cookie; an API key takes precedence.
func WithCookie(cookie *http.Cookie) Option {
	return func(c *Client) { c.cookie = cookie }
}

// WithHTTPClient supplies the HTTP client for every request. The default has a
// 30s timeout, which caps every context deadline, and no retry.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.http = h
		}
	}
}

// WithMaxResponseBytes overrides [DefaultMaxResponseBytes].
func WithMaxResponseBytes(n int64) Option {
	return func(c *Client) {
		if n > 0 {
			c.maxBytes = n
		}
	}
}

// NewClient returns a client for the Stash server at baseURL, the server root;
// "/graphql" is appended unless already there.
func NewClient(baseURL string, opts ...Option) *Client {
	root := strings.TrimSuffix(strings.TrimSuffix(baseURL, "/"), "/graphql")
	c := &Client{
		baseURL:  root,
		endpoint: root + "/graphql",
		http:     &http.Client{Timeout: 30 * time.Second},
		maxBytes: DefaultMaxResponseBytes,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

type graphqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type graphqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []GraphQLError  `json:"errors"`
}

// Execute runs a raw GraphQL query or mutation and returns the data object.
func (c *Client) Execute(ctx context.Context, query string, variables map[string]any) (json.RawMessage, error) {
	return c.do(ctx, graphqlRequest{Query: query, Variables: variables})
}

func (c *Client) do(ctx context.Context, gql graphqlRequest) (json.RawMessage, error) {
	body, err := json.Marshal(gql)
	if err != nil {
		return nil, fmt.Errorf("stash: marshalling request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("stash: building request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return c.send(req)
}

// send runs a GraphQL request built by the caller and returns its data.
func (c *Client) send(req *http.Request) (json.RawMessage, error) {
	req.Header.Set("Accept", "application/json")
	c.authorize(req)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("stash: %w", c.redact(err))
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes))
		// Stash answers a query it rejects (validation, parse) with 400 and
		// GraphQL errors; anything else keeps the start of the body.
		var gqlResp graphqlResponse
		if json.Unmarshal(b, &gqlResp) == nil && len(gqlResp.Errors) > 0 {
			return nil, c.apiError(gqlResp.Errors, resp.StatusCode)
		}
		if len(b) > maxErrorBody {
			b = b[:maxErrorBody]
		}
		return nil, &HTTPError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Body:       c.redactString(strings.TrimSpace(string(b))),
		}
	}

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("stash: reading response: %w", err)
	}
	if int64(len(respBody)) > c.maxBytes {
		return nil, fmt.Errorf("stash: response exceeds %d bytes", c.maxBytes)
	}

	var gqlResp graphqlResponse
	if err := json.Unmarshal(respBody, &gqlResp); err != nil {
		return nil, fmt.Errorf("stash: parsing response: %w", err)
	}
	if len(gqlResp.Errors) > 0 {
		return nil, c.apiError(gqlResp.Errors, resp.StatusCode)
	}
	return gqlResp.Data, nil
}

// apiError scrubs the API key from each message; some middlewares echo the
// request back on auth failure.
func (c *Client) apiError(errs []GraphQLError, status int) *APIError {
	items := make([]GraphQLError, len(errs))
	for i, e := range errs {
		e.Message = c.redactString(e.Message)
		items[i] = e
	}
	return &APIError{Errors: items, StatusCode: status}
}

// authorize applies the client's credential, on /graphql and plain HTTP routes alike.
func (c *Client) authorize(req *http.Request) {
	switch {
	case c.apiKey != "":
		req.Header.Set("ApiKey", c.apiKey)
	case c.cookie != nil:
		req.AddCookie(c.cookie)
	}
}

// errRedirectHost refuses to resend a GraphQL request, whose body can hold
// passwords and keys, to a host the caller did not name.
var errRedirectHost = errors.New("refusing a redirect to another host; use that host's URL if it is the server")

// httpClient is the caller's HTTP client, except that a redirect to another
// host never carries the API key (net/http drops only its own credential
// headers) and is refused for anything but a GET.
func (c *Client) httpClient() *http.Client {
	hc := *c.http
	next := c.http.CheckRedirect
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !strings.EqualFold(req.URL.Hostname(), via[0].URL.Hostname()) {
			if via[0].Method != http.MethodGet {
				return errRedirectHost
			}
			req.Header.Del("ApiKey")
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &hc
}

func (c *Client) redactString(s string) string {
	if c.apiKey == "" {
		return s
	}
	return strings.ReplaceAll(s, c.apiKey, "[redacted]")
}

// redact scrubs the API key and the query string of any URL in err: Stash
// puts its own key or a signature in the media URLs it hands out.
func (c *Client) redact(err error) error {
	if err == nil {
		return nil
	}
	msg := c.redactString(err.Error())
	var uerr *url.Error
	if errors.As(err, &uerr) {
		if base, query, ok := strings.Cut(c.redactString(uerr.URL), "?"); ok {
			quoted := strconv.Quote(base + "?" + query)
			msg = strings.ReplaceAll(msg, quoted[1:len(quoted)-1], base+"?[redacted]")
		}
	}
	if msg != err.Error() {
		return &redactedError{msg: msg, err: err}
	}
	return err
}

// redactedError prints with the API key scrubbed and still unwraps to the
// original, so errors.Is and errors.As keep working.
type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }

// Ping checks that the server is reachable and answering GraphQL.
func (c *Client) Ping(ctx context.Context) error {
	if _, err := c.do(ctx, graphqlRequest{Query: `{ systemStatus { status } }`}); err != nil {
		return fmt.Errorf("stash: ping: %w", err)
	}
	return nil
}

// Supports reports whether the server's schema has the named field on Scene.
// Only a successful lookup is cached.
func (c *Client) Supports(ctx context.Context, field string) (bool, error) {
	c.capsMu.Lock()
	caps := c.caps
	c.capsMu.Unlock()
	if caps == nil {
		fields, err := c.sceneFields(ctx)
		if err != nil {
			return false, err
		}
		c.capsMu.Lock()
		if c.caps == nil {
			c.caps = fields
		}
		caps = c.caps
		c.capsMu.Unlock()
	}
	return caps[field], nil
}

func (c *Client) sceneFields(ctx context.Context) (map[string]bool, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `{ __type(name: "Scene") { fields { name } } }`,
	})
	if err != nil {
		return nil, fmt.Errorf("stash: introspecting Scene: %w", err)
	}
	var result struct {
		Type struct {
			Fields []struct {
				Name string `json:"name"`
			} `json:"fields"`
		} `json:"__type"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding introspection: %w", err)
	}
	fields := make(map[string]bool, len(result.Type.Fields))
	for _, f := range result.Type.Fields {
		fields[f.Name] = true
	}
	return fields, nil
}
