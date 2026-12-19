package stash

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// SystemState is the server's readiness, in Stash's own vocabulary.
type SystemState string

// SystemState values.
const (
	SystemOK SystemState = "OK"
	// SystemSetup means there is no configuration yet; the setup wizard shows.
	SystemSetup SystemState = "SETUP"
	// SystemNeedsMigration means the database is older than the binary; see [Client.Migrate].
	SystemNeedsMigration SystemState = "NEEDS_MIGRATION"
)

// SystemStatus is the server's account of its state and schema versions.
type SystemStatus struct {
	Status SystemState `json:"status"`
	// DatabaseSchema is nil on a server with no database yet.
	DatabaseSchema *int   `json:"databaseSchema"`
	AppSchema      int    `json:"appSchema"`
	DatabasePath   string `json:"databasePath"`
	ConfigPath     string `json:"configPath"`
}

// Ready reports whether the server is set up, migrated and serving.
func (s SystemStatus) Ready() bool { return s.Status == SystemOK }

// SystemStatus asks the server what state it is in; unlike [Client.Ping], it
// tells a server awaiting setup or migration from a ready one.
func (c *Client) SystemStatus(ctx context.Context) (SystemStatus, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `{ systemStatus { status databaseSchema appSchema databasePath configPath } }`,
	})
	if err != nil {
		return SystemStatus{}, fmt.Errorf("stash: reading system status: %w", err)
	}
	var result struct {
		SystemStatus SystemStatus `json:"systemStatus"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return SystemStatus{}, fmt.Errorf("stash: decoding system status: %w", err)
	}
	return result.SystemStatus, nil
}

// ServerVersion is the running build.
type ServerVersion struct {
	// Version is the release tag, empty on a build from source; Hash identifies it then.
	Version   string `json:"version"`
	Hash      string `json:"hash"`
	BuildTime string `json:"build_time"`
}

// ServerVersion returns the build the server is running.
func (c *Client) ServerVersion(ctx context.Context) (ServerVersion, error) {
	data, err := c.do(ctx, graphqlRequest{Query: `{ version { version hash build_time } }`})
	if err != nil {
		return ServerVersion{}, fmt.Errorf("stash: reading version: %w", err)
	}
	var result struct {
		Version ServerVersion `json:"version"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return ServerVersion{}, fmt.Errorf("stash: decoding version: %w", err)
	}
	return result.Version, nil
}

// LatestVersion returns the newest release as a short commit hash and URL; the
// server fetches it from GitHub.
func (c *Client) LatestVersion(ctx context.Context) (shortHash, url string, err error) {
	data, err := c.do(ctx, graphqlRequest{Query: `{ latestversion { shorthash url } }`})
	if err != nil {
		return "", "", fmt.Errorf("stash: reading latest version: %w", err)
	}
	var result struct {
		Latest struct {
			ShortHash string `json:"shorthash"`
			URL       string `json:"url"`
		} `json:"latestversion"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", "", fmt.Errorf("stash: decoding latest version: %w", err)
	}
	return result.Latest.ShortHash, result.Latest.URL, nil
}

// LogEntry is one line from the server's log.
type LogEntry struct {
	Time string `json:"time"`
	// Level: "Trace", "Debug", "Info", "Progress", "Warning" or "Error".
	Level   string `json:"level"`
	Message string `json:"message"`
}

// Logs returns the server's in-memory ring of recent entries, newest first.
func (c *Client) Logs(ctx context.Context) ([]LogEntry, error) {
	data, err := c.do(ctx, graphqlRequest{Query: `{ logs { time level message } }`})
	if err != nil {
		return nil, fmt.Errorf("stash: reading logs: %w", err)
	}
	var result struct {
		Logs []LogEntry `json:"logs"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding logs: %w", err)
	}
	return result.Logs, nil
}

// GeneralConfig returns the named fields of the server's general configuration.
func (c *Client) GeneralConfig(ctx context.Context, fields ...string) (map[string]any, error) {
	if len(fields) == 0 {
		return nil, fmt.Errorf("stash: reading general configuration: no fields requested")
	}
	for _, f := range fields {
		if !isFieldName(f) {
			return nil, fmt.Errorf("stash: reading general configuration: %q is not a field name", f)
		}
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `{ configuration { general { ` + strings.Join(fields, " ") + ` } } }`,
	})
	if err != nil {
		return nil, fmt.Errorf("stash: reading general configuration: %w", err)
	}
	var result struct {
		Configuration struct {
			General map[string]any `json:"general"`
		} `json:"configuration"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding general configuration: %w", err)
	}
	return result.Configuration.General, nil
}

// ConfigureGeneral writes the given ConfigGeneralInput keys and leaves the rest
// alone. List values replace, not extend.
func (c *Client) ConfigureGeneral(ctx context.Context, settings map[string]any) error {
	if len(settings) == 0 {
		return nil
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: ConfigGeneralInput!) { configureGeneral(input: $input) { __typename } }`,
		Variables: map[string]any{"input": settings},
	})
	if err != nil {
		return fmt.Errorf("stash: configuring general settings: %w", err)
	}
	return nil
}

// LibraryPath is one library folder the server scans.
type LibraryPath struct {
	Path         string `json:"path"`
	ExcludeVideo bool   `json:"excludeVideo"`
	ExcludeImage bool   `json:"excludeImage"`
}

// LibraryPaths returns the server's library folders, in its own path notation.
func (c *Client) LibraryPaths(ctx context.Context) ([]LibraryPath, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `{ configuration { general { stashes { path excludeVideo excludeImage } } } }`,
	})
	if err != nil {
		return nil, fmt.Errorf("stash: reading library paths: %w", err)
	}
	var result struct {
		Configuration struct {
			General struct {
				Stashes []LibraryPath `json:"stashes"`
			} `json:"general"`
		} `json:"configuration"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding library paths: %w", err)
	}
	return result.Configuration.General.Stashes, nil
}

// GenerateAPIKey replaces the server's API key, invalidating the old one — this
// client's included — and returns the new one.
func (c *Client) GenerateAPIKey(ctx context.Context) (string, error) {
	key, err := c.apiKeyMutation(ctx, false)
	if err != nil {
		return "", fmt.Errorf("stash: generating an API key: %w", err)
	}
	return key, nil
}

// ClearAPIKey removes the server's API key without issuing a new one.
func (c *Client) ClearAPIKey(ctx context.Context) error {
	if _, err := c.apiKeyMutation(ctx, true); err != nil {
		return fmt.Errorf("stash: clearing the API key: %w", err)
	}
	return nil
}

func (c *Client) apiKeyMutation(ctx context.Context, revoke bool) (string, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: GenerateAPIKeyInput!) { generateAPIKey(input: $input) }`,
		Variables: map[string]any{"input": map[string]any{"clear": revoke}},
	})
	if err != nil {
		return "", err
	}
	var result struct {
		Key string `json:"generateAPIKey"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("decoding the API key: %w", err)
	}
	return result.Key, nil
}

// LibraryStats is the server's own tally of what it has indexed.
type LibraryStats struct {
	SceneCount int `json:"scene_count"`
	// ScenesSize is in bytes, ScenesDuration in seconds.
	ScenesSize float64 `json:"scenes_size"`
	// ScenesDuration is the total runtime of every scene, in seconds.
	ScenesDuration float64 `json:"scenes_duration"`
	ImageCount     int     `json:"image_count"`
	ImagesSize     float64 `json:"images_size"`
	GalleryCount   int     `json:"gallery_count"`
	PerformerCount int     `json:"performer_count"`
	StudioCount    int     `json:"studio_count"`
	GroupCount     int     `json:"group_count"`
	TagCount       int     `json:"tag_count"`

	// TotalPlayDuration is in seconds.
	TotalOCount       int     `json:"total_o_count"`
	TotalPlayCount    int     `json:"total_play_count"`
	TotalPlayDuration float64 `json:"total_play_duration"`
	ScenesPlayed      int     `json:"scenes_played"`
}

// LibraryStats reports the server's own counts for the library.
func (c *Client) LibraryStats(ctx context.Context) (LibraryStats, error) {
	data, err := c.do(ctx, graphqlRequest{Query: `{ stats {
		scene_count scenes_size scenes_duration
		image_count images_size gallery_count
		performer_count studio_count group_count tag_count
		total_o_count total_play_count total_play_duration scenes_played
	} }`})
	if err != nil {
		return LibraryStats{}, fmt.Errorf("stash: library stats: %w", err)
	}
	var result struct {
		Stats LibraryStats `json:"stats"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return LibraryStats{}, fmt.Errorf("stash: decoding library stats: %w", err)
	}
	return result.Stats, nil
}
