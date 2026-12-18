package stash

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// StashBox is one stash-box the server is configured against — stashdb.org
// and its siblings, the shared metadata databases Stash matches against.
//
// The API key is deliberately not carried here. It is the server's
// credential for a third party, and a library handing it back invites it into
// a log line.
type StashBox struct {
	Endpoint string `json:"endpoint"`
	Name     string `json:"name"`
}

// StashBoxes returns the stash-boxes the server is configured against, in the
// order Stash holds them. A scrape needs one of these endpoints, and an empty
// result means nothing can be scraped from a stash-box at all.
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

// ScrapedPerformer is a performer as a scraper describes one. Its fields are
// strings because that is what scrapers return, including the numeric ones —
// [ScrapedPerformer.Input] does the converting.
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
	// Aliases is one comma-separated string, not a list. Stash's own input
	// wants a list, which is half of what Input is for.
	Aliases string `json:"aliases"`
	// Images are URLs, best first.
	Images []string `json:"images"`
	// RemoteSiteID is the performer's id at the source. For a stash-box that
	// is the stash id, which is what makes the result worth keeping.
	RemoteSiteID string `json:"remote_site_id"`
	// StoredID is set when Stash already has this performer, which saves
	// creating a second one under a name that differs by punctuation.
	StoredID string `json:"stored_id"`
	// CareerStart and CareerEnd are years. Site scrapers may fill only the
	// deprecated CareerLength ("2010 - 2015"); Input falls back to it.
	CareerStart string `json:"career_start"`
	CareerEnd   string `json:"career_end"`
	// Tags are the tags the source gives the performer. Only
	// [Client.ScrapePerformerURL] asks for them.
	Tags []ScrapedTag `json:"tags"`
}

// ScrapePerformers searches a stash-box through the server and returns what it
// found.
//
// query is matched against names, and a name search returns everything close
// to it — ten results for a common first name is normal, so a caller picking
// blindly will pick wrong. Passing a stash id instead returns the one
// performer it belongs to, which is the reliable way to use this when the id
// is already known.
//
// The server does the scraping, using the API key configured for that
// stash-box. A stash-box with no key configured returns nothing rather than
// an error.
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
	// Image is a URL to the scene's cover.
	Image string `json:"image"`
	// Duration is in seconds, and is the check worth making before
	// believing a match: two scenes with the same code and wildly different
	// lengths are not the same scene.
	Duration int `json:"duration"`
	// RemoteSiteID is the scene's stash id.
	RemoteSiteID string             `json:"remote_site_id"`
	Studio       *ScrapedStudio     `json:"studio"`
	Performers   []ScrapedPerformer `json:"performers"`
	Tags         []ScrapedTag       `json:"tags"`
	// Fingerprints are the stash-box record's: the evidence for a match.
	// Empty from a scraper that is not a stash-box.
	Fingerprints []ScrapedFingerprint `json:"fingerprints"`
}

// ScrapedFingerprint is a fingerprint on a stash-box scene. Algorithm is
// "MD5", "OSHASH" or "PHASH"; Duration is in seconds, as the submitter's
// file reported it; Submissions is how many users submitted it.
type ScrapedFingerprint struct {
	Algorithm   string `json:"algorithm"`
	Hash        string `json:"hash"`
	Duration    int    `json:"duration"`
	Submissions int    `json:"submissions"`
}

// ScrapedStudio is a studio as a scraper describes one. StoredID is set when
// Stash already has it, which saves looking it up by a name that may differ.
type ScrapedStudio struct {
	Name         string `json:"name"`
	StoredID     string `json:"stored_id"`
	RemoteSiteID string `json:"remote_site_id"`
	URL          string `json:"url"`

	// The fields below are only asked for by [Client.ScrapeStudios]; a studio
	// reached through a scene carries the four above.

	// URLs replaces URL, which Stash now marks deprecated. ScrapeStudios
	// also sets URL to the first of them.
	URLs []string `json:"urls"`
	// Parent is the studio's parent, one level up, with only its names and
	// ids.
	Parent  *ScrapedStudio `json:"parent"`
	Image   string         `json:"image"`
	Details string         `json:"details"`
	// Aliases is one comma-separated string, as on [ScrapedPerformer].
	Aliases string       `json:"aliases"`
	Tags    []ScrapedTag `json:"tags"`
}

// ScrapedTag is a tag as a scraper describes one.
type ScrapedTag struct {
	Name     string `json:"name"`
	StoredID string `json:"stored_id"`

	// The fields below are only asked for by [Client.ScrapeTags].
	Description  string   `json:"description"`
	Aliases      []string `json:"alias_list"`
	RemoteSiteID string   `json:"remote_site_id"`
	// Parent is the tag's parent, one level up, with only its names and ids.
	Parent *ScrapedTag `json:"parent"`
}

// ScrapeScenes searches a stash-box for scenes through the server.
//
// Passing a scene id Stash already knows — see [Client.ScrapeSceneByID] —
// matches on the file's fingerprints, which is exact. A text query matches on
// whatever the stash-box searches, so it returns near-misses too: check
// something about each result before believing it, because "one result" is
// not the same as "the right one".
func (c *Client) ScrapeScenes(ctx context.Context, endpoint, query string) ([]ScrapedScene, error) {
	if endpoint == "" || query == "" {
		return nil, fmt.Errorf("stash: scraping scene: endpoint and query are both required")
	}
	return c.scrapeScenes(ctx, endpoint, map[string]any{"query": query}, query)
}

// ScrapeSceneByID asks a stash-box about a scene Stash already has, matched
// on the file's fingerprints rather than on any text.
//
// An empty result is the ordinary answer for a library the stash-box does not
// cover, not a failure.
func (c *Client) ScrapeSceneByID(ctx context.Context, endpoint, sceneID string) ([]ScrapedScene, error) {
	if endpoint == "" || sceneID == "" {
		return nil, fmt.Errorf("stash: scraping scene: endpoint and scene id are both required")
	}
	return c.scrapeScenes(ctx, endpoint, map[string]any{"scene_id": sceneID}, sceneID)
}

// ScrapeMultiScenes asks a stash-box about many scenes at once, each matched
// on its files' fingerprints the way [Client.ScrapeSceneByID] matches one.
//
// The result is parallel to sceneIDs: one entry per scene, in the order given,
// holding that scene's candidates. A scene the stash-box does not recognise
// gets an empty entry rather than being dropped, so the two slices can be
// walked together.
//
// This is the call to reach for when identifying a whole library. Stash sends
// the stash-box one request per 40 scenes, so 40 is the natural batch: more
// only makes one failure cost more, since a failed upstream request fails the
// whole call.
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
	studio { name stored_id remote_site_id url }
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

// ScrapeSceneURL asks Stash's URL scrapers about one URL — the per-site
// scrapers matched against a studio's own page, not a stash-box.
//
// found is false when no scraper matched the URL, which is the ordinary
// answer for a page nothing recognises, not a failure.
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

// ScrapePerformerURL asks Stash's URL scrapers about one performer page — the
// per-site scrapers matched against a URL, not a stash-box. It is
// [Client.ScrapeSceneURL] for performers.
//
// found is false when no scraper matched the URL, which is the ordinary
// answer for a page nothing recognises, not a failure. The server fetches the
// page itself, so a URL only this machine can reach will not work, and what it
// does with a page that has changed is up to the scraper.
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

// ScrapeStudios searches a stash-box for studios through the server, the way
// [Client.ScrapePerformers] does for performers.
//
// query is matched against names, so it returns everything close to it;
// check the name of what comes back rather than taking the first. The server
// uses the API key configured for that stash-box, and a box with none returns
// nothing rather than an error.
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
	studios := result.ScrapeSingleStudio
	for i := range studios {
		if studios[i].URL == "" && len(studios[i].URLs) > 0 {
			studios[i].URL = studios[i].URLs[0]
		}
	}
	return studios, nil
}

// ScrapeTags searches a stash-box for tags through the server, the way
// [Client.ScrapePerformers] does for performers.
//
// query is matched against names, so check the name of what comes back rather
// than taking the first. A box with no API key configured returns nothing
// rather than an error.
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

// ScrapeContentType is what a scraper scrapes, as [Client.ListScrapers] asks
// for it. Stash's own vocabulary; it has values for kinds of object this
// package does not otherwise cover, and any of them may be passed.
type ScrapeContentType string

// ScrapeContentType values for the kinds of object this package scrapes.
const (
	ScrapesPerformers ScrapeContentType = "PERFORMER"
	ScrapesScenes     ScrapeContentType = "SCENE"
)

// ScraperSpec is what one scraper can do for one kind of object.
type ScraperSpec struct {
	// URLs are the address fragments the scraper claims: a page is handed to
	// it when its URL contains one.
	URLs []string `json:"urls"`
	// SupportedScrapes are the ways it can be driven, in Stash's own words:
	// "NAME" for a search, "FRAGMENT" for matching an existing object, and
	// "URL" for a page address.
	SupportedScrapes []string `json:"supported_scrapes"`
}

// Scraper is one of the server's installed scrapers, the community and
// built-in ones that [Client.ScrapePerformerURL] and [Client.ScrapeSceneURL]
// choose between. A nil spec means it does not scrape that kind.
type Scraper struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Performer *ScraperSpec `json:"performer"`
	Scene     *ScraperSpec `json:"scene"`
}

// ListScrapers returns the installed scrapers that handle any of the given
// kinds of object, in the order Stash lists them. There is no way to ask for
// all of them: name the kinds wanted.
//
// A scraper's ID is what [IdentifyOptions].Sources takes to name one, and its
// URLs are what to match a page address against before calling
// [Client.ScrapePerformerURL] or [Client.ScrapeSceneURL]. Scrapers are
// installed with the package manager ([Client.InstallPackages]) and picked up
// with [Client.ReloadScrapers].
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
			scene { urls supported_scrapes } } }`,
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

// ReloadScrapers makes the server re-read its scrapers directory. Needed after
// scraper files change on disk; an install through the package manager does it
// itself.
func (c *Client) ReloadScrapers(ctx context.Context) error {
	if _, err := c.do(ctx, graphqlRequest{Query: `mutation { reloadScrapers }`}); err != nil {
		return fmt.Errorf("stash: reloading scrapers: %w", err)
	}
	return nil
}

// Input converts a scraped performer into something [Client.CreatePerformerFrom]
// can take, with endpoint naming the stash-box it came from so the stash id
// is recorded against the right one.
//
// The conversions are the fiddly part and the reason this exists: heights and
// weights arrive as strings and sometimes with a unit attached, aliases
// arrive comma-separated where the input wants a list, and the first image is
// the one to keep.
func (p ScrapedPerformer) Input(endpoint string) PerformerInput {
	in := PerformerInput{
		Name:           p.Name,
		Disambiguation: p.Disambiguation,
		Gender:         p.Gender,
		Birthdate:      p.Birthdate,
		DeathDate:      p.DeathDate,
		Country:        p.Country,
		Ethnicity:      p.Ethnicity,
		EyeColor:       p.EyeColor,
		HairColor:      p.HairColor,
		HeightCM:       measure(p.Height),
		Weight:         measure(p.Weight),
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

// careerYears splits a career range the way Stash does: "2010 - 2015",
// "2010 -", "2010 - present", "2010".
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

// measure reads the leading number out of a scraped measurement. "167",
// "167 cm" and "167cm" all mean the same thing, and a scraper picks whichever
// the source used.
func measure(s string) int {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0
	}
	n, err := strconv.Atoi(s[:end])
	if err != nil {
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
