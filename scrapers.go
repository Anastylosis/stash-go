package stash

import (
	"context"
	"fmt"
)

// See docs/usage.md#scrapers: Scrape…(endpoint, …) asks a stash-box,
// Scrape…With(scraperID, …) an installed scraper, Scrape…URL(url) the URL
// scrapers.

const scrapedPerformerFields = `
	name disambiguation gender birthdate death_date country ethnicity
	eye_color hair_color height weight measurements fake_tits
	career_length career_start career_end tattoos piercings details urls
	aliases images remote_site_id stored_id tags { name stored_id }`

const scrapedRelations = `
	studio { name stored_id remote_site_id url urls }
	tags { name stored_id }
	performers { name stored_id remote_site_id gender }`

// ScrapedGallery is a gallery as a scraper describes one.
type ScrapedGallery struct {
	Title        string             `json:"title"`
	Code         string             `json:"code"`
	Details      string             `json:"details"`
	Photographer string             `json:"photographer"`
	URLs         []string           `json:"urls"`
	Date         string             `json:"date"`
	Studio       *ScrapedStudio     `json:"studio"`
	Tags         []ScrapedTag       `json:"tags"`
	Performers   []ScrapedPerformer `json:"performers"`
}

const scrapedGalleryFields = `title code details photographer urls date` + scrapedRelations

// ScrapedImage is an image as a scraper describes one.
type ScrapedImage ScrapedGallery

const scrapedImageFields = scrapedGalleryFields

// ScrapedGroup is a group as a scraper describes one; numbers arrive as
// strings, as scrapers return them.
type ScrapedGroup struct {
	StoredID string         `json:"stored_id"`
	Name     string         `json:"name"`
	Aliases  string         `json:"aliases"`
	Duration string         `json:"duration"`
	Date     string         `json:"date"`
	Rating   string         `json:"rating"`
	Director string         `json:"director"`
	URLs     []string       `json:"urls"`
	Synopsis string         `json:"synopsis"`
	Studio   *ScrapedStudio `json:"studio"`
	Tags     []ScrapedTag   `json:"tags"`
	// FrontImage and BackImage are URLs or data: URIs.
	FrontImage string `json:"front_image"`
	BackImage  string `json:"back_image"`
}

const scrapedGroupFields = `
	stored_id name aliases duration date rating director urls synopsis
	studio { name stored_id remote_site_id url urls }
	tags { name stored_id }
	front_image back_image`

func scrapeSingle[T any](ctx context.Context, c *Client, query, inputType, selection string, source, input map[string]any, what string) ([]T, error) {
	return result[[]T](ctx, c, what,
		`query($source: ScraperSourceInput!, $input: `+inputType+`!) { `+query+`(source: $source, input: $input) {`+selection+`} }`,
		map[string]any{"source": source, "input": input}, query)
}

func scraperSource(id string) map[string]any { return map[string]any{"scraper_id": id} }

// ScrapeSceneWith asks an installed scraper about a scene Stash has.
func (c *Client) ScrapeSceneWith(ctx context.Context, scraperID, sceneID string) ([]ScrapedScene, error) {
	return scrapeSingle[ScrapedScene](ctx, c, "scrapeSingleScene", "ScrapeSingleSceneInput", scrapedSceneFields,
		scraperSource(scraperID), map[string]any{"scene_id": sceneID}, "scraping scene "+sceneID+" with "+scraperID)
}

// ScrapeScenesWith searches with an installed scraper that supports NAME.
func (c *Client) ScrapeScenesWith(ctx context.Context, scraperID, query string) ([]ScrapedScene, error) {
	return scrapeSingle[ScrapedScene](ctx, c, "scrapeSingleScene", "ScrapeSingleSceneInput", scrapedSceneFields,
		scraperSource(scraperID), map[string]any{"query": query}, fmt.Sprintf("scraping scenes for %q with %s", query, scraperID))
}

// ScrapePerformersWith searches with an installed scraper that supports NAME.
func (c *Client) ScrapePerformersWith(ctx context.Context, scraperID, query string) ([]ScrapedPerformer, error) {
	return scrapeSingle[ScrapedPerformer](ctx, c, "scrapeSinglePerformer", "ScrapeSinglePerformerInput", scrapedPerformerFields,
		scraperSource(scraperID), map[string]any{"query": query}, fmt.Sprintf("scraping performers for %q with %s", query, scraperID))
}

// ScrapeGalleryWith asks an installed scraper about a gallery Stash has.
func (c *Client) ScrapeGalleryWith(ctx context.Context, scraperID, galleryID string) ([]ScrapedGallery, error) {
	return scrapeSingle[ScrapedGallery](ctx, c, "scrapeSingleGallery", "ScrapeSingleGalleryInput", scrapedGalleryFields,
		scraperSource(scraperID), map[string]any{"gallery_id": galleryID}, "scraping gallery "+galleryID+" with "+scraperID)
}

// ScrapeImageWith asks an installed scraper about an image Stash has.
func (c *Client) ScrapeImageWith(ctx context.Context, scraperID, imageID string) ([]ScrapedImage, error) {
	return scrapeSingle[ScrapedImage](ctx, c, "scrapeSingleImage", "ScrapeSingleImageInput", scrapedImageFields,
		scraperSource(scraperID), map[string]any{"image_id": imageID}, "scraping image "+imageID+" with "+scraperID)
}

// ScrapeMultiPerformers asks a stash-box about several performers Stash
// has; the result is parallel to performerIDs.
func (c *Client) ScrapeMultiPerformers(ctx context.Context, endpoint string, performerIDs []string) ([][]ScrapedPerformer, error) {
	if endpoint == "" {
		return nil, fmt.Errorf("stash: scraping performers: no stash-box endpoint")
	}
	if len(performerIDs) == 0 {
		return nil, nil
	}
	return result[[][]ScrapedPerformer](ctx, c, fmt.Sprintf("scraping %d performers", len(performerIDs)),
		`query($source: ScraperSourceInput!, $input: ScrapeMultiPerformersInput!) {
			scrapeMultiPerformers(source: $source, input: $input) {`+scrapedPerformerFields+`} }`,
		map[string]any{"source": map[string]any{"stash_box_endpoint": endpoint}, "input": map[string]any{"performer_ids": performerIDs}},
		"scrapeMultiPerformers")
}

func scrapeURL[T any](ctx context.Context, c *Client, query, selection, url string) (T, bool, error) {
	var zero T
	if url == "" {
		return zero, false, fmt.Errorf("stash: %s: url is required", query)
	}
	r, err := result[*T](ctx, c, query+" "+url, `query($url: String!) { `+query+`(url: $url) {`+selection+`} }`,
		map[string]any{"url": url}, query)
	if err != nil || r == nil {
		return zero, false, err
	}
	return *r, true, nil
}

// ScrapeGalleryURL asks the URL scrapers about a gallery page.
func (c *Client) ScrapeGalleryURL(ctx context.Context, url string) (ScrapedGallery, bool, error) {
	return scrapeURL[ScrapedGallery](ctx, c, "scrapeGalleryURL", scrapedGalleryFields, url)
}

// ScrapeImageURL asks the URL scrapers about an image page.
func (c *Client) ScrapeImageURL(ctx context.Context, url string) (ScrapedImage, bool, error) {
	return scrapeURL[ScrapedImage](ctx, c, "scrapeImageURL", scrapedImageFields, url)
}

// ScrapeGroupURL asks the URL scrapers about a group page.
func (c *Client) ScrapeGroupURL(ctx context.Context, url string) (ScrapedGroup, bool, error) {
	return scrapeURL[ScrapedGroup](ctx, c, "scrapeGroupURL", scrapedGroupFields, url)
}

// ScrapedContent is what [Client.ScrapeURL] found; the field for the kind
// asked for is set, or none when no scraper matched.
type ScrapedContent struct {
	Scene     *ScrapedScene
	Performer *ScrapedPerformer
	Gallery   *ScrapedGallery
	Image     *ScrapedImage
	Group     *ScrapedGroup
}

// ScrapeURL asks the URL scrapers about a page, as the given kind of object.
func (c *Client) ScrapeURL(ctx context.Context, url string, kind ScrapeContentType) (ScrapedContent, error) {
	var out ScrapedContent
	var err error
	switch kind {
	case ScrapesScenes:
		out.Scene, err = scrapeURLAs[ScrapedScene](ctx, c, url, kind, "ScrapedScene", scrapedSceneFields)
	case ScrapesPerformers:
		out.Performer, err = scrapeURLAs[ScrapedPerformer](ctx, c, url, kind, "ScrapedPerformer", scrapedPerformerFields)
	case ScrapesGalleries:
		out.Gallery, err = scrapeURLAs[ScrapedGallery](ctx, c, url, kind, "ScrapedGallery", scrapedGalleryFields)
	case ScrapesImages:
		out.Image, err = scrapeURLAs[ScrapedImage](ctx, c, url, kind, "ScrapedImage", scrapedImageFields)
	case ScrapesGroups:
		out.Group, err = scrapeURLAs[ScrapedGroup](ctx, c, url, kind, "ScrapedGroup", scrapedGroupFields)
	default:
		err = fmt.Errorf("stash: scraping url: %q is not a kind ScrapeURL can return", kind)
	}
	return out, err
}

func scrapeURLAs[T any](ctx context.Context, c *Client, url string, kind ScrapeContentType, typeName, selection string) (*T, error) {
	if url == "" {
		return nil, fmt.Errorf("stash: scraping url: url is required")
	}
	return result[*T](ctx, c, "scraping url "+url,
		`query($url: String!, $ty: ScrapeContentType!) { scrapeURL(url: $url, ty: $ty) { ... on `+typeName+` {`+selection+`} } }`,
		map[string]any{"url": url, "ty": string(kind)}, "scrapeURL")
}
