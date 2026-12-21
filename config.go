package stash

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// ConfigurationFields selects every configuration setting of the target Stash
// release except the credentials (API key, password, stash-box and Handy
// keys), which have calls of their own.
const ConfigurationFields = `
	defaults { autoTag { performers studios tags } deleteFile deleteGenerated generate { clipPreviews
	covers imagePreviews imageThumbnails interactiveHeatmapsSpeeds markerImagePreviews markerScreenshots
	markers phashes previewOptions { previewExcludeEnd previewExcludeStart previewPreset
	previewSegmentDuration previewSegments } previews sprites transcodes } identify { options {
	fieldOptions { createMissing field strategy } performerGenders setCoverImage setOrganized
	skipMultipleMatchTag skipMultipleMatches skipSingleNamePerformerTag skipSingleNamePerformers }
	sources { options { fieldOptions { createMissing field strategy } performerGenders setCoverImage
	setOrganized skipMultipleMatchTag skipMultipleMatches skipSingleNamePerformerTag
	skipSingleNamePerformers } source { scraper_id stash_box_endpoint } } } scan { rescan
	scanGenerateClipPreviews scanGenerateCovers scanGenerateImagePhashes scanGenerateImagePreviews
	scanGeneratePhashes scanGeneratePreviews scanGenerateSprites scanGenerateThumbnails } } dlna {
	enabled interfaces port serverName videoSortOrder whitelistedIPs } general { backupDirectoryPath
	blobsPath blobsStorage cachePath calculateMD5 configFilePath createGalleriesFromFolders
	createImageClipsFromVideos customPerformerImageLocation databasePath defaultMarkerPreviewDuration
	deleteTrashPath drawFunscriptHeatmapRange excludes ffmpegPath ffprobePath galleryCoverRegex
	galleryExtensions generatedPath imageExcludes imageExtensions liveTranscodeInputArgs
	liveTranscodeOutputArgs logAccess logFile logFileMaxSize logLevel logOut maxMarkerPreviewDuration
	maxSessionAge maxStreamingTranscodeSize maxTranscodeSize maximumSprites metadataPath minimumSprites
	parallelTasks pluginPackageSources { local_path name url } pluginsPath previewAudio
	previewExcludeEnd previewExcludeStart previewPreset previewSegmentDuration previewSegments
	pythonPath scraperPackageSources { local_path name url } scrapersPath spriteInterval
	spriteScreenshotSize stashBoxes { endpoint max_requests_per_minute name } stashes { excludeImage
	excludeVideo path } transcodeHardwareAcceleration transcodeInputArgs transcodeOutputArgs
	useCustomSpriteInterval username videoExtensions videoFileNamingAlgorithm writeImageThumbnails }
	interface { autostartVideo autostartVideoOnPlaySelected continuePlaylistDefault css cssEnabled
	customLocales customLocalesEnabled disableCustomizations disableDropdownCreate { gallery movie
	performer studio tag } funscriptOffset imageLightbox { disableAnimation displayMode resetZoomOnNav
	scaleUp scrollAttemptsBeforeChange scrollMode slideshowDelay } javascript javascriptEnabled language
	maximumLoopDuration menuItems noBrowser notificationsEnabled sfwContentMode showScrubber
	showStudioAsText soundOnPreview useStashHostedFunscript wallPlayback wallShowTitle } plugins
	scraping { excludeTagPatterns scraperCDPPath scraperCertCheck scraperUserAgent } ui`

// Configuration returns the server's whole configuration, credentials
// excepted, decoded but not modelled.
func (c *Client) Configuration(ctx context.Context) (map[string]any, error) {
	return result[map[string]any](ctx, c, "reading configuration",
		`{ configuration {`+ConfigurationFields+`} }`, nil, "configuration")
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

func (c *Client) configSection(ctx context.Context, section string, fields []string) (map[string]any, error) {
	what := "reading " + section + " configuration"
	if len(fields) == 0 {
		return nil, fmt.Errorf("stash: %s: no fields requested", what)
	}
	for _, f := range fields {
		if !isFieldName(f) {
			return nil, fmt.Errorf("stash: %s: %q is not a field name", what, f)
		}
	}
	r, err := result[map[string]map[string]any](ctx, c, what,
		`{ configuration { `+section+` { `+strings.Join(fields, " ")+` } } }`, nil, "configuration")
	if err != nil {
		return nil, err
	}
	return r[section], nil
}

func (c *Client) configure(ctx context.Context, mutation, inputType string, settings map[string]any) error {
	if len(settings) == 0 {
		return nil
	}
	return mutate(ctx, c, mutation, `mutation($input: `+inputType+`!) { `+mutation+`(input: $input) { __typename } }`,
		map[string]any{"input": settings})
}

// DLNAConfig returns the named fields of the DLNA configuration.
func (c *Client) DLNAConfig(ctx context.Context, fields ...string) (map[string]any, error) {
	return c.configSection(ctx, "dlna", fields)
}

// ConfigureDLNA writes the given ConfigDLNAInput keys and leaves the rest alone.
func (c *Client) ConfigureDLNA(ctx context.Context, settings map[string]any) error {
	return c.configure(ctx, "configureDLNA", "ConfigDLNAInput", settings)
}

// ScrapingConfig returns the named fields of the scraping configuration.
func (c *Client) ScrapingConfig(ctx context.Context, fields ...string) (map[string]any, error) {
	return c.configSection(ctx, "scraping", fields)
}

// ConfigureScraping writes the given ConfigScrapingInput keys and leaves the
// rest alone.
func (c *Client) ConfigureScraping(ctx context.Context, settings map[string]any) error {
	return c.configure(ctx, "configureScraping", "ConfigScrapingInput", settings)
}

// DefaultsConfig returns the named fields of the task defaults (what the UI
// pre-fills for scan, generate, identify, auto-tag and delete).
func (c *Client) DefaultsConfig(ctx context.Context, fields ...string) (map[string]any, error) {
	return c.configSection(ctx, "defaults", fields)
}

// ConfigureDefaults writes the given ConfigDefaultSettingsInput keys and
// leaves the rest alone. Each task's object ("scan", "identify", …) is replaced
// whole, not merged.
func (c *Client) ConfigureDefaults(ctx context.Context, settings map[string]any) error {
	return c.configure(ctx, "configureDefaults", "ConfigDefaultSettingsInput", settings)
}

// UIConfig returns the UI's own settings: a free-form map the web interface
// keeps on the server.
func (c *Client) UIConfig(ctx context.Context) (map[string]any, error) {
	r, err := result[map[string]map[string]any](ctx, c, "reading UI configuration", `{ configuration { ui } }`, nil, "configuration")
	if err != nil {
		return nil, err
	}
	return r["ui"], nil
}

// ReplaceUIConfig replaces the UI's whole settings map.
func (c *Client) ReplaceUIConfig(ctx context.Context, ui map[string]any) error {
	if ui == nil {
		return fmt.Errorf("stash: replacing UI configuration: nil map; pass an empty one to clear it")
	}
	return mutate(ctx, c, "replacing UI configuration", `mutation($ui: Map) { configureUI(input: $ui) }`, map[string]any{"ui": ui})
}

// MergeUIConfig merges keys into the UI's settings, leaving the others alone.
func (c *Client) MergeUIConfig(ctx context.Context, partial map[string]any) error {
	if len(partial) == 0 {
		return nil
	}
	return mutate(ctx, c, "merging UI configuration", `mutation($p: Map) { configureUI(partial: $p) }`, map[string]any{"p": partial})
}

// SetUISetting sets one UI setting by its dot-separated key; nil stores a
// null (to remove a key, ReplaceUIConfig with a map that lacks it).
func (c *Client) SetUISetting(ctx context.Context, key string, value any) error {
	if key == "" {
		return fmt.Errorf("stash: setting UI setting: no key")
	}
	return mutate(ctx, c, "setting UI setting "+key,
		`mutation($k: String!, $v: Any) { configureUISetting(key: $k, value: $v) }`, map[string]any{"k": key, "v": value})
}

// SetPluginSettings replaces one plugin's stored settings with exactly these.
func (c *Client) SetPluginSettings(ctx context.Context, pluginID string, settings map[string]any) error {
	if pluginID == "" {
		return fmt.Errorf("stash: setting plugin settings: no plugin id")
	}
	if settings == nil {
		settings = map[string]any{}
	}
	return mutate(ctx, c, "setting settings of plugin "+pluginID,
		`mutation($id: ID!, $s: Map!) { configurePlugin(plugin_id: $id, input: $s) }`, map[string]any{"id": pluginID, "s": settings})
}
