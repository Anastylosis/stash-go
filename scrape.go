package stash

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// StashBox is one stash-box the server is configured against. Its API key is
// deliberately not carried.
type StashBox struct {
	Endpoint string `json:"endpoint"`
	Name     string `json:"name"`
}

// StashBoxes returns the stash-boxes the server is configured against.
func (c *Client) StashBoxes(ctx context.Context) ([]StashBox, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `{ configuration { general { stashBoxes { endpoint name } } } }`,
	})
	if err != nil {
		return nil, fmt.Errorf("stash: reading stash-boxes: %w", err)
	}
	var result struct {
		Configuration struct {
			General struct {
				StashBoxes []StashBox `json:"stashBoxes"`
			} `json:"general"`
		} `json:"configuration"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding stash-boxes: %w", err)
	}
	return result.Configuration.General.StashBoxes, nil
}

// ScrapedPerformer is a performer as a scraper describes one; numeric fields
// are strings, converted by [ScrapedPerformer.Input].
type ScrapedPerformer struct {
	Name           string   `json:"name"`
	Disambiguation string   `json:"disambiguation"`
	Gender         string   `json:"gender"`
	Birthdate      string   `json:"birthdate"`
	DeathDate      string   `json:"death_date"`
	Country        string   `json:"country"`
	Ethnicity      string   `json:"ethnicity"`
	EyeColor       string   `json:"eye_color"`
	HairColor      string   `json:"hair_color"`
	Height         string   `json:"height"`
	Weight         string   `json:"weight"`
	Measurements   string   `json:"measurements"`
	FakeTits       string   `json:"fake_tits"`
	CareerLength   string   `json:"career_length"`
	Tattoos        string   `json:"tattoos"`
	Piercings      string   `json:"piercings"`
	Details        string   `json:"details"`
	URLs           []string `json:"urls"`
	// Aliases is one comma-separated string.
	Aliases string   `json:"aliases"`
	Images  []string `json:"images"`
	// RemoteSiteID is the id at the source: the stash id for a stash-box.
	RemoteSiteID string `json:"remote_site_id"`
	// StoredID is set when Stash already has this performer.
	StoredID string `json:"stored_id"`
	// CareerStart and CareerEnd are years; some site scrapers fill only CareerLength.
	CareerStart string `json:"career_start"`
	CareerEnd   string `json:"career_end"`
	// Tags are only asked for by [Client.ScrapePerformerURL].
	Tags []ScrapedTag `json:"tags"`
}

// ScrapePerformers searches a stash-box by name or, reliably, by stash id.
func (c *Client) ScrapePerformers(ctx context.Context, endpoint, query string) ([]ScrapedPerformer, error) {
	if endpoint == "" || query == "" {
		return nil, fmt.Errorf("stash: scraping performer: endpoint and query are both required")
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($source: ScraperSourceInput!, $input: ScrapeSinglePerformerInput!) {
			scrapeSinglePerformer(source: $source, input: $input) {
				name disambiguation gender birthdate death_date country ethnicity
				eye_color hair_color height weight measurements fake_tits
				career_length career_start career_end tattoos piercings details urls
				aliases images remote_site_id stored_id } }`,
		Variables: map[string]any{
			"source": map[string]any{"stash_box_endpoint": endpoint},
			"input":  map[string]any{"query": query},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("stash: scraping performer %q: %w", query, err)
	}
	var result struct {
		ScrapeSinglePerformer []ScrapedPerformer `json:"scrapeSinglePerformer"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding scraped performer: %w", err)
	}
	return result.ScrapeSinglePerformer, nil
}

// ScrapedScene is a scene as a stash-box describes one.
type ScrapedScene struct {
	Title          string   `json:"title"`
	Code           string   `json:"code"`
	Date           string   `json:"date"`
	ProductionDate string   `json:"production_date"`
	Details        string   `json:"details"`
	Director       string   `json:"director"`
	URLs           []string `json:"urls"`
	Image          string   `json:"image"`
	// Duration is in seconds.
	Duration     int                `json:"duration"`
	RemoteSiteID string             `json:"remote_site_id"`
	Studio       *ScrapedStudio     `json:"studio"`
	Performers   []ScrapedPerformer `json:"performers"`
	Tags         []ScrapedTag       `json:"tags"`
	// Fingerprints are the stash-box record's; empty from other scrapers.
	Fingerprints []ScrapedFingerprint `json:"fingerprints"`
}

// ScrapedFingerprint is a fingerprint on a stash-box scene.
type ScrapedFingerprint struct {
	Algorithm   string `json:"algorithm"`
	Hash        string `json:"hash"`
	Duration    int    `json:"duration"`
	Submissions int    `json:"submissions"`
}

// ScrapedStudio is a studio as a scraper describes one.
type ScrapedStudio struct {
	Name         string `json:"name"`
	StoredID     string `json:"stored_id"`
	RemoteSiteID string `json:"remote_site_id"`
	// URL is the first of URLs when a scraper gives only those.
	URL  string   `json:"url"`
	URLs []string `json:"urls"`

	// The fields below are only asked for by [Client.ScrapeStudios].

	Parent  *ScrapedStudio `json:"parent"`
	Image   string         `json:"image"`
	Details string         `json:"details"`
	// Aliases is one comma-separated string.
	Aliases string       `json:"aliases"`
	Tags    []ScrapedTag `json:"tags"`
}

// UnmarshalJSON fills URL from URLs, which is all a stash-box gives.
func (s *ScrapedStudio) UnmarshalJSON(b []byte) error {
	type plain ScrapedStudio
	if err := json.Unmarshal(b, (*plain)(s)); err != nil {
		return err
	}
	if s.URL == "" && len(s.URLs) > 0 {
		s.URL = s.URLs[0]
	}
	return nil
}

// ScrapedTag is a tag as a scraper describes one.
type ScrapedTag struct {
	Name     string `json:"name"`
	StoredID string `json:"stored_id"`

	// The fields below are only asked for by [Client.ScrapeTags].
	Description  string      `json:"description"`
	Aliases      []string    `json:"alias_list"`
	RemoteSiteID string      `json:"remote_site_id"`
	Parent       *ScrapedTag `json:"parent"`
}

// ScrapeScenes searches a stash-box for scenes by text.
func (c *Client) ScrapeScenes(ctx context.Context, endpoint, query string) ([]ScrapedScene, error) {
	if endpoint == "" || query == "" {
		return nil, fmt.Errorf("stash: scraping scene: endpoint and query are both required")
	}
	return c.scrapeScenes(ctx, endpoint, map[string]any{"query": query}, query)
}

// ScrapeSceneByID asks a stash-box about a scene Stash has, by its fingerprints.
func (c *Client) ScrapeSceneByID(ctx context.Context, endpoint, sceneID string) ([]ScrapedScene, error) {
	if endpoint == "" || sceneID == "" {
		return nil, fmt.Errorf("stash: scraping scene: endpoint and scene id are both required")
	}
	return c.scrapeScenes(ctx, endpoint, map[string]any{"scene_id": sceneID}, sceneID)
}

// ScrapeMultiScenes is [Client.ScrapeSceneByID] for many scenes; the result is
// parallel to sceneIDs.
func (c *Client) ScrapeMultiScenes(ctx context.Context, endpoint string, sceneIDs []string) ([][]ScrapedScene, error) {
	if endpoint == "" {
		return nil, fmt.Errorf("stash: scraping scenes: no endpoint")
	}
	if len(sceneIDs) == 0 {
		return nil, nil
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($source: ScraperSourceInput!, $input: ScrapeMultiScenesInput!) {
			scrapeMultiScenes(source: $source, input: $input) {` + scrapedSceneFields + `} }`,
		Variables: map[string]any{
			"source": map[string]any{"stash_box_endpoint": endpoint},
			"input":  map[string]any{"scene_ids": sceneIDs},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("stash: scraping %d scenes: %w", len(sceneIDs), err)
	}
	var result struct {
		ScrapeMultiScenes [][]ScrapedScene `json:"scrapeMultiScenes"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding scraped scenes: %w", err)
	}
	return result.ScrapeMultiScenes, nil
}

const scrapedSceneFields = `
	title code date production_date details director urls image duration remote_site_id
	studio { name stored_id remote_site_id url urls }
	performers { name gender remote_site_id stored_id images country birthdate }
	tags { name stored_id }
	fingerprints { algorithm hash duration submissions }`

func (c *Client) scrapeScenes(ctx context.Context, endpoint string, input map[string]any, what string) ([]ScrapedScene, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($source: ScraperSourceInput!, $input: ScrapeSingleSceneInput!) {
			scrapeSingleScene(source: $source, input: $input) {` + scrapedSceneFields + `} }`,
		Variables: map[string]any{
			"source": map[string]any{"stash_box_endpoint": endpoint},
			"input":  input,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("stash: scraping scene %q: %w", what, err)
	}
	var result struct {
		ScrapeSingleScene []ScrapedScene `json:"scrapeSingleScene"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding scraped scene: %w", err)
	}
	return result.ScrapeSingleScene, nil
}

// ScrapeSceneURL asks Stash's per-site URL scrapers about a page. found is
// false when no scraper matched.
func (c *Client) ScrapeSceneURL(ctx context.Context, url string) (ScrapedScene, bool, error) {
	if url == "" {
		return ScrapedScene{}, false, fmt.Errorf("stash: scraping scene url: url is required")
	}
	data, err := c.do(ctx, graphqlRequest{
		Query:     `query($url: String!) { scrapeSceneURL(url: $url) {` + scrapedSceneFields + `} }`,
		Variables: map[string]any{"url": url},
	})
	if err != nil {
		return ScrapedScene{}, false, fmt.Errorf("stash: scraping scene url %q: %w", url, err)
	}
	var result struct {
		ScrapeSceneURL *ScrapedScene `json:"scrapeSceneURL"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return ScrapedScene{}, false, fmt.Errorf("stash: decoding scraped scene url %q: %w", url, err)
	}
	if result.ScrapeSceneURL == nil {
		return ScrapedScene{}, false, nil
	}
	return *result.ScrapeSceneURL, true, nil
}

// ScrapePerformerURL is [Client.ScrapeSceneURL] for a performer page.
func (c *Client) ScrapePerformerURL(ctx context.Context, url string) (ScrapedPerformer, bool, error) {
	if url == "" {
		return ScrapedPerformer{}, false, fmt.Errorf("stash: scraping performer url: url is required")
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($url: String!) { scrapePerformerURL(url: $url) {
			name disambiguation gender birthdate death_date country ethnicity
			eye_color hair_color height weight measurements fake_tits
			career_length career_start career_end tattoos piercings details urls
			aliases images remote_site_id stored_id tags { name stored_id } } }`,
		Variables: map[string]any{"url": url},
	})
	if err != nil {
		return ScrapedPerformer{}, false, fmt.Errorf("stash: scraping performer url %q: %w", url, err)
	}
	var result struct {
		ScrapePerformerURL *ScrapedPerformer `json:"scrapePerformerURL"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return ScrapedPerformer{}, false, fmt.Errorf("stash: decoding scraped performer url %q: %w", url, err)
	}
	if result.ScrapePerformerURL == nil {
		return ScrapedPerformer{}, false, nil
	}
	return *result.ScrapePerformerURL, true, nil
}

// ScrapeStudios searches a stash-box for studios.
func (c *Client) ScrapeStudios(ctx context.Context, endpoint, query string) ([]ScrapedStudio, error) {
	if endpoint == "" || query == "" {
		return nil, fmt.Errorf("stash: scraping studio: endpoint and query are both required")
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($source: ScraperSourceInput!, $input: ScrapeSingleStudioInput!) {
			scrapeSingleStudio(source: $source, input: $input) {
				stored_id name urls image details aliases remote_site_id
				parent { stored_id name remote_site_id }
				tags { name stored_id } } }`,
		Variables: map[string]any{
			"source": map[string]any{"stash_box_endpoint": endpoint},
			"input":  map[string]any{"query": query},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("stash: scraping studio %q: %w", query, err)
	}
	var result struct {
		ScrapeSingleStudio []ScrapedStudio `json:"scrapeSingleStudio"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding scraped studio: %w", err)
	}
	return result.ScrapeSingleStudio, nil
}

// ScrapeTags searches a stash-box for tags.
func (c *Client) ScrapeTags(ctx context.Context, endpoint, query string) ([]ScrapedTag, error) {
	if endpoint == "" || query == "" {
		return nil, fmt.Errorf("stash: scraping tag: endpoint and query are both required")
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($source: ScraperSourceInput!, $input: ScrapeSingleTagInput!) {
			scrapeSingleTag(source: $source, input: $input) {
				stored_id name description alias_list remote_site_id
				parent { stored_id name remote_site_id } } }`,
		Variables: map[string]any{
			"source": map[string]any{"stash_box_endpoint": endpoint},
			"input":  map[string]any{"query": query},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("stash: scraping tag %q: %w", query, err)
	}
	var result struct {
		ScrapeSingleTag []ScrapedTag `json:"scrapeSingleTag"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding scraped tag: %w", err)
	}
	return result.ScrapeSingleTag, nil
}

// ScrapeContentType is a kind of object a scraper handles.
type ScrapeContentType string

// ScrapeContentType values.
const (
	ScrapesPerformers ScrapeContentType = "PERFORMER"
	ScrapesScenes     ScrapeContentType = "SCENE"
	ScrapesGalleries  ScrapeContentType = "GALLERY"
	ScrapesImages     ScrapeContentType = "IMAGE"
	ScrapesGroups     ScrapeContentType = "GROUP"
)

// ScraperSpec is what one scraper can do for one kind of object.
type ScraperSpec struct {
	// URLs are the address fragments the scraper claims.
	URLs []string `json:"urls"`
	// SupportedScrapes: "NAME", "FRAGMENT" or "URL".
	SupportedScrapes []string `json:"supported_scrapes"`
}

// Scraper is one of the server's installed scrapers; a nil spec means it does
// not handle that kind.
type Scraper struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Performer *ScraperSpec `json:"performer"`
	Scene     *ScraperSpec `json:"scene"`
	Gallery   *ScraperSpec `json:"gallery"`
	Image     *ScraperSpec `json:"image"`
	Group     *ScraperSpec `json:"group"`
}

// ListScrapers returns the installed scrapers handling any of the given kinds.
func (c *Client) ListScrapers(ctx context.Context, types ...ScrapeContentType) ([]Scraper, error) {
	if len(types) == 0 {
		return nil, fmt.Errorf("stash: listing scrapers: no content type given")
	}
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = string(t)
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($types: [ScrapeContentType!]!) { listScrapers(types: $types) {
			id name
			performer { urls supported_scrapes }
			scene { urls supported_scrapes }
			gallery { urls supported_scrapes }
			image { urls supported_scrapes }
			group { urls supported_scrapes } } }`,
		Variables: map[string]any{"types": names},
	})
	if err != nil {
		return nil, fmt.Errorf("stash: listing scrapers: %w", err)
	}
	var result struct {
		ListScrapers []Scraper `json:"listScrapers"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding scrapers: %w", err)
	}
	return result.ListScrapers, nil
}

// ReloadScrapers makes the server re-read its scrapers directory.
func (c *Client) ReloadScrapers(ctx context.Context) error {
	if _, err := c.do(ctx, graphqlRequest{Query: `mutation { reloadScrapers }`}); err != nil {
		return fmt.Errorf("stash: reloading scrapers: %w", err)
	}
	return nil
}

// Input converts a scraped performer for [Client.CreatePerformerFrom], recording
// its stash id against endpoint.
func (p ScrapedPerformer) Input(endpoint string) PerformerInput {
	in := PerformerInput{
		Name:           p.Name,
		Disambiguation: p.Disambiguation,
		Gender:         genderValue(p.Gender),
		Birthdate:      p.Birthdate,
		DeathDate:      p.DeathDate,
		Country:        p.Country,
		Ethnicity:      p.Ethnicity,
		EyeColor:       p.EyeColor,
		HairColor:      p.HairColor,
		HeightCM:       measure(p.Height, "cm"),
		Weight:         measure(p.Weight, "kg"),
		Measurements:   p.Measurements,
		FakeTits:       p.FakeTits,
		CareerStart:    p.CareerStart,
		CareerEnd:      p.CareerEnd,
		Tattoos:        p.Tattoos,
		Piercings:      p.Piercings,
		Details:        p.Details,
		URLs:           p.URLs,
		Aliases:        splitAliases(p.Aliases),
	}
	if in.CareerStart == "" && in.CareerEnd == "" {
		in.CareerStart, in.CareerEnd = careerYears(p.CareerLength)
	}
	if len(p.Images) > 0 {
		in.Image = p.Images[0]
	}
	if p.RemoteSiteID != "" && endpoint != "" {
		in.StashIDs = []StashID{{Endpoint: endpoint, ID: p.RemoteSiteID}}
	}
	return in
}

// genderValue maps a scraped gender ("Female", "non-binary") to Stash's
// GenderEnum, or "" when it is none of them, as Stash itself drops it.
func genderValue(s string) string {
	v := strings.ToUpper(strings.NewReplacer(" ", "_", "-", "_").Replace(strings.TrimSpace(s)))
	switch v {
	case "MALE", "FEMALE", "TRANSGENDER_MALE", "TRANSGENDER_FEMALE", "INTERSEX", "NON_BINARY":
		return v
	}
	return ""
}

// careerYears splits a career range the way Stash does.
func careerYears(s string) (start, end string) {
	from, to, ranged := strings.Cut(strings.ToLower(s), "-")
	if !ranged {
		return year(from), ""
	}
	return year(from), year(strings.ReplaceAll(to, "present", ""))
}

func year(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 4 {
		return ""
	}
	n, err := strconv.Atoi(s[:4])
	if err != nil || n < 1900 || n > 2200 {
		return ""
	}
	return s[:4]
}

// measure reads "167", "167 cm" or "167cm". Anything else, feet and pounds
// included, is 0: Stash drops those too.
func measure(s, unit string) int {
	s = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), unit))
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func splitAliases(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
