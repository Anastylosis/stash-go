package stash

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Tags, performers and studios all follow the same three-step shape:
// find by exact name, create, or ensure (find-then-create). Ensure is what
// callers pushing scraped metadata almost always want.

// FindTagIDByName returns the ID of the tag with this exact name. Stash's own name
// filter treats "_" and "%" as wildcards, so the returned name is checked
// here; case is ignored, as Stash does when it enforces unique names.
func (c *Client) FindTagIDByName(ctx context.Context, name string) (id string, found bool, err error) {
	return c.findNamed(ctx, "findTags", "tag_filter", "tags", name)
}

// FindTagIDByAlias returns the ID of a tag carrying this alias. Stash treats
// aliases as first-class, so a tag can be present under a name the caller does
// not know — checking aliases before creating avoids duplicates.
//
// Only a tag with exactly this alias is returned. Stash compares an alias with
// SQL LIKE, so "_" and "%" in the value are wildcards on the server and case
// is ignored; the aliases that come back are compared here, folding case as
// [Client.FindTagIDByName] does, with an exact-case match winning. Every page is read
// so that wildcard matches cannot crowd the real one out.
func (c *Client) FindTagIDByAlias(ctx context.Context, alias string) (id string, found bool, err error) {
	const q = `query($v: String!, $f: FindFilterType) {
  findTags(tag_filter: { aliases: { value: $v, modifier: EQUALS } }, filter: $f) { tags { id aliases } }
}`
	foldedID := ""
	for page := 1; ; page++ {
		data, err := c.do(ctx, graphqlRequest{Query: q, Variables: map[string]any{
			"v": alias,
			"f": map[string]any{"page": page, "per_page": namedPageSize},
		}})
		if err != nil {
			return "", false, fmt.Errorf("stash: finding tag by alias %q: %w", alias, err)
		}
		var result struct {
			FindTags struct {
				Tags []struct {
					ID      string   `json:"id"`
					Aliases []string `json:"aliases"`
				} `json:"tags"`
			} `json:"findTags"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			return "", false, fmt.Errorf("stash: decoding findTags response: %w", err)
		}
		for _, tag := range result.FindTags.Tags {
			for _, a := range tag.Aliases {
				switch {
				case a == alias:
					return tag.ID, true, nil
				case foldedID == "" && strings.EqualFold(a, alias):
					foldedID = tag.ID
				}
			}
		}
		if len(result.FindTags.Tags) < namedPageSize {
			return foldedID, foldedID != "", nil
		}
	}
}

// CreateTag creates a tag and returns its ID.
func (c *Client) CreateTag(ctx context.Context, name string) (string, error) {
	return c.create(ctx, "tagCreate", "TagCreateInput", name)
}

// EnsureTag returns the ID of a tag with this name, creating it if neither the
// name nor an alias matches.
func (c *Client) EnsureTag(ctx context.Context, name string) (string, error) {
	if id, found, err := c.FindTagIDByName(ctx, name); err != nil || found {
		return id, err
	}
	if id, found, err := c.FindTagIDByAlias(ctx, name); err != nil || found {
		return id, err
	}
	return c.CreateTag(ctx, name)
}

// FindPerformerIDByName returns the ID of the performer with this exact name, checked
// as for [Client.FindTagIDByName]. Where several share it, an exact-case match wins.
func (c *Client) FindPerformerIDByName(ctx context.Context, name string) (id string, found bool, err error) {
	return c.findNamed(ctx, "findPerformers", "performer_filter", "performers", name)
}

// CreatePerformer creates a performer and returns its ID.
func (c *Client) CreatePerformer(ctx context.Context, name string) (string, error) {
	return c.create(ctx, "performerCreate", "PerformerCreateInput", name)
}

// EnsurePerformer returns the ID of a performer with this name, creating it if
// absent.
func (c *Client) EnsurePerformer(ctx context.Context, name string) (string, error) {
	if id, found, err := c.FindPerformerIDByName(ctx, name); err != nil || found {
		return id, err
	}
	return c.CreatePerformer(ctx, name)
}

// FindStudioIDByName returns the ID of the studio with this exact name, checked as for
// [Client.FindTagIDByName].
func (c *Client) FindStudioIDByName(ctx context.Context, name string) (id string, found bool, err error) {
	return c.findNamed(ctx, "findStudios", "studio_filter", "studios", name)
}

// CreateStudio creates a studio and returns its ID.
func (c *Client) CreateStudio(ctx context.Context, name string) (string, error) {
	return c.create(ctx, "studioCreate", "StudioCreateInput", name)
}

// EnsureStudio returns the ID of a studio with this name, creating it if
// absent.
func (c *Client) EnsureStudio(ctx context.Context, name string) (string, error) {
	if id, found, err := c.FindStudioIDByName(ctx, name); err != nil || found {
		return id, err
	}
	return c.CreateStudio(ctx, name)
}

// namedPageSize is how many candidates findNamed reads per request.
const namedPageSize = 100

// findNamed looks a name up and returns only an entity whose own name is the
// one asked for.
//
// Stash implements EQUALS on a string as SQL LIKE, so "_" and "%" in the value
// are wildcards and the comparison ignores case: "fss_import" also returns
// "fssXimport". The filter therefore only narrows the candidates, and the
// names that come back are compared here. The comparison folds case because
// Stash refuses a second tag or studio whose name differs only in case, so
// "joi" must find "JOI" rather than try to create it. A candidate that
// matches exactly wins over one that differs in case, and every page is read
// so that wildcard matches cannot crowd the real one out.
func (c *Client) findNamed(ctx context.Context, query, filterArg, listField, name string) (string, bool, error) {
	q := fmt.Sprintf(
		`query($v: String!, $f: FindFilterType) { %s(%s: { name: { value: $v, modifier: EQUALS } }, filter: $f) { %s { id name } } }`,
		query, filterArg, listField,
	)
	foldedID := ""
	for page := 1; ; page++ {
		data, err := c.do(ctx, graphqlRequest{Query: q, Variables: map[string]any{
			"v": name,
			"f": map[string]any{"page": page, "per_page": namedPageSize},
		}})
		if err != nil {
			return "", false, fmt.Errorf("stash: %s %q: %w", query, name, err)
		}
		items, err := decodeNamed(data, query, listField)
		if err != nil {
			return "", false, err
		}
		for _, it := range items {
			switch {
			case it.Name == name:
				return it.ID, true, nil
			case foldedID == "" && strings.EqualFold(it.Name, name):
				foldedID = it.ID
			}
		}
		if len(items) < namedPageSize {
			return foldedID, foldedID != "", nil
		}
	}
}

func (c *Client) create(ctx context.Context, mutation, inputType, name string) (string, error) {
	q := fmt.Sprintf(`mutation($input: %s!) { %s(input: $input) { id } }`, inputType, mutation)
	data, err := c.do(ctx, graphqlRequest{
		Query:     q,
		Variables: map[string]any{"input": map[string]any{"name": name}},
	})
	if err != nil {
		return "", fmt.Errorf("stash: %s %q: %w", mutation, name, err)
	}
	var result map[string]struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("stash: decoding %s response: %w", mutation, err)
	}
	created, ok := result[mutation]
	if !ok || created.ID == "" {
		return "", fmt.Errorf("stash: %s %q returned no id", mutation, name)
	}
	return created.ID, nil
}

type namedItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func decodeNamed(data json.RawMessage, query, listField string) ([]namedItem, error) {
	var outer map[string]map[string][]namedItem
	if err := json.Unmarshal(data, &outer); err != nil {
		return nil, fmt.Errorf("stash: decoding %s response: %w", query, err)
	}
	return outer[query][listField], nil
}

// wrapMissing attaches the name to a not-found sentinel, so the error says
// which lookup failed rather than only that one did.
func wrapMissing(sentinel error, name string) error {
	return fmt.Errorf("%w: %q", sentinel, name)
}
