package stash

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strings"
)

// ErrNotFound is what [Client.Fetch] returns for a 404.
var ErrNotFound = errors.New("stash: not found")

// Fetch streams one of the server's plain HTTP resources to w, authenticated,
// and returns its content type and length. url may be absolute or a path.
func (c *Client) Fetch(ctx context.Context, url string, w io.Writer) (contentType string, n int64, err error) {
	loc, err := c.resolveServerURL(url)
	if err != nil {
		return "", 0, err
	}
	if ref, err := neturl.Parse(url); err == nil && ref.Path == "" {
		// The server root would answer with the web UI's page.
		return "", 0, errors.New("stash: fetching: the URL has no path")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc.String(), nil)
	if err != nil {
		return "", 0, fmt.Errorf("stash: building request for %s: %w", loc.Path, c.redact(err))
	}
	c.authorize(req)

	resp, err := c.mediaClient().Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("stash: fetching %s: %w", loc.Path, c.explainTimeout(ctx, c.redact(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	if err := loginRedirect(resp); err != nil {
		return "", 0, fmt.Errorf("stash: fetching %s: %w", loc.Path, err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return "", 0, fmt.Errorf("stash: fetching %s: %w", loc.Path, ErrNotFound)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return "", 0, &HTTPError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Body:       c.redactString(strings.TrimSpace(string(b))),
		}
	}

	contentType = resp.Header.Get("Content-Type")
	n, err = io.Copy(w, resp.Body)
	if err != nil {
		return contentType, n, fmt.Errorf("stash: fetching %s: %w", loc.Path, c.explainTimeout(ctx, c.redact(err)))
	}
	return contentType, n, nil
}

// mediaClient is the caller's HTTP client, except that it stops at a
// redirect to Stash's login page, which is how Stash answers an
// unauthenticated request for media; followed, it would be a successful
// download of the login HTML.
func (c *Client) mediaClient() *http.Client {
	hc := c.httpClient()
	next := hc.CheckRedirect
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if isLoginPath(req.URL.Path) {
			return http.ErrUseLastResponse
		}
		return next(req, via)
	}
	return hc
}

func isLoginPath(p string) bool { return p == "/login" || strings.HasSuffix(p, "/login") }

// loginRedirect turns a redirect to the login page into a 401.
func loginRedirect(resp *http.Response) error {
	if resp.StatusCode < 300 || resp.StatusCode > 399 {
		return nil
	}
	if loc, err := resp.Location(); err == nil && isLoginPath(loc.Path) {
		return &HTTPError{StatusCode: http.StatusUnauthorized, Status: "401 Unauthorized",
			Body: "the server redirected to its login page: the credential or session was not accepted"}
	}
	return nil
}
