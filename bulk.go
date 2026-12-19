package stash

import (
	"context"
	"fmt"
	"strings"
)

// AddSceneTags adds tags to scenes, keeping the tags they have.
func (c *Client) AddSceneTags(ctx context.Context, tagIDs []string, sceneIDs ...string) error {
	return c.bulkSceneTags(ctx, "ADD", tagIDs, sceneIDs)
}

// RemoveSceneTags removes tags from scenes.
func (c *Client) RemoveSceneTags(ctx context.Context, tagIDs []string, sceneIDs ...string) error {
	return c.bulkSceneTags(ctx, "REMOVE", tagIDs, sceneIDs)
}

// AddScenePerformers adds performers to scenes, keeping the ones they have.
func (c *Client) AddScenePerformers(ctx context.Context, performerIDs []string, sceneIDs ...string) error {
	return c.bulkSceneIDs(ctx, "performer_ids", "ADD", performerIDs, sceneIDs)
}

// RemoveScenePerformers removes performers from scenes.
func (c *Client) RemoveScenePerformers(ctx context.Context, performerIDs []string, sceneIDs ...string) error {
	return c.bulkSceneIDs(ctx, "performer_ids", "REMOVE", performerIDs, sceneIDs)
}

// AddSceneURLs adds urls to scenes, keeping the ones they have.
func (c *Client) AddSceneURLs(ctx context.Context, urls []string, sceneIDs ...string) error {
	return c.bulkSceneURLs(ctx, "ADD", urls, sceneIDs)
}

// RemoveSceneURLs removes urls from scenes.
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

// AddPerformerTags adds tags to performers, keeping the ones they have.
func (c *Client) AddPerformerTags(ctx context.Context, tagIDs []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "tag_ids", "ids", "ADD", tagIDs, performerIDs)
}

// RemovePerformerTags removes tags from performers.
func (c *Client) RemovePerformerTags(ctx context.Context, tagIDs []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "tag_ids", "ids", "REMOVE", tagIDs, performerIDs)
}

// AddPerformerAliases adds aliases to performers, keeping the ones they have.
func (c *Client) AddPerformerAliases(ctx context.Context, aliases []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "alias_list", "values", "ADD", aliases, performerIDs)
}

// RemovePerformerAliases removes aliases from performers.
func (c *Client) RemovePerformerAliases(ctx context.Context, aliases []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "alias_list", "values", "REMOVE", aliases, performerIDs)
}

// AddPerformerURLs adds urls to performers, keeping the ones they have.
func (c *Client) AddPerformerURLs(ctx context.Context, urls []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "urls", "values", "ADD", urls, performerIDs)
}

// RemovePerformerURLs removes urls from performers.
func (c *Client) RemovePerformerURLs(ctx context.Context, urls []string, performerIDs ...string) error {
	return c.bulkEntityList(ctx, performerBulk, "urls", "values", "REMOVE", urls, performerIDs)
}

// SetPerformersFavorite marks or unmarks performers as favourites.
func (c *Client) SetPerformersFavorite(ctx context.Context, favorite bool, performerIDs ...string) error {
	if len(performerIDs) == 0 {
		return nil
	}
	return c.bulkEntity(ctx, performerBulk, "setting performer favourite", map[string]any{
		"ids": performerIDs, "favorite": favorite,
	})
}

// AddStudioTags adds tags to studios, keeping the ones they have.
func (c *Client) AddStudioTags(ctx context.Context, tagIDs []string, studioIDs ...string) error {
	return c.bulkEntityList(ctx, studioBulk, "tag_ids", "ids", "ADD", tagIDs, studioIDs)
}

// RemoveStudioTags removes tags from studios.
func (c *Client) RemoveStudioTags(ctx context.Context, tagIDs []string, studioIDs ...string) error {
	return c.bulkEntityList(ctx, studioBulk, "tag_ids", "ids", "REMOVE", tagIDs, studioIDs)
}

// AddStudioURLs adds urls to studios, keeping the ones they have.
func (c *Client) AddStudioURLs(ctx context.Context, urls []string, studioIDs ...string) error {
	return c.bulkEntityList(ctx, studioBulk, "urls", "values", "ADD", urls, studioIDs)
}

// RemoveStudioURLs removes urls from studios.
func (c *Client) RemoveStudioURLs(ctx context.Context, urls []string, studioIDs ...string) error {
	return c.bulkEntityList(ctx, studioBulk, "urls", "values", "REMOVE", urls, studioIDs)
}

// SetStudiosParent makes parentID the parent of every studio named.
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

// AddTagParents adds parents to every tag named, keeping the ones they have.
func (c *Client) AddTagParents(ctx context.Context, parentIDs []string, tagIDs ...string) error {
	return c.bulkTagRelation(ctx, "parent_ids", "ADD", parentIDs, tagIDs)
}

// RemoveTagParents detaches the given parents from every tag named.
func (c *Client) RemoveTagParents(ctx context.Context, parentIDs []string, tagIDs ...string) error {
	return c.bulkTagRelation(ctx, "parent_ids", "REMOVE", parentIDs, tagIDs)
}

// AddTagChildren adds children to every tag named, keeping the ones they have.
func (c *Client) AddTagChildren(ctx context.Context, childIDs []string, tagIDs ...string) error {
	return c.bulkTagRelation(ctx, "child_ids", "ADD", childIDs, tagIDs)
}

// RemoveTagChildren detaches the given children from every tag named.
func (c *Client) RemoveTagChildren(ctx context.Context, childIDs []string, tagIDs ...string) error {
	return c.bulkTagRelation(ctx, "child_ids", "REMOVE", childIDs, tagIDs)
}

// AddTagAliases adds aliases to tags, keeping the ones they have.
func (c *Client) AddTagAliases(ctx context.Context, aliases []string, tagIDs ...string) error {
	return c.bulkEntityList(ctx, tagBulk, "aliases", "values", "ADD", aliases, tagIDs)
}

// RemoveTagAliases removes aliases from tags.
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
	groupBulk     = bulkKind{"group", "bulkGroupUpdate", "BulkGroupUpdateInput"}
	imageBulk     = bulkKind{"image", "bulkImageUpdate", "BulkImageUpdateInput"}
	galleryBulk   = bulkKind{"gallery", "bulkGalleryUpdate", "BulkGalleryUpdateInput"}
)

var bulkLabels = map[string]string{
	"tag_ids": "tags", "alias_list": "aliases", "aliases": "aliases", "urls": "urls",
	"parent_ids": "parents", "child_ids": "children",
	"performer_ids": "performers", "gallery_ids": "galleries", "scene_ids": "scenes",
}

// bulkEntityList sends one BulkUpdateIds ("ids") or BulkUpdateStrings
// ("values") field.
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
