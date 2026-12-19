package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// BatchTagTarget is what a stash-box batch tag job works on.
type BatchTagTarget string

// BatchTagTarget values.
const (
	BatchTagPerformers BatchTagTarget = "stashBoxBatchPerformerTag"
	BatchTagStudios    BatchTagTarget = "stashBoxBatchStudioTag"
	BatchTagTags       BatchTagTarget = "stashBoxBatchTagTag"
)

// BatchTagOptions selects what a batch tag job covers and may change. IDs and
// Names are alternatives.
type BatchTagOptions struct {
	// Endpoint is the stash-box GraphQL URL. Required.
	Endpoint string

	// IDs restricts the job; empty means every entity of that kind.
	IDs   []string
	Names []string

	// Refresh revisits entities that already carry a stash id for this endpoint.
	Refresh bool

	// ExcludeFields are the box's field names the job must not write.
	ExcludeFields []string

	// MergeFields adds to stored values instead of replacing ("aliases", "urls").
	MergeFields []string

	// CreateParent creates a missing parent studio; studios only.
	CreateParent bool
}

// StashBoxBatchTag starts Stash's batch tagger and returns the job id. What it
// writes is not reviewable in advance.
func (c *Client) StashBoxBatchTag(ctx context.Context, target BatchTagTarget, opts BatchTagOptions) (jobID string, err error) {
	switch target {
	case BatchTagPerformers, BatchTagStudios, BatchTagTags:
	default:
		return "", fmt.Errorf("stash: batch tagging: %q is not a target", target)
	}
	if opts.Endpoint == "" {
		return "", fmt.Errorf("stash: batch tagging: no stash-box endpoint")
	}
	if len(opts.IDs) > 0 && len(opts.Names) > 0 {
		return "", fmt.Errorf("stash: batch tagging: ids and names are alternatives, not a pair")
	}

	input := map[string]any{
		"stash_box_endpoint": opts.Endpoint,
		"refresh":            opts.Refresh,
		"createParent":       opts.CreateParent,
	}
	if len(opts.IDs) > 0 {
		input["ids"] = opts.IDs
	}
	if len(opts.Names) > 0 {
		input["names"] = opts.Names
	}
	if len(opts.ExcludeFields) > 0 {
		input["exclude_fields"] = opts.ExcludeFields
	}
	if len(opts.MergeFields) > 0 {
		input["merge_fields"] = opts.MergeFields
	}

	data, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: StashBoxBatchTagInput!) { ` + string(target) + `(input: $input) }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return "", fmt.Errorf("stash: batch tagging with %s: %w", target, err)
	}
	var result map[string]string
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("stash: decoding job id: %w", err)
	}
	return result[string(target)], nil
}
