package stash

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc.String(), nil)
	if err != nil {
		return "", 0, fmt.Errorf("stash: building request for %s: %w", loc, err)
	}
	c.authorize(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("stash: fetching %s: %w", loc.Path, c.explainTimeout(ctx, c.redact(err)))
	}
	defer func() { _ = resp.Body.Close() }()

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
