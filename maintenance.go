package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Migrate runs the schema migration a server in [SystemNeedsMigration] awaits,
// first copying the database to backupPath on the server (empty skips that).
// Irreversible and synchronous: give it an HTTP client without a timeout.
func (c *Client) Migrate(ctx context.Context, backupPath string) error {
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: MigrateInput!) { migrate(input: $input) }`,
		Variables: map[string]any{"input": map[string]any{"backupPath": backupPath}},
	})
	if err != nil {
		return fmt.Errorf("stash: migrating the database: %w", c.explainTimeout(ctx, err))
	}
	return nil
}

// MigrateBlobs moves blobs to wherever blobsPath now says and returns the job
// id; deleteOld removes them from the old place.
func (c *Client) MigrateBlobs(ctx context.Context, deleteOld bool) (jobID string, err error) {
	id, err := c.startJob(ctx, "migrateBlobs", "MigrateBlobsInput", map[string]any{"deleteOld": deleteOld})
	if err != nil {
		return "", err
	}
	return id, nil
}

// MigrateHashNaming renames generated files from MD5 to oshash naming and
// returns the job id.
func (c *Client) MigrateHashNaming(ctx context.Context) (jobID string, err error) {
	id, err := c.simpleJob(ctx, "migrateHashNaming")
	if err != nil {
		return "", fmt.Errorf("stash: migrating hash naming: %w", err)
	}
	return id, nil
}

// ScreenshotMigration configures [Client.MigrateSceneScreenshots].
type ScreenshotMigration struct {
	DeleteFiles       bool
	OverwriteExisting bool
}

// MigrateSceneScreenshots reads an older Stash's screenshot files in as scene
// covers and returns the job id.
func (c *Client) MigrateSceneScreenshots(ctx context.Context, opts ScreenshotMigration) (jobID string, err error) {
	id, err := c.startJob(ctx, "migrateSceneScreenshots", "MigrateSceneScreenshotsInput", map[string]any{
		"deleteFiles":       opts.DeleteFiles,
		"overwriteExisting": opts.OverwriteExisting,
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// AnonymiseDatabase writes an anonymised copy of the database on the server.
// serverPath is empty on Stash 0.32, which reports no path.
func (c *Client) AnonymiseDatabase(ctx context.Context) (serverPath string, err error) {
	path, err := c.anonymise(ctx, false)
	if err != nil {
		return "", fmt.Errorf("stash: anonymising the database: %w", err)
	}
	return path, nil
}

// DownloadAnonymisedDatabase anonymises the database and streams the copy to w.
func (c *Client) DownloadAnonymisedDatabase(ctx context.Context, w io.Writer) (name string, written int64, err error) {
	raw, err := c.anonymise(ctx, true)
	if err != nil {
		return "", 0, fmt.Errorf("stash: anonymising the database: %w", err)
	}
	return c.downloadServerFile(ctx, raw, w, "anonymised database")
}

func (c *Client) anonymise(ctx context.Context, download bool) (string, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: AnonymiseDatabaseInput!) { anonymiseDatabase(input: $input) }`,
		Variables: map[string]any{"input": map[string]any{"download": download}},
	})
	if err != nil {
		return "", err
	}
	var result struct {
		AnonymiseDatabase *string `json:"anonymiseDatabase"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("decoding anonymise result: %w", err)
	}
	if result.AnonymiseDatabase == nil || *result.AnonymiseDatabase == "" {
		if !download {
			return "", nil // as for a backup
		}
		return "", errors.New("server reported no anonymised database")
	}
	return *result.AnonymiseDatabase, nil
}

// DownloadFFMpeg has the server download ffmpeg and ffprobe and returns the job id.
func (c *Client) DownloadFFMpeg(ctx context.Context) (jobID string, err error) {
	id, err := c.simpleJob(ctx, "downloadFFMpeg")
	if err != nil {
		return "", fmt.Errorf("stash: downloading ffmpeg: %w", err)
	}
	return id, nil
}

// simpleJob runs a mutation that takes no input and answers with a job id.
func (c *Client) simpleJob(ctx context.Context, mutation string) (string, error) {
	data, err := c.do(ctx, graphqlRequest{Query: `mutation { ` + mutation + ` }`})
	if err != nil {
		return "", err
	}
	var result map[string]string
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("decoding job id: %w", err)
	}
	return result[mutation], nil
}
