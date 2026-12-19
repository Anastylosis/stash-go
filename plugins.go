package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// Plugin is one plugin the server has loaded.
type Plugin struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Version     string `json:"version"`
	Enabled     bool   `json:"enabled"`
}

// Plugins returns every plugin the server has loaded, enabled or not.
func (c *Client) Plugins(ctx context.Context) ([]Plugin, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `{ plugins { id name description url version enabled } }`,
	})
	if err != nil {
		return nil, fmt.Errorf("stash: listing plugins: %w", err)
	}
	var result struct {
		Plugins []Plugin `json:"plugins"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding plugins: %w", err)
	}
	return result.Plugins, nil
}

// SetPluginsEnabled enables and disables plugins by id.
func (c *Client) SetPluginsEnabled(ctx context.Context, enabled map[string]bool) error {
	if len(enabled) == 0 {
		return nil
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($m: BoolMap!) { setPluginsEnabled(enabledMap: $m) }`,
		Variables: map[string]any{"m": enabled},
	})
	if err != nil {
		return fmt.Errorf("stash: enabling plugins: %w", err)
	}
	return nil
}

// ReloadPlugins makes the server re-read its plugin directory.
func (c *Client) ReloadPlugins(ctx context.Context) error {
	if _, err := c.do(ctx, graphqlRequest{Query: `mutation { reloadPlugins }`}); err != nil {
		return fmt.Errorf("stash: reloading plugins: %w", err)
	}
	return nil
}

// RunPluginOperation calls a plugin's raw entry point and returns its answer
// undecoded.
func (c *Client) RunPluginOperation(ctx context.Context, pluginID string, args map[string]any) (json.RawMessage, error) {
	if pluginID == "" {
		return nil, fmt.Errorf("stash: running plugin operation: no plugin id given")
	}
	data, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($plugin_id: ID!, $args: Map) { runPluginOperation(plugin_id: $plugin_id, args: $args) }`,
		Variables: map[string]any{"plugin_id": pluginID, "args": args},
	})
	if err != nil {
		return nil, fmt.Errorf("stash: running plugin operation: %w", err)
	}
	var result struct {
		RunPluginOperation json.RawMessage `json:"runPluginOperation"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding plugin operation result: %w", err)
	}
	return result.RunPluginOperation, nil
}

// InterfaceConfig returns the named fields of the interface configuration.
func (c *Client) InterfaceConfig(ctx context.Context, fields ...string) (map[string]any, error) {
	return c.configSection(ctx, "interface", fields)
}

// ConfigureInterface writes the given ConfigInterfaceInput keys and leaves the
// rest alone.
func (c *Client) ConfigureInterface(ctx context.Context, settings map[string]any) error {
	return c.configure(ctx, "configureInterface", "ConfigInterfaceInput", settings)
}

// isFieldName reports whether s is a plain GraphQL field name.
func isFieldName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

// PluginTask is one task a loaded plugin offers in the task list.
type PluginTask struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Plugin carries only ID and Name.
	Plugin Plugin `json:"plugin"`
}

// PluginTasks lists the tasks every loaded plugin offers.
func (c *Client) PluginTasks(ctx context.Context) ([]PluginTask, error) {
	return result[[]PluginTask](ctx, c, "listing plugin tasks",
		`{ pluginTasks { name description plugin { id name } } }`, nil, "pluginTasks")
}

// RunPluginTask runs a plugin task as a job and returns its id. taskName
// picks one of the plugin's tasks (its default arguments apply, then args);
// empty runs the plugin with args alone. description labels the job.
func (c *Client) RunPluginTask(ctx context.Context, pluginID, taskName, description string, args map[string]any) (jobID string, err error) {
	if pluginID == "" {
		return "", fmt.Errorf("stash: running plugin task: no plugin id")
	}
	vars := map[string]any{"id": pluginID}
	if taskName != "" {
		vars["task"] = taskName
	}
	if description != "" {
		vars["desc"] = description
	}
	if args != nil {
		vars["args"] = args
	}
	return result[string](ctx, c, "running task of plugin "+pluginID,
		`mutation($id: ID!, $task: String, $desc: String, $args: Map) { runPluginTask(plugin_id: $id, task_name: $task, description: $desc, args_map: $args) }`,
		vars, "runPluginTask")
}
