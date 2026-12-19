package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// StashBoxConfig is a stash-box as configured, API key included.
type StashBoxConfig struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"api_key"`
	// MaxRequestsPerMinute of zero means the server's default.
	MaxRequestsPerMinute int `json:"max_requests_per_minute"`
}

// StashBoxConfigs returns the configured stash-boxes with their API keys.
func (c *Client) StashBoxConfigs(ctx context.Context) ([]StashBoxConfig, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `{ configuration { general { stashBoxes { name endpoint api_key max_requests_per_minute } } } }`,
	})
	if err != nil {
		return nil, fmt.Errorf("stash: reading stash-box configuration: %w", err)
	}
	var result struct {
		Configuration struct {
			General struct {
				StashBoxes []StashBoxConfig `json:"stashBoxes"`
			} `json:"general"`
		} `json:"configuration"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding stash-box configuration: %w", err)
	}
	return result.Configuration.General.StashBoxes, nil
}

// SetStashBoxes replaces the configured stash-boxes with exactly this list.
func (c *Client) SetStashBoxes(ctx context.Context, boxes []StashBoxConfig) error {
	list := make([]map[string]any, 0, len(boxes))
	for _, b := range boxes {
		if b.Endpoint == "" {
			return fmt.Errorf("stash: configuring stash-boxes: %q has no endpoint", b.Name)
		}
		list = append(list, map[string]any{
			"name":                    b.Name,
			"endpoint":                b.Endpoint,
			"api_key":                 b.APIKey,
			"max_requests_per_minute": b.MaxRequestsPerMinute,
		})
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: ConfigGeneralInput!) { configureGeneral(input: $input) { __typename } }`,
		Variables: map[string]any{"input": map[string]any{"stashBoxes": list}},
	})
	if err != nil {
		return fmt.Errorf("stash: configuring stash-boxes: %w", err)
	}
	return nil
}

// ValidateStashBox asks the server whether it can reach a stash-box with this
// key.
func (c *Client) ValidateStashBox(ctx context.Context, endpoint, apiKey string) (valid bool, status string, err error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($input: StashBoxInput!) { validateStashBoxCredentials(input: $input) { valid status } }`,
		Variables: map[string]any{"input": map[string]any{
			"endpoint": endpoint, "api_key": apiKey, "name": "",
		}},
	})
	if err != nil {
		return false, "", fmt.Errorf("stash: validating stash-box %s: %w", endpoint, err)
	}
	var result struct {
		Validate struct {
			Valid  bool   `json:"valid"`
			Status string `json:"status"`
		} `json:"validateStashBoxCredentials"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return false, "", fmt.Errorf("stash: decoding stash-box validation: %w", err)
	}
	return result.Validate.Valid, result.Validate.Status, nil
}

// SubmitSceneDraft sends a scene to a stash-box as a draft and returns the
// draft's id.
func (c *Client) SubmitSceneDraft(ctx context.Context, sceneID, endpoint string) (draftID string, err error) {
	return c.submitDraft(ctx, "submitStashBoxSceneDraft", sceneID, endpoint)
}

// SubmitPerformerDraft sends a performer to a stash-box as a draft.
func (c *Client) SubmitPerformerDraft(ctx context.Context, performerID, endpoint string) (draftID string, err error) {
	return c.submitDraft(ctx, "submitStashBoxPerformerDraft", performerID, endpoint)
}

func (c *Client) submitDraft(ctx context.Context, mutation, id, endpoint string) (string, error) {
	if id == "" || endpoint == "" {
		return "", fmt.Errorf("stash: %s: an id and an endpoint are both required", mutation)
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `mutation($input: StashBoxDraftSubmissionInput!) { ` + mutation + `(input: $input) }`,
		Variables: map[string]any{"input": map[string]any{
			"id": id, "stash_box_endpoint": endpoint,
		}},
	})
	if err != nil {
		return "", fmt.Errorf("stash: %s for %s: %w", mutation, id, err)
	}
	var result map[string]*string
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("stash: decoding draft id: %w", err)
	}
	if result[mutation] == nil {
		return "", fmt.Errorf("stash: %s for %s: the stash-box returned no draft id", mutation, id)
	}
	return *result[mutation], nil
}

// SubmitFingerprints sends linked scenes' fingerprints to a stash-box.
func (c *Client) SubmitFingerprints(ctx context.Context, endpoint string, sceneIDs ...string) (ok bool, err error) {
	if endpoint == "" {
		return false, fmt.Errorf("stash: submitting fingerprints: no endpoint")
	}
	if len(sceneIDs) == 0 {
		return false, nil
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `mutation($input: StashBoxFingerprintSubmissionInput!) { submitStashBoxFingerprints(input: $input) }`,
		Variables: map[string]any{"input": map[string]any{
			"scene_ids": sceneIDs, "stash_box_endpoint": endpoint,
		}},
	})
	if err != nil {
		return false, fmt.Errorf("stash: submitting fingerprints: %w", err)
	}
	var result struct {
		Submitted bool `json:"submitStashBoxFingerprints"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return false, fmt.Errorf("stash: decoding fingerprint submission: %w", err)
	}
	return result.Submitted, nil
}
