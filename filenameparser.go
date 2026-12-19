package stash

import (
	"context"
	"fmt"
)

// FilenameParserOptions tunes [Client.ParseSceneFilenames].
type FilenameParserOptions struct {
	// IgnoreWords are dropped from what a field captures.
	IgnoreWords []string
	// WhitespaceCharacters are read as spaces in titles (e.g. "._").
	WhitespaceCharacters string
	CapitalizeTitle      bool
	// IgnoreOrganized skips scenes marked organized.
	IgnoreOrganized bool
}

// SceneFilenameParse is what Stash read out of one scene's filename. Only
// the fields the pattern captured are set; ids are those of existing objects
// a captured name matched.
type SceneFilenameParse struct {
	// Scene carries ID, Title and Files' Path and Basename.
	Scene        Scene                `json:"scene"`
	Title        string               `json:"title"`
	Code         string               `json:"code"`
	Details      string               `json:"details"`
	Director     string               `json:"director"`
	URL          string               `json:"url"`
	Date         string               `json:"date"`
	Rating100    *int                 `json:"rating100"`
	StudioID     string               `json:"studio_id"`
	GalleryIDs   []string             `json:"gallery_ids"`
	PerformerIDs []string             `json:"performer_ids"`
	TagIDs       []string             `json:"tag_ids"`
	Groups       []FilenameParseGroup `json:"movies"`
}

// FilenameParseGroup is a group a parsed filename names, with the scene's
// index in it as captured.
type FilenameParseGroup struct {
	GroupID    string `json:"movie_id"`
	SceneIndex string `json:"scene_index"`
}

// ParseSceneFilenames runs Stash's filename parser over the scenes whose
// filename matches pattern ("{date}.{title}.{ext}", "{performer} - {title}.mp4",
// …) and returns one page of what it read, with the total. Nothing is written.
func (c *Client) ParseSceneFilenames(ctx context.Context, pattern string, opts FilenameParserOptions, page, perPage int) ([]SceneFilenameParse, int, error) {
	if pattern == "" {
		return nil, 0, fmt.Errorf("stash: parsing scene filenames: no pattern")
	}
	config := map[string]any{"capitalizeTitle": opts.CapitalizeTitle, "ignoreOrganized": opts.IgnoreOrganized}
	if len(opts.IgnoreWords) > 0 {
		config["ignoreWords"] = opts.IgnoreWords
	}
	if opts.WhitespaceCharacters != "" {
		config["whitespaceCharacters"] = opts.WhitespaceCharacters
	}
	r, err := result[struct {
		Count   int                  `json:"count"`
		Results []SceneFilenameParse `json:"results"`
	}](ctx, c, "parsing scene filenames",
		`query($filter: FindFilterType, $config: SceneParserInput!) { parseSceneFilenames(filter: $filter, config: $config) {
			count results {
				scene { id title files { path basename } }
				title code details director url date rating100 studio_id gallery_ids performer_ids tag_ids
				movies { movie_id scene_index } } } }`,
		map[string]any{"filter": map[string]any{"q": pattern, "page": page, "per_page": perPage}, "config": config},
		"parseSceneFilenames")
	if err != nil {
		return nil, 0, err
	}
	return r.Results, r.Count, nil
}
