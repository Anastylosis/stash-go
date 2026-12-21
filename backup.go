package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// BackupOptions configures a database backup.
type BackupOptions struct {
	// IncludeBlobs includes blobs stored on the filesystem.
	IncludeBlobs bool
}

// BackupDatabase writes a backup on the server. serverPath is empty on Stash
// 0.32, which reports no path; see docs/usage.md#backing-up-the-database.
func (c *Client) BackupDatabase(ctx context.Context, opts BackupOptions) (serverPath string, err error) {
	path, err := c.backup(ctx, opts, false)
	if err != nil {
		return "", fmt.Errorf("stash: backing up database: %w", err)
	}
	return path, nil
}

// DownloadBackup backs up the database and streams it to w, returning the
// server's name for it and the bytes written. Use an HTTP client without a
// timeout.
func (c *Client) DownloadBackup(ctx context.Context, opts BackupOptions, w io.Writer) (name string, written int64, err error) {
	raw, err := c.backup(ctx, opts, true)
	if err != nil {
		return "", 0, fmt.Errorf("stash: backing up database: %w", err)
	}
	return c.downloadServerFile(ctx, raw, w, "backup")
}

// downloadServerFile streams a file the server has just written and handed
// back a URL for.
func (c *Client) downloadServerFile(ctx context.Context, raw string, w io.Writer, what string) (name string, written int64, err error) {
	loc, err := c.resolveServerURL(raw)
	if err != nil {
		return "", 0, err
	}
	name = loc.Path[strings.LastIndex(loc.Path, "/")+1:]

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc.String(), nil)
	if err != nil {
		return name, 0, fmt.Errorf("stash: building %s download request: %w", what, err)
	}
	c.authorize(req)

	resp, err := c.mediaClient().Do(req)
	if err != nil {
		return name, 0, fmt.Errorf("stash: downloading %s: %w", what, c.explainTimeout(ctx, c.redact(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	if err := loginRedirect(resp); err != nil {
		return name, 0, fmt.Errorf("stash: downloading %s: %w", what, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return name, 0, &HTTPError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Body:       c.redactString(strings.TrimSpace(string(b))),
		}
	}

	written, err = io.Copy(w, resp.Body)
	if err != nil {
		return name, written, fmt.Errorf("stash: downloading %s: %w", what, c.explainTimeout(ctx, c.redact(err)))
	}
	return name, written, nil
}

func (c *Client) backup(ctx context.Context, opts BackupOptions, download bool) (string, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `mutation($input: BackupDatabaseInput!) { backupDatabase(input: $input) }`,
		Variables: map[string]any{"input": map[string]any{
			"download":     download,
			"includeBlobs": opts.IncludeBlobs,
		}},
	})
	if err != nil {
		return "", err
	}
	var result struct {
		BackupDatabase *string `json:"backupDatabase"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("decoding backup result: %w", err)
	}
	if result.BackupDatabase == nil || *result.BackupDatabase == "" {
		if !download {
			return "", nil // Stash answers null when it was not asked for a link
		}
		return "", errors.New("server reported no backup")
	}
	return *result.BackupDatabase, nil
}

// resolveServerURL re-roots a server-made URL on this client's address.
func (c *Client) resolveServerURL(raw string) (*url.URL, error) {
	ref, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("stash: parsing server URL: %w", c.redact(err))
	}
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("stash: parsing server URL %q: %w", c.baseURL, err)
	}
	return base.ResolveReference(&url.URL{Path: ref.Path, RawQuery: ref.RawQuery}), nil
}

// explainTimeout names the HTTP client's own timeout when that, rather than
// the caller's context, ended a call.
func (c *Client) explainTimeout(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	// Before the headers this is a *url.Error, in the body it is not.
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() && c.http.Timeout > 0 {
		return fmt.Errorf("%w (the HTTP client's %s timeout covers the whole call, not just the response headers; pass one without a timeout via WithHTTPClient and bound the run with ctx instead)", err, c.http.Timeout)
	}
	return err
}
