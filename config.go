package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// Configuration returns the server's whole configuration tree, decoded but not
// modelled.
func (c *Client) Configuration(ctx context.Context) (map[string]any, error) {
	data, err := c.do(ctx, graphqlRequest{Query: `{ configuration { general { databasePath } plugins } }`})
	if err != nil {
		return nil, fmt.Errorf("stash: reading configuration: %w", err)
	}
	var result struct {
		Configuration map[string]any `json:"configuration"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding configuration: %w", err)
	}
	return result.Configuration, nil
}

// PluginSettings returns one plugin's stored settings; an unconfigured or
// unknown plugin gives an empty map.
func (c *Client) PluginSettings(ctx context.Context, pluginID string) (map[string]any, error) {
	data, err := c.do(ctx, graphqlRequest{Query: `{ configuration { plugins } }`})
	if err != nil {
		return nil, fmt.Errorf("stash: reading plugin settings: %w", err)
	}
	var result struct {
		Configuration struct {
			Plugins map[string]json.RawMessage `json:"plugins"`
		} `json:"configuration"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding plugin settings: %w", err)
	}
	raw, ok := result.Configuration.Plugins[pluginID]
	if !ok {
		return map[string]any{}, nil
	}
	settings := map[string]any{}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, fmt.Errorf("stash: decoding settings for plugin %s: %w", pluginID, err)
	}
	return settings, nil
}
