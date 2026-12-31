package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const lookupBatch = 50

// FindScenesByOSHash looks up files by oshash, 50 to a request, and returns the
// scenes by hash. A hash the library lacks is missing from the map; of several
// scenes with the same file Stash gives one. Case and spaces around a hash do not
// matter. selection names the fields to
// read, usually [SceneFields].
func (c *Client) FindScenesByOSHash(ctx context.Context, hashes []string, selection string) (map[string]Scene, error) {
	return c.scenesByHash(ctx, "oshash", hashes, selection)
}

// FindScenesByMD5 is [Client.FindScenesByOSHash] for the MD5 of a file, which
// Stash calls its checksum and has only if set to calculate it.
func (c *Client) FindScenesByMD5(ctx context.Context, hashes []string, selection string) (map[string]Scene, error) {
	return c.scenesByHash(ctx, "checksum", hashes, selection)
}

func (c *Client) scenesByHash(ctx context.Context, kind string, hashes []string, selection string) (map[string]Scene, error) {
	if err := checkLookup(hashes, selection); err != nil {
		return nil, fmt.Errorf("stash: finding scenes by %s: %w", kind, err)
	}
	given := map[string][]string{} // as the caller wrote them
	var wanted []string
	for _, h := range hashes {
		stored := strings.ToLower(strings.TrimSpace(h))
		if given[stored] == nil {
			wanted = append(wanted, stored)
		}
		given[stored] = append(given[stored], h)
	}
	out := map[string]Scene{}
	for chunk := range slices.Chunk(wanted, lookupBatch) {
		var args, body strings.Builder
		vars := map[string]any{}
		for i, h := range chunk {
			n := strconv.Itoa(i)
			args.WriteString(" $h" + n + ": String!")
			body.WriteString(" s" + n + ": findSceneByHash(input: {" + kind + ": $h" + n + "}) {" + selection + "}")
			vars["h"+n] = h
		}
		data, err := c.do(ctx, graphqlRequest{Query: "query(" + args.String() + ") {" + body.String() + " }", Variables: vars})
		if err != nil {
			return nil, fmt.Errorf("stash: finding scenes by %s: %w", kind, err)
		}
		var found map[string]*Scene
		if err := json.Unmarshal(data, &found); err != nil {
			return nil, fmt.Errorf("stash: decoding scenes by %s: %w", kind, err)
		}
		for i, h := range chunk {
			if s := found["s"+strconv.Itoa(i)]; s != nil {
				for _, as := range given[h] {
					out[as] = *s
				}
			}
		}
	}
	return out, nil
}

// FindScenesByStashID returns the scenes carrying any of the stash ids, by
// stash id; one without a scene is missing from the map. An empty endpoint
// matches any. selection names the fields to read, usually [SceneFields];
// stash_ids is always read.
func (c *Client) FindScenesByStashID(ctx context.Context, endpoint string, stashIDs []string, selection string) (map[string][]Scene, error) {
	if err := checkLookup(stashIDs, selection); err != nil {
		return nil, fmt.Errorf("stash: finding scenes by stash id: %w", err)
	}
	out := map[string][]Scene{}
	for chunk := range slices.Chunk(distinct(stashIDs), lookupBatch) {
		criterion := map[string]any{"stash_ids": chunk, "modifier": "EQUALS"}
		if endpoint != "" {
			criterion["endpoint"] = endpoint
		}
		scenes, err := c.FindAllScenesSelecting(ctx, SceneFilter{Criteria: map[string]any{"stash_ids_endpoint": criterion}},
			selection+"\n  stash_ids { endpoint stash_id }", 100, nil)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{} // a change meanwhile can shift one onto the next page
		for _, s := range scenes {
			if seen[s.ID] {
				continue
			}
			seen[s.ID] = true
			var held []string
			for _, sid := range s.StashIDs {
				if (endpoint == "" || sid.Endpoint == endpoint) && slices.Contains(chunk, sid.ID) && !slices.Contains(held, sid.ID) {
					held = append(held, sid.ID)
					out[sid.ID] = append(out[sid.ID], s)
				}
			}
		}
	}
	return out, nil
}

func checkLookup(values []string, selection string) error {
	if strings.TrimSpace(selection) == "" {
		return errors.New("empty selection")
	}
	if slices.ContainsFunc(values, func(v string) bool { return strings.TrimSpace(v) == "" }) {
		return errors.New("a blank value to look up")
	}
	return nil
}

func distinct(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return slices.Compact(out)
}
