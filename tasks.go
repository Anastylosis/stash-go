package stash

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// ScanOptions selects what [Client.MetadataScan] scans and generates. Every
// generate flag defaults to off.
type ScanOptions struct {
	// Paths restricts the scan; empty scans every library path.
	Paths              []string
	Rescan             bool
	GeneratePhashes    bool
	GenerateCovers     bool
	GeneratePreviews   bool
	GenerateSprites    bool
	GenerateThumbnails bool
}

// MetadataScan starts a library scan and returns its job id.
func (c *Client) MetadataScan(ctx context.Context, opts ScanOptions) (jobID string, err error) {
	input := map[string]any{
		"rescan":                 opts.Rescan,
		"scanGeneratePhashes":    opts.GeneratePhashes,
		"scanGenerateCovers":     opts.GenerateCovers,
		"scanGeneratePreviews":   opts.GeneratePreviews,
		"scanGenerateSprites":    opts.GenerateSprites,
		"scanGenerateThumbnails": opts.GenerateThumbnails,
	}
	// Omitted when empty: Stash reads no paths as "everything".
	if len(opts.Paths) > 0 {
		input["paths"] = opts.Paths
	}

	data, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: ScanMetadataInput!) { metadataScan(input: $input) }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return "", fmt.Errorf("stash: starting metadata scan: %w", err)
	}
	var result struct {
		MetadataScan string `json:"metadataScan"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("stash: decoding scan job id: %w", err)
	}
	return result.MetadataScan, nil
}

// JobStatus is where a job has got to, in Stash's own vocabulary.
type JobStatus string

// JobStatus values.
const (
	JobReady     JobStatus = "READY"
	JobRunning   JobStatus = "RUNNING"
	JobFinished  JobStatus = "FINISHED"
	JobStopping  JobStatus = "STOPPING"
	JobCancelled JobStatus = "CANCELLED"
	JobFailed    JobStatus = "FAILED"
)

// Done reports whether the job has stopped, however it stopped.
func (s JobStatus) Done() bool {
	switch s {
	case JobFinished, JobCancelled, JobFailed:
		return true
	}
	return false
}

// Job is one entry in Stash's task queue.
type Job struct {
	ID          string    `json:"id"`
	Status      JobStatus `json:"status"`
	Description string    `json:"description"`
	// Progress is 0..1, and nil while the total is unknown.
	Progress  *float64 `json:"progress"`
	Error     *string  `json:"error"`
	AddTime   string   `json:"addTime"`
	StartTime *string  `json:"startTime"`
	EndTime   *string  `json:"endTime"`
}

const jobFields = `id status description progress error addTime startTime endTime`

// FindJob returns one job by id. found is false once it has aged out of the
// queue.
func (c *Client) FindJob(ctx context.Context, id string) (job *Job, found bool, err error) {
	data, err := c.do(ctx, graphqlRequest{
		Query:     `query($input: FindJobInput!) { findJob(input: $input) {` + jobFields + `} }`,
		Variables: map[string]any{"input": map[string]any{"id": id}},
	})
	if err != nil {
		return nil, false, fmt.Errorf("stash: finding job %s: %w", id, err)
	}
	var result struct {
		FindJob *Job `json:"findJob"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, false, fmt.Errorf("stash: decoding job %s: %w", id, err)
	}
	if result.FindJob == nil {
		return nil, false, nil
	}
	return result.FindJob, true, nil
}

// JobQueue returns every job queued or running.
func (c *Client) JobQueue(ctx context.Context) ([]Job, error) {
	data, err := c.do(ctx, graphqlRequest{Query: `{ jobQueue {` + jobFields + `} }`})
	if err != nil {
		return nil, fmt.Errorf("stash: reading job queue: %w", err)
	}
	var result struct {
		JobQueue []Job `json:"jobQueue"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding job queue: %w", err)
	}
	return result.JobQueue, nil
}

// GenerateOptions selects what [Client.MetadataGenerate] produces. Every flag
// defaults to off.
type GenerateOptions struct {
	Covers  bool
	Sprites bool
	Phashes bool

	Previews                  bool
	ImagePreviews             bool
	Markers                   bool
	Transcodes                bool
	ForceTranscodes           bool
	InteractiveHeatmapsSpeeds bool
	ImagePhashes              bool
	ImageThumbnails           bool
	ClipPreviews              bool

	// SceneIDs and Paths restrict the job; both empty means the whole library.
	SceneIDs []string
	Paths    []string

	// Overwrite regenerates what already exists.
	Overwrite bool
}

// MetadataGenerate starts a generate job and returns its id.
func (c *Client) MetadataGenerate(ctx context.Context, opts GenerateOptions) (jobID string, err error) {
	input := map[string]any{
		"covers":                    opts.Covers,
		"sprites":                   opts.Sprites,
		"phashes":                   opts.Phashes,
		"previews":                  opts.Previews,
		"imagePreviews":             opts.ImagePreviews,
		"markers":                   opts.Markers,
		"transcodes":                opts.Transcodes,
		"forceTranscodes":           opts.ForceTranscodes,
		"interactiveHeatmapsSpeeds": opts.InteractiveHeatmapsSpeeds,
		"imagePhashes":              opts.ImagePhashes,
		"imageThumbnails":           opts.ImageThumbnails,
		"clipPreviews":              opts.ClipPreviews,
		"overwrite":                 opts.Overwrite,
	}
	// Omitted when empty, as in MetadataScan.
	if len(opts.SceneIDs) > 0 {
		input["sceneIDs"] = opts.SceneIDs
	}
	if len(opts.Paths) > 0 {
		input["paths"] = opts.Paths
	}
	return c.startJob(ctx, "metadataGenerate", "GenerateMetadataInput", input)
}

// IdentifyOptions configures [Client.MetadataIdentify].
type IdentifyOptions struct {
	// Sources are stash-box endpoints or scraper ids, tried in order; empty uses
	// the server's default identify sources (an error if it has none).
	Sources []string
	// Rules are this run's own, in place of all the server has configured. Nil
	// uses the server's: its default options and those of each source.
	Rules *IdentifyRules
	// SceneIDs and Paths restrict the job; both empty means everything.
	SceneIDs []string
	Paths    []string
}

// IdentifyStrategy is what identifying does with a field that has a value.
type IdentifyStrategy string

// The strategies.
const (
	// IdentifyIgnore never sets the field.
	IdentifyIgnore IdentifyStrategy = "IGNORE"
	// IdentifyMerge adds to a list, and sets a single value only if it is empty.
	IdentifyMerge IdentifyStrategy = "MERGE"
	// IdentifyOverwrite replaces what is there.
	IdentifyOverwrite IdentifyStrategy = "OVERWRITE"
)

// IdentifyField is the rule for one field.
type IdentifyField struct {
	// Field is Stash's name: title, code, details, director, date,
	// production_date, url, studio, performers, tags or stash_ids. Merging
	// stash_ids replaces the id the scene has for the same stash-box.
	Field string
	// Strategy is IdentifyMerge if empty.
	Strategy IdentifyStrategy
	// CreateMissing creates the studio, performers or tags Stash does not have.
	CreateMissing bool
}

// IdentifyRules says what an identify job may write. The zero value fills in
// what is missing from what Stash already knows: it creates nothing, leaves the
// cover alone and skips a scene with several matches.
type IdentifyRules struct {
	// Fields without a rule are merged and create nothing.
	Fields []IdentifyField
	// PerformerGenders limits which performers are added; empty means all. One
	// whose gender the source does not give is always added.
	PerformerGenders []string
	SetCoverImage    bool
	SetOrganized     bool
	// TakeFirstMatch uses the first of several matches instead of skipping the
	// scene. MultipleMatchTagID is a tag for the scenes skipped.
	TakeFirstMatch     bool
	MultipleMatchTagID string
	// CreateSingleNames lets CreateMissing create performers with a name of one
	// word. Stash can also tag the scenes where one was left out, which is not
	// offered: in 0.32 it can take all other tags off them.
	CreateSingleNames bool
}

var identifyFields = []string{"title", "code", "details", "director", "date", "production_date", "url", "studio", "performers", "tags", "stash_ids"}

func (r IdentifyRules) input() (map[string]any, error) {
	fields := make([]map[string]any, 0, len(r.Fields))
	for _, f := range r.Fields {
		// Stash ignores a rule for a name it does not know, and all but the first
		// for one field.
		if !slices.Contains(identifyFields, f.Field) {
			return nil, fmt.Errorf("stash: identifying: no field %q, want one of %s", f.Field, strings.Join(identifyFields, ", "))
		}
		if slices.ContainsFunc(fields, func(o map[string]any) bool { return o["field"] == f.Field }) {
			return nil, fmt.Errorf("stash: identifying: two rules for %s", f.Field)
		}
		strategy := f.Strategy
		if strategy == "" {
			strategy = IdentifyMerge
		}
		fields = append(fields, map[string]any{"field": f.Field, "strategy": strategy, "createMissing": f.CreateMissing})
	}
	in := map[string]any{
		"fieldOptions":             fields,
		"setCoverImage":            r.SetCoverImage,
		"setOrganized":             r.SetOrganized,
		"skipMultipleMatches":      !r.TakeFirstMatch,
		"skipSingleNamePerformers": !r.CreateSingleNames,
	}
	if len(r.PerformerGenders) > 0 {
		in["performerGenders"] = r.PerformerGenders
	}
	putStrings(in, map[string]string{"skipMultipleMatchTag": r.MultipleMatchTagID})
	return in, nil
}

// MetadataIdentify starts an identify job, which writes metadata according to
// opts.Rules or else the server's field rules, and returns its id.
func (c *Client) MetadataIdentify(ctx context.Context, opts IdentifyOptions) (jobID string, err error) {
	// The job itself knows nothing of the configured defaults: without options
	// it overwrites covers and takes the first of several matches.
	input := map[string]any{}
	var configured []any
	if opts.Rules != nil {
		rules, err := opts.Rules.input()
		if err != nil {
			return "", err
		}
		input["options"] = rules
	}
	if opts.Rules == nil || len(opts.Sources) == 0 {
		defaults, err := c.identifyDefaults(ctx)
		if err != nil {
			return "", err
		}
		configured, _ = defaults["sources"].([]any)
		if o := defaults["options"]; o != nil && opts.Rules == nil {
			input["options"] = o
		}
	}
	if opts.Rules != nil {
		configured = withoutOptions(configured)
	}
	if len(opts.Sources) == 0 {
		if len(configured) == 0 {
			return "", fmt.Errorf("stash: identifying: no sources given and the server has no default identify sources")
		}
		input["sources"] = configured
	} else {
		sources := make([]map[string]any, 0, len(opts.Sources))
		for _, s := range opts.Sources {
			key := "scraper_id"
			if strings.Contains(s, "://") {
				key = "stash_box_endpoint"
			}
			source := map[string]any{"source": map[string]any{key: s}}
			if o := sourceOptions(configured, key, s); o != nil {
				source["options"] = o
			}
			sources = append(sources, source)
		}
		input["sources"] = sources
	}
	if len(opts.SceneIDs) > 0 {
		input["sceneIDs"] = opts.SceneIDs
	}
	if len(opts.Paths) > 0 {
		input["paths"] = opts.Paths
	}
	return c.startJob(ctx, "metadataIdentify", "IdentifyMetadataInput", input)
}

// CleanOptions configures [Client.MetadataClean].
type CleanOptions struct {
	// Paths restricts the job; empty means the whole library.
	Paths []string
	// DryRun reports what would be removed without removing it.
	DryRun                bool
	IgnoreZipFileContents bool
}

// MetadataClean starts a job removing the records of files no longer on disk —
// including those on an unmounted drive — and returns its id. Use DryRun first.
func (c *Client) MetadataClean(ctx context.Context, opts CleanOptions) (jobID string, err error) {
	input := map[string]any{
		"dryRun":                opts.DryRun,
		"ignoreZipFileContents": opts.IgnoreZipFileContents,
	}
	if len(opts.Paths) > 0 {
		input["paths"] = opts.Paths
	}
	return c.startJob(ctx, "metadataClean", "CleanMetadataInput", input)
}

// CleanGeneratedOptions selects what [Client.MetadataCleanGenerated] deletes.
// Nothing is selected by default.
type CleanGeneratedOptions struct {
	// Markers covers marker previews, screenshots and streams.
	Sprites         bool
	Screenshots     bool
	Transcodes      bool
	Markers         bool
	ImageThumbnails bool
	// BlobFiles selects covers and images stored as files: an unreferenced one
	// may be the only copy.
	BlobFiles bool
	// DryRun logs what would be deleted ([Client.Logs]) without deleting.
	DryRun bool
}

// MetadataCleanGenerated starts a job that deletes generated files Stash can
// no longer match to its database, and returns its id. It deletes from the
// server's disk: use DryRun first.
func (c *Client) MetadataCleanGenerated(ctx context.Context, opts CleanGeneratedOptions) (jobID string, err error) {
	if !opts.Sprites && !opts.Screenshots && !opts.Transcodes && !opts.Markers && !opts.ImageThumbnails && !opts.BlobFiles {
		return "", fmt.Errorf("stash: cleaning generated files: nothing selected to clean")
	}
	return c.startJob(ctx, "metadataCleanGenerated", "CleanGeneratedInput", map[string]any{
		"blobFiles":       opts.BlobFiles,
		"sprites":         opts.Sprites,
		"screenshots":     opts.Screenshots,
		"transcodes":      opts.Transcodes,
		"markers":         opts.Markers,
		"imageThumbnails": opts.ImageThumbnails,
		"dryRun":          opts.DryRun,
	})
}

// AutoTagOptions configures [Client.MetadataAutoTag]. "*" means all of a kind;
// an empty list matches nothing.
type AutoTagOptions struct {
	Paths      []string
	Performers []string
	Studios    []string
	Tags       []string
}

// MetadataAutoTag starts a job tagging scenes whose path contains a
// performer's, studio's or tag's name, and returns its id.
func (c *Client) MetadataAutoTag(ctx context.Context, opts AutoTagOptions) (jobID string, err error) {
	input := map[string]any{}
	for key, v := range map[string][]string{
		"paths": opts.Paths, "performers": opts.Performers,
		"studios": opts.Studios, "tags": opts.Tags,
	} {
		if len(v) > 0 {
			input[key] = v
		}
	}
	if len(opts.Performers)+len(opts.Studios)+len(opts.Tags) == 0 {
		return "", fmt.Errorf("stash: auto-tag: nothing to match against")
	}
	return c.startJob(ctx, "metadataAutoTag", "AutoTagMetadataInput", input)
}

// StopJob asks Stash to stop one job, without waiting for it to stop.
func (c *Client) StopJob(ctx context.Context, jobID string) error {
	if jobID == "" {
		return fmt.Errorf("stash: stopping job: no id")
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($id: ID!) { stopJob(job_id: $id) }`,
		Variables: map[string]any{"id": jobID},
	})
	if err != nil {
		return fmt.Errorf("stash: stopping job %s: %w", jobID, err)
	}
	return nil
}

// StopAllJobs asks Stash to stop everything queued and running.
func (c *Client) StopAllJobs(ctx context.Context) error {
	if _, err := c.do(ctx, graphqlRequest{Query: `mutation { stopAllJobs }`}); err != nil {
		return fmt.Errorf("stash: stopping all jobs: %w", err)
	}
	return nil
}

// OptimiseDatabase starts a database optimisation job and returns its id.
func (c *Client) OptimiseDatabase(ctx context.Context) (jobID string, err error) {
	id, err := c.simpleJob(ctx, "optimiseDatabase")
	if err != nil {
		return "", fmt.Errorf("stash: optimising the database: %w", err)
	}
	return id, nil
}

// startJob runs a metadata mutation and returns its job id.
func (c *Client) startJob(ctx context.Context, mutation, inputType string, input map[string]any) (string, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: ` + inputType + `!) { ` + mutation + `(input: $input) }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return "", fmt.Errorf("stash: starting %s: %w", mutation, err)
	}
	var result map[string]string
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("stash: decoding %s job id: %w", mutation, err)
	}
	return result[mutation], nil
}

const identifyOptionFields = `fieldOptions { field strategy createMissing } performerGenders setCoverImage
	setOrganized skipMultipleMatches skipMultipleMatchTag skipSingleNamePerformers skipSingleNamePerformerTag`

// identifyDefaults reads the server's default identify sources and options,
// in the shape IdentifyMetadataInput takes.
func (c *Client) identifyDefaults(ctx context.Context) (map[string]any, error) {
	r, err := result[map[string]map[string]map[string]any](ctx, c, "reading the default identify sources",
		`{ configuration { defaults { identify {
			sources { source { stash_box_endpoint scraper_id } options { `+identifyOptionFields+` } }
			options { `+identifyOptionFields+` } } } } }`, nil, "configuration")
	if err != nil {
		return nil, err
	}
	return r["defaults"]["identify"], nil
}

// withoutOptions are the sources alone: options of their own would override the
// rules of a run.
func withoutOptions(configured []any) []any {
	var out []any
	for _, s := range configured {
		if entry, ok := s.(map[string]any); ok {
			out = append(out, map[string]any{"source": entry["source"]})
		}
	}
	return out
}

// sourceOptions returns the options configured for one source, or nil.
func sourceOptions(configured []any, key, id string) any {
	for _, s := range configured {
		entry, _ := s.(map[string]any)
		if source, _ := entry["source"].(map[string]any); source[key] == id {
			return entry["options"]
		}
	}
	return nil
}
