package stash

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Saved filters store criteria in a notation of their own; see
// docs/usage.md#saved-filters.

// savedSceneCriteria renders a [SceneFilter] the way a saved filter stores it.
func (c *Client) savedSceneCriteria(ctx context.Context, filter SceneFilter) (map[string]any, error) {
	if f := unsavableField(filter); f != "" {
		return nil, fmt.Errorf("stash: saving a scene filter: %s cannot be saved yet; see docs/usage.md#saved-filters", f)
	}
	out := map[string]any{}

	if filter.Organized != nil {
		out["organized"] = map[string]any{
			"modifier": "EQUALS",
			"value":    strconv.FormatBool(*filter.Organized),
		}
	}

	if filter.HasStashID != nil {
		modifier := "IS_NULL"
		if *filter.HasStashID {
			modifier = "NOT_NULL"
		}
		out["stash_id_endpoint"] = map[string]any{
			"modifier": modifier,
			"value":    map[string]any{"endpoint": filter.StashIDEndpoint, "stashID": ""},
		}
	}

	if filter.HasDate != nil {
		modifier := "IS_NULL"
		if *filter.HasDate {
			modifier = "NOT_NULL"
		}
		out["date"] = map[string]any{"modifier": modifier, "value": map[string]any{"value": ""}}
	}
	switch {
	case filter.DateAfter != "" && filter.DateBefore != "":
		out["date"] = map[string]any{"modifier": "BETWEEN",
			"value": map[string]any{"value": filter.DateAfter, "value2": filter.DateBefore}}
	case filter.DateAfter != "":
		out["date"] = map[string]any{"modifier": "GREATER_THAN",
			"value": map[string]any{"value": filter.DateAfter}}
	case filter.DateBefore != "":
		out["date"] = map[string]any{"modifier": "LESS_THAN",
			"value": map[string]any{"value": filter.DateBefore}}
	}

	if filter.PathContains != "" {
		out["path"] = contains(filter.PathContains)
	}

	if len(filter.TagNames) > 0 && len(filter.ExcludeTagNames) > 0 {
		return nil, errTwoTagFilters
	}
	for _, tags := range []struct {
		names    []string
		modifier string
	}{
		{filter.TagNames, "INCLUDES_ALL"},
		{filter.ExcludeTagNames, "EXCLUDES"},
	} {
		if len(tags.names) == 0 {
			continue
		}
		items, err := c.labelled(ctx, tags.names, c.FindTagIDByName, ErrTagNotFound)
		if err != nil {
			return nil, err
		}
		out["tags"] = map[string]any{
			"modifier": tags.modifier,
			"value":    map[string]any{"depth": 0, "items": items},
		}
	}

	if filter.PerformerName != "" {
		items, err := c.labelled(ctx, []string{filter.PerformerName}, c.FindPerformerIDByName, ErrPerformerNotFound)
		if err != nil {
			return nil, err
		}
		out["performers"] = map[string]any{
			"modifier": "INCLUDES_ALL",
			"value":    map[string]any{"items": items},
		}
	}

	if filter.StudioName != "" {
		items, err := c.labelled(ctx, []string{filter.StudioName}, c.FindStudioIDByName, ErrStudioNotFound)
		if err != nil {
			return nil, err
		}
		out["studios"] = map[string]any{
			"modifier": "INCLUDES_ALL",
			"value":    map[string]any{"depth": 0, "items": items},
		}
	}
	return out, nil
}

type finder func(ctx context.Context, name string) (string, bool, error)

// labelled turns names into the {id, label} pairs a saved filter lists, the
// label percent-encoded as Stash writes it.
func (c *Client) labelled(ctx context.Context, names []string, find finder, missing error) ([]map[string]any, error) {
	items := make([]map[string]any, 0, len(names))
	for _, name := range names {
		id, found, err := find(ctx, name)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, wrapMissing(missing, name)
		}
		item := map[string]any{"label": url.PathEscape(name)}
		if n, err := strconv.Atoi(id); err == nil {
			item["id"] = n
		} else {
			item["id"] = id
		}
		items = append(items, item)
	}
	return items, nil
}

// unsavableField names the first set SceneFilter field the saved-filter
// notation is not rendered for, or "".
func unsavableField(f SceneFilter) string {
	for _, c := range []struct {
		name string
		set  bool
	}{
		{"TitleContains", f.TitleContains != ""},
		{"Missing", f.Missing != ""},
		{"Resolution", f.Resolution != "" || f.ResolutionBelow != "" || f.ResolutionAbove != ""},
		{"DurationMin/DurationMax", f.DurationMin != 0 || f.DurationMax != 0},
		{"MultiFile", f.MultiFile != nil},
		{"UpdatedAfter", f.UpdatedAfter != ""},
		{"Criteria", len(f.Criteria) > 0},
	} {
		if c.set {
			return c.name
		}
	}
	return ""
}
