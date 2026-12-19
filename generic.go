package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// result runs a request and decodes data[name] into T.
func result[T any](ctx context.Context, c *Client, what, query string, vars map[string]any, name string) (T, error) {
	var zero T
	data, err := c.do(ctx, graphqlRequest{Query: query, Variables: vars})
	if err != nil {
		return zero, fmt.Errorf("stash: %s: %w", what, err)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		return zero, fmt.Errorf("stash: decoding %s: %w", what, err)
	}
	var v T
	if raw, ok := out[name]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &v); err != nil {
			return zero, fmt.Errorf("stash: decoding %s: %w", what, err)
		}
	}
	return v, nil
}

// findByID fetches root(id: $id) { selection }; found is false on null.
func findByID[T any](ctx context.Context, c *Client, root, selection, id string) (*T, bool, error) {
	v, err := result[*T](ctx, c, "finding "+root+" "+id,
		`query($id: ID!) { `+root+`(id: $id) {`+selection+`} }`, map[string]any{"id": id}, root)
	if err != nil || v == nil {
		return nil, false, err
	}
	return v, true, nil
}

// page is one find query's paging: root(filter, <filterArg>) { count <list> }.
type page struct {
	root, list, filterArg, filterType, sort string
}

func findPage[T any](ctx context.Context, c *Client, p page, selection string, criteria map[string]any, pg, perPage int) ([]T, int, error) {
	q := `query($filter: FindFilterType, $f: ` + p.filterType + `) { ` + p.root +
		`(filter: $filter, ` + p.filterArg + `: $f) { count ` + p.list + ` {` + selection + `} } }`
	r, err := result[map[string]json.RawMessage](ctx, c, "finding "+p.list+fmt.Sprintf(" (page %d)", pg), q, map[string]any{
		"filter": map[string]any{"page": pg, "per_page": perPage, "sort": p.sort, "direction": "ASC"},
		"f":      criteria,
	}, p.root)
	if err != nil {
		return nil, 0, err
	}
	var count int
	var items []T
	if err := json.Unmarshal(r["count"], &count); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding %s count: %w", p.list, err)
	}
	if err := json.Unmarshal(r[p.list], &items); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding %s: %w", p.list, err)
	}
	return items, count, nil
}

// mutateID runs mutation(input: $input) { id } and returns the id.
func mutateID(ctx context.Context, c *Client, mutation, inputType string, input map[string]any) (string, error) {
	r, err := result[*struct {
		ID string `json:"id"`
	}](ctx, c, mutation, `mutation($input: `+inputType+`!) { `+mutation+`(input: $input) { id } }`,
		map[string]any{"input": input}, mutation)
	if err != nil {
		return "", err
	}
	if r == nil || r.ID == "" {
		return "", fmt.Errorf("stash: %s returned no id", mutation)
	}
	return r.ID, nil
}

// mutate runs a mutation whose answer is ignored.
func mutate(ctx context.Context, c *Client, what, query string, vars map[string]any) error {
	if _, err := c.do(ctx, graphqlRequest{Query: query, Variables: vars}); err != nil {
		return fmt.Errorf("stash: %s: %w", what, err)
	}
	return nil
}
