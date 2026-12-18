package stash

import (
	"context"
	"fmt"
	"strings"
)

// AddSceneTags adds tags to scenes, leaving the tags they already have alone.
//
// This is not what [SceneUpdate].TagIDs does. That field *replaces* a scene's
// tags, so adding one through it means reading the current list, appending,
// and writing it back — which drops any tag added in between, and drops all
// of them if the read is skipped. Stash's bulk update takes an ADD mode
// instead, and applies it to every scene named in one request.
func (c *Client) AddSceneTags(ctx context.Context, tagIDs []string, sceneIDs ...string) error {
	return c.bulkSceneTags(ctx, "ADD", tagIDs, sceneIDs)
}

// RemoveSceneTags removes tags from scenes, leaving their other tags alone.
// Removing a tag a scene does not have is not an error.
func (c *Client) RemoveSceneTags(ctx context.Context, tagIDs []string, sceneIDs ...string) error {
	return c.bulkSceneTags(ctx, "REMOVE", tagIDs, sceneIDs)
}

// AddScenePerformers adds performers to scenes, leaving the ones they
// already have alone — the same reason [Client.AddSceneTags] exists.
func (c *Client) AddScenePerformers(ctx context.Context, performerIDs []string, sceneIDs ...string) error {
	return c.bulkSceneIDs(ctx, "performer_ids", "ADD", performerIDs, sceneIDs)
}

// RemoveScenePerformers removes performers from scenes, leaving their others
// alone.
func (c *Client) RemoveScenePerformers(ctx context.Context, performerIDs []string, sceneIDs ...string) error {
	return c.bulkSceneIDs(ctx, "performer_ids", "REMOVE", performerIDs, sceneIDs)
}

// AddSceneURLs adds urls to scenes, leaving the ones they already have alone,
// for the same reason as [Client.AddSceneTags]: [SceneUpdate].URLs replaces.
//
// URLs are strings, so the bulk input names them under "values" where ids sit
// under "ids". Whether Stash drops a URL a scene already has is its own
// business; it is not checked here.
func (c *Client) AddSceneURLs(ctx context.Context, urls []string, sceneIDs ...string) error {
	return c.bulkSceneURLs(ctx, "ADD", urls, sceneIDs)
}

// RemoveSceneURLs removes urls from scenes, leaving their other urls alone.
// Removing a url a scene does not have is not an error. Urls are matched as
// whole strings, as Stash stores them.
func (c *Client) RemoveSceneURLs(ctx context.Context, urls []string, sceneIDs ...string) error {
	return c.bulkSceneURLs(ctx, "REMOVE", urls, sceneIDs)
}

func (c *Client) bulkSceneURLs(ctx context.Context, mode string, urls, sceneIDs []string) error {
	if len(urls) == 0 || len(sceneIDs) == 0 {
		return nil
	}
	_, err := c.do(ctx, graphqlRequest{
		Query: `mutation($input: BulkSceneUpdateInput!) { bulkSceneUpdate(input: $input) { id } }`,
		Variables: map[string]any{"input": map[string]any{
			"ids":  sceneIDs,
			"urls": map[string]any{"values": urls, "mode": mode},
		}},
	})
	if err != nil {
		verb := map[string]string{"ADD": "adding", "REMOVE": "removing"}[mode]
		return fmt.Errorf("stash: %s scene urls: %w", verb, err)
	}
	return nil
}

func (c *Client) bulkSceneTags(ctx context.Context, mode string, tagIDs, sceneIDs []string) error {
	return c.bulkSceneIDs(ctx, "tag_ids", mode, tagIDs, sceneIDs)
}

func (c *Client) bulkSceneIDs(ctx context.Context, field, mode string, ids, sceneIDs []string) error {
	if len(ids) == 0 || len(sceneIDs) == 0 {
		// Sending either empty is a request that changes nothing, and Stash
		// need not hear about it.
		return nil
	}
	_, err := c.do(ctx, graphqlRequest{
		Query: `mutation($input: BulkSceneUpdateInput!) { bulkSceneUpdate(input: $input) { id } }`,
		Variables: map[string]any{"input": map[string]any{
			"ids": sceneIDs,
			field: map[string]any{"ids": ids, "mode": mode},
		}},
	})
	if err != nil {
		verb := map[string]string{"ADD": "adding", "REMOVE": "removing"}[mode]
		return fmt.Errorf("stash: %s scene %s: %w", verb, strings.TrimSuffix(field, "_ids"), err)
	}
	return nil
}

// AddPerformerTags adds tags to performers, leaving the tags they already
// have alone, for the reason [Client.AddSceneTags] gives:
// [PerformerUpdate].TagIDs replaces.
func (c *Client) AddPerformerTags(ctx context.Context, tagIDs []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "tag_ids", "ids", "ADD", tagIDs, performerIDs)
}

// RemovePerformerTags removes tags from performers, leaving their other tags
// alone. Removing a tag a performer does not have is not an error.
func (c *Client) RemovePerformerTags(ctx context.Context, tagIDs []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "tag_ids", "ids", "REMOVE", tagIDs, performerIDs)
}

// AddPerformerAliases adds aliases to performers, leaving the ones they
// already have alone. [PerformerUpdate].Aliases replaces.
func (c *Client) AddPerformerAliases(ctx context.Context, aliases []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "alias_list", "values", "ADD", aliases, performerIDs)
}

// RemovePerformerAliases removes aliases from performers, leaving their
// others alone. Aliases are matched as whole strings, as Stash stores them.
func (c *Client) RemovePerformerAliases(ctx context.Context, aliases []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "alias_list", "values", "REMOVE", aliases, performerIDs)
}

// AddPerformerURLs adds urls to performers, leaving the ones they already
// have alone. [PerformerUpdate].URLs replaces.
func (c *Client) AddPerformerURLs(ctx context.Context, urls []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "urls", "values", "ADD", urls, performerIDs)
}

// RemovePerformerURLs removes urls from performers, leaving their others
// alone. Urls are matched as whole strings, as Stash stores them.
func (c *Client) RemovePerformerURLs(ctx context.Context, urls []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "urls", "values", "REMOVE", urls, performerIDs)
}

// SetPerformersFavorite marks performers as favourites, or unmarks them, in
// one request. It touches nothing else about them.
func (c *Client) SetPerformersFavorite(ctx context.Context, favorite bool, performerIDs ...string) error {
	if len(performerIDs) == 0 {
		return nil
	}
	return c.bulkEntity(ctx, performerBulk, "setting performer favourite", map[string]any{
		"ids": performerIDs, "favorite": favorite,
	})
}

// AddStudioTags adds tags to studios, leaving the tags they already have
// alone, for the reason [Client.AddSceneTags] gives.
func (c *Client) AddStudioTags(ctx context.Context, tagIDs []string, studioIDs ...string) error {
	return c.bulkEntityList(ctx, studioBulk, "tag_ids", "ids", "ADD", tagIDs, studioIDs)
}

// RemoveStudioTags removes tags from studios, leaving their other tags alone.
// Removing a tag a studio does not have is not an error.
func (c *Client) RemoveStudioTags(ctx context.Context, tagIDs []string, studioIDs ...string) error {
	return c.bulkEntityList(ctx, studioBulk, "tag_ids", "ids", "REMOVE", tagIDs, studioIDs)
}

// AddStudioURLs adds urls to studios, leaving the ones they already have
// alone. [StudioUpdate].URLs replaces.
func (c *Client) AddStudioURLs(ctx context.Context, urls []string, studioIDs ...string) error {
	return c.bulkEntityList(ctx, studioBulk, "urls", "values", "ADD", urls, studioIDs)
}

// RemoveStudioURLs removes urls from studios, leaving their others alone.
// Urls are matched as whole strings, as Stash stores them.
func (c *Client) RemoveStudioURLs(ctx context.Context, urls []string, studioIDs ...string) error {
	return c.bulkEntityList(ctx, studioBulk, "urls", "values", "REMOVE", urls, studioIDs)
}

// SetStudiosParent makes parentID the parent of every studio named, replacing
// whatever parent each had. It cannot clear a parent: use
// [Client.ClearStudioFields] on one studio for that.
//
// A studio cannot be its own parent, so naming the parent among the children
// is an error here rather than a request Stash has to refuse. A cycle further
// up the tree is Stash's to refuse, and it fails the request.
func (c *Client) SetStudiosParent(ctx context.Context, parentID string, studioIDs ...string) error {
	if parentID == "" {
		return fmt.Errorf("stash: setting studio parent: no parent id")
	}
	if len(studioIDs) == 0 {
		return nil
	}
	for _, id := range studioIDs {
		if id == parentID {
			return fmt.Errorf("stash: setting studio parent: %s cannot be its own parent", id)
		}
	}
	return c.bulkEntity(ctx, studioBulk, "setting studio parent", map[string]any{
		"ids": studioIDs, "parent_id": parentID,
	})
}

// AddTagParents makes the given tags parents of every tag named, leaving the
// parents they already have alone. This is how a parent is set on many tags
// at once.
//
// A tag cannot be its own parent, so naming one among both lists is an error
// here. Longer cycles are Stash's to refuse, and they fail the request.
func (c *Client) AddTagParents(ctx context.Context, parentIDs []string, tagIDs ...string) error {
	return c.bulkTagRelation(ctx, "parent_ids", "ADD", parentIDs, tagIDs)
}

// RemoveTagParents detaches the given parents from every tag named, leaving
// the tags and their other parents alone.
func (c *Client) RemoveTagParents(ctx context.Context, parentIDs []string, tagIDs ...string) error {
	return c.bulkTagRelation(ctx, "parent_ids", "REMOVE", parentIDs, tagIDs)
}

// AddTagChildren makes the given tags children of every tag named, leaving
// the children they already have alone.
func (c *Client) AddTagChildren(ctx context.Context, childIDs []string, tagIDs ...string) error {
	return c.bulkTagRelation(ctx, "child_ids", "ADD", childIDs, tagIDs)
}

// RemoveTagChildren detaches the given children from every tag named,
// leaving the tags and their other children alone.
func (c *Client) RemoveTagChildren(ctx context.Context, childIDs []string, tagIDs ...string) error {
	return c.bulkTagRelation(ctx, "child_ids", "REMOVE", childIDs, tagIDs)
}

// AddTagAliases adds aliases to tags, leaving the ones they already have
// alone. Stash refuses an alias another tag already uses as a name or alias,
// and that fails the whole request.
func (c *Client) AddTagAliases(ctx context.Context, aliases []string, tagIDs ...string) error {
	return c.bulkEntityList(ctx, tagBulk, "aliases", "values", "ADD", aliases, tagIDs)
}

// RemoveTagAliases removes aliases from tags, leaving their others alone.
func (c *Client) RemoveTagAliases(ctx context.Context, aliases []string, tagIDs ...string) error {
	return c.bulkEntityList(ctx, tagBulk, "aliases", "values", "REMOVE", aliases, tagIDs)
}

func (c *Client) bulkTagRelation(ctx context.Context, field, mode string, relatedIDs, tagIDs []string) error {
	for _, rel := range relatedIDs {
		for _, id := range tagIDs {
			if rel == id {
				return fmt.Errorf("stash: %s tag %s: a tag cannot be related to itself", strings.TrimSuffix(field, "_ids"), id)
			}
		}
	}
	return c.bulkEntityList(ctx, tagBulk, field, "ids", mode, relatedIDs, tagIDs)
}

// bulkKind names one entity's bulk mutation.
type bulkKind struct {
	noun, mutation, inputType string
}

var (
	performerBulk = bulkKind{"performer", "bulkPerformerUpdate", "BulkPerformerUpdateInput"}
	studioBulk    = bulkKind{"studio", "bulkStudioUpdate", "BulkStudioUpdateInput"}
	tagBulk       = bulkKind{"tag", "bulkTagUpdate", "BulkTagUpdateInput"}
)

// bulkLabels is what each bulk list field is called in an error.
var bulkLabels = map[string]string{
	"tag_ids": "tags", "alias_list": "aliases", "aliases": "aliases", "urls": "urls",
	"parent_ids": "parents", "child_ids": "children",
}

// bulkEntityList sends one BulkUpdateIds or BulkUpdateStrings field, which
// name their elements "ids" and "values" respectively.
func (c *Client) bulkEntityList(ctx context.Context, kind bulkKind, field, key, mode string, items, entityIDs []string) error {
	if len(items) == 0 || len(entityIDs) == 0 {
		return nil
	}
	verb := map[string]string{"ADD": "adding", "REMOVE": "removing"}[mode]
	return c.bulkEntity(ctx, kind, verb+" "+kind.noun+" "+bulkLabels[field], map[string]any{
		"ids": entityIDs,
		field: map[string]any{key: items, "mode": mode},
	})
}

func (c *Client) bulkEntity(ctx context.Context, kind bulkKind, what string, input map[string]any) error {
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: ` + kind.inputType + `!) { ` + kind.mutation + `(input: $input) { id } }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return fmt.Errorf("stash: %s: %w", what, err)
	}
	return nil
}
