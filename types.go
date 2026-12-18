package stash

// Scene is a scene as returned by findScene / findScenes.
type Scene struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Code  string `json:"code"`
	Date  string `json:"date"`
	// ProductionDate is when the scene was shot, Date when it was released.
	ProductionDate string       `json:"production_date"`
	Details        string       `json:"details"`
	Director       string       `json:"director"`
	URLs           []string     `json:"urls"`
	Rating100      *int         `json:"rating100"`
	Organized      bool         `json:"organized"`
	OCounter       int          `json:"o_counter"`
	Files          []File       `json:"files"`
	Tags           []Tag        `json:"tags"`
	Performers     []Performer  `json:"performers"`
	Studio         *Studio      `json:"studio"`
	StashIDs       []StashID    `json:"stash_ids"`
	Galleries      []Gallery    `json:"galleries"`
	Captions       []Caption    `json:"captions"`
	Groups         []SceneGroup `json:"groups"`

	// PlayDuration is how long this scene has been watched for in total,
	// in seconds, and ResumeTime where playback left off.
	PlayCount    int     `json:"play_count"`
	PlayDuration float64 `json:"play_duration"`
	LastPlayedAt *string `json:"last_played_at"`
	ResumeTime   float64 `json:"resume_time"`

	// CreatedAt and UpdatedAt are the record's timestamps, as the server
	// formats them; pass UpdatedAt back as [SceneFilter.UpdatedAfter] to
	// mirror incrementally.
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`

	CustomFields map[string]any `json:"custom_fields"`

	// Interactive is set when a funscript sits next to the video;
	// InteractiveSpeed is its average speed, nil when unknown.
	Interactive      bool `json:"interactive"`
	InteractiveSpeed *int `json:"interactive_speed"`
}

// SceneGroup is a scene's membership of a group — what Stash called a movie
// before 0.28. SceneIndex is the scene's place in it, and is nil for a group
// that does not order its scenes.
type SceneGroup struct {
	Group      Group `json:"group"`
	SceneIndex *int  `json:"scene_index"`
}

// SceneGroupInput puts a scene in a group, at SceneIndex when the group
// orders its scenes.
type SceneGroupInput struct {
	GroupID    string `json:"group_id"`
	SceneIndex *int   `json:"scene_index,omitempty"`
}

// Group is a Stash group, as a scene reports its membership of one. Only the
// fields the scene selection asks for.
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// HasStashID reports whether the scene carries stash-box metadata.
func (s *Scene) HasStashID() bool { return len(s.StashIDs) > 0 }

// TagIDs returns the ids of the scene's tags, in the order Stash lists them.
// A scene with none returns an empty, non-nil slice, so the result can be
// handed to [SceneUpdate] or compared without a nil check.
func (s *Scene) TagIDs() []string {
	ids := make([]string, 0, len(s.Tags))
	for _, t := range s.Tags {
		ids = append(ids, t.ID)
	}
	return ids
}

// PerformerIDs returns the ids of the scene's performers, in order, as an
// empty non-nil slice when there are none, like [Scene.TagIDs].
func (s *Scene) PerformerIDs() []string {
	ids := make([]string, 0, len(s.Performers))
	for _, p := range s.Performers {
		ids = append(ids, p.ID)
	}
	return ids
}

// PrimaryFile returns the file Stash treats as canonical, or nil when the
// scene has none.
func (s *Scene) PrimaryFile() *File {
	if len(s.Files) == 0 {
		return nil
	}
	return &s.Files[0]
}

// File is one video file backing a scene. A scene has several when Stash has
// attached re-detected duplicates to it.
type File struct {
	ID           string        `json:"id"`
	Basename     string        `json:"basename"`
	Path         string        `json:"path"`
	Size         int64         `json:"size"`
	ModTime      string        `json:"mod_time"`
	Format       string        `json:"format"`
	Width        int           `json:"width"`
	Height       int           `json:"height"`
	Duration     float64       `json:"duration"`
	VideoCodec   string        `json:"video_codec"`
	AudioCodec   string        `json:"audio_codec"`
	FrameRate    float64       `json:"frame_rate"`
	BitRate      int64         `json:"bit_rate"`
	Fingerprints []Fingerprint `json:"fingerprints"`
}

// Fingerprint returns the value of the named hash ("oshash", "phash", "md5").
func (f *File) Fingerprint(kind string) (string, bool) {
	for _, fp := range f.Fingerprints {
		if fp.Type == kind {
			return fp.Value, true
		}
	}
	return "", false
}

// Caption is one subtitle track Stash has attached to a scene. Stash
// discovers these by scanning for sidecar files next to the video; they are
// read-only in GraphQL, so a caption cannot be attached over the API — only
// written to disk and picked up by [Client.MetadataScan].
//
// LanguageCode is the bare ISO 639 subtag Stash parsed off the filename
// (`clip.pt.srt` gives "pt"). Stash parses it with language.ParseBase and
// silently attaches nothing for anything it cannot parse, so a regional tag
// never appears here — a file named `clip.pt-BR.srt` is simply not a
// caption as far as Stash is concerned.
type Caption struct {
	LanguageCode string `json:"language_code"`
	CaptionType  string `json:"caption_type"`
}

// Fingerprint is one content hash of a file.
type Fingerprint struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// Tag attached to a scene, and as the tag queries return one.
//
// A tag reached through a scene carries only ID and Name — the shared scene
// selection asks for no more.
type Tag struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	SortName      string         `json:"sort_name"`
	Description   string         `json:"description"`
	Aliases       []string       `json:"aliases"`
	Favorite      bool           `json:"favorite"`
	IgnoreAutoTag bool           `json:"ignore_auto_tag"`
	CreatedAt     string         `json:"created_at"`
	UpdatedAt     string         `json:"updated_at"`
	CustomFields  map[string]any `json:"custom_fields"`
	ImagePath     string         `json:"image_path"`
	SceneCount    int            `json:"scene_count"`
	StashIDs      []StashID      `json:"stash_ids"`
	// Parents and Children are one level deep: a hierarchy queried in full
	// would carry the whole tree on every tag in it.
	Parents  []Tag `json:"parents"`
	Children []Tag `json:"children"`
}

// Performer attached to a scene.
// Performer as returned by the performer queries.
//
// A performer reached through a scene carries only ID, Name and Gender: the
// shared scene selection asks for nothing more, because a page of scenes would
// otherwise drag a full performer record along for every credit. Gender is
// there so a rule can skip credits without a lookup each.
// [Client.FindPerformerByID] and [Client.FindPerformers] fill the rest in.
type Performer struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Disambiguation string   `json:"disambiguation"`
	Gender         string   `json:"gender"`
	Birthdate      string   `json:"birthdate"`
	DeathDate      string   `json:"death_date"`
	Country        string   `json:"country"`
	Ethnicity      string   `json:"ethnicity"`
	EyeColor       string   `json:"eye_color"`
	HairColor      string   `json:"hair_color"`
	HeightCM       int      `json:"height_cm"`
	Weight         int      `json:"weight"`
	Measurements   string   `json:"measurements"`
	FakeTits       string   `json:"fake_tits"`
	PenisLength    *float64 `json:"penis_length"`
	Circumcised    string   `json:"circumcised"`
	// CareerStart and CareerEnd are strings on the wire, not numbers: Stash
	// stores them as years but declares them String, and decoding them as
	// ints fails every performer query.
	CareerStart   string    `json:"career_start"`
	CareerEnd     string    `json:"career_end"`
	Tattoos       string    `json:"tattoos"`
	Piercings     string    `json:"piercings"`
	Aliases       []string  `json:"alias_list"`
	URLs          []string  `json:"urls"`
	Details       string    `json:"details"`
	Favorite      bool      `json:"favorite"`
	IgnoreAutoTag bool      `json:"ignore_auto_tag"`
	Rating100     *int      `json:"rating100"`
	ImagePath     string    `json:"image_path"`
	SceneCount    int       `json:"scene_count"`
	OCounter      int       `json:"o_counter"`
	Tags          []Tag     `json:"tags"`
	StashIDs      []StashID `json:"stash_ids"`
	CreatedAt     string    `json:"created_at"`
	UpdatedAt     string    `json:"updated_at"`

	CustomFields map[string]any `json:"custom_fields"`
}

// Gallery attached to a scene.
type Gallery struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// StashID links a scene to its entry in an external stash-box instance.
// Endpoint is the stash-box GraphQL URL; ID is the remote UUID.
type StashID struct {
	Endpoint string `json:"endpoint"`
	ID       string `json:"stash_id"`
}

// SceneUpdate is the payload for a scene update.
//
// Pointer and slice fields are omitted when nil, so only what you set is
// written. That is what makes a partial metadata push non-destructive — an
// unset Title leaves the existing title alone rather than clearing it.
//
// For the same reason an empty list cannot clear anything, so
// [Client.UpdateScene] rejects a non-nil empty slice instead of dropping it
// silently. Leave a list nil to keep it; use [Client.ClearSceneFields] to empty
// it.
type SceneUpdate struct {
	ID             string    `json:"id"`
	Title          *string   `json:"title,omitempty"`
	Code           *string   `json:"code,omitempty"`
	Details        *string   `json:"details,omitempty"`
	Director       *string   `json:"director,omitempty"`
	Date           *string   `json:"date,omitempty"`
	ProductionDate *string   `json:"production_date,omitempty"`
	Rating100      *int      `json:"rating100,omitempty"`
	URLs           []string  `json:"urls,omitempty"`
	TagIDs         []string  `json:"tag_ids,omitempty"`
	PerformerIDs   []string  `json:"performer_ids,omitempty"`
	StudioID       *string   `json:"studio_id,omitempty"`
	GalleryIDs     []string  `json:"gallery_ids,omitempty"`
	Organized      *bool     `json:"organized,omitempty"`
	StashIDs       []StashID `json:"stash_ids,omitempty"`
	// Groups replaces the scene's group memberships.
	Groups []SceneGroupInput `json:"groups,omitempty"`
	// ResumeTime and PlayDuration are in seconds.
	ResumeTime   *float64 `json:"resume_time,omitempty"`
	PlayDuration *float64 `json:"play_duration,omitempty"`

	// PrimaryFileID picks which of the scene's files it streams from, and
	// which one's resolution and codec it reports as its own. The file must
	// already belong to the scene. [Client.SetPrimaryFile] is this field on
	// its own.
	PrimaryFileID *string `json:"primary_file_id,omitempty"`

	// CoverImage is a data URI ("data:image/jpeg;base64,…").
	//
	// This package deliberately does not fetch it for you: downloading an
	// arbitrary scraped URL needs SSRF validation, a size cap and an expiry
	// policy, all of which belong to the calling program rather than to a
	// Stash client.
	CoverImage *string `json:"cover_image,omitempty"`

	CustomFields *CustomFieldsUpdate `json:"custom_fields,omitempty"`
}

// SceneFilter narrows FindScenes.
//
// Fields tagged `json:"-"` are resolved client-side into the server's filter
// shape — PerformerName and StudioName each cost an extra lookup to turn a
// name into an ID.
type SceneFilter struct {
	Organized     *bool  `json:"organized,omitempty"`
	PerformerName string `json:"-"`
	StudioName    string `json:"-"`

	// HasStashID selects scenes that do (true) or do not (false) carry
	// stash-box metadata. Nil means "either".
	HasStashID *bool `json:"-"`

	// StashIDEndpoint narrows HasStashID to one stash-box. Ignored without
	// HasStashID.
	StashIDEndpoint string `json:"-"`

	// TitleContains matches anywhere in the title, case-insensitively.
	TitleContains string `json:"-"`

	// Missing is one of Stash's is_missing names: "date", "studio",
	// "stash_id", "phash" and so on.
	Missing string `json:"-"`

	// Resolution, ResolutionBelow and ResolutionAbove compare against one of
	// Stash's bands ("STANDARD", "FULL_HD", "FOUR_K" …): inside it, wholly
	// below or wholly above. Stash takes one, so set at most one.
	Resolution      string `json:"-"`
	ResolutionBelow string `json:"-"`
	ResolutionAbove string `json:"-"`

	// DurationMin and DurationMax bound the length in whole seconds,
	// inclusive at both ends. Zero means unbounded.
	DurationMin int `json:"-"`
	DurationMax int `json:"-"`

	// PathContains matches scenes whose file path contains this substring.
	PathContains string `json:"-"`

	// HasDate selects scenes that do (true) or do not (false) carry a date.
	// Nil means "either".
	HasDate *bool `json:"-"`

	// MultiFile selects scenes with more than one file attached (true) or
	// with exactly one (false). Nil means "either".
	//
	// Stash attaches a re-detected file to the scene that already has its
	// hash rather than creating a second scene, so true is how the
	// duplicates that never became separate scenes are found.
	MultiFile *bool `json:"-"`

	// TagNames selects scenes carrying every one of these tags, and
	// ExcludeTagNames scenes carrying none of them. Both are resolved to
	// ids first, and a name no tag has is an error rather than an empty
	// result — the same reason [ErrPerformerNotFound] exists.
	TagNames        []string `json:"-"`
	ExcludeTagNames []string `json:"-"`

	// DateBefore and DateAfter bound the date, exclusive at both ends, in
	// Stash's own "2006-01-02" notation. A scene with no date matches
	// neither: an absent date is not an early one.
	DateBefore string `json:"-"`
	DateAfter  string `json:"-"`

	// UpdatedAfter selects scenes whose record changed after this
	// timestamp, exclusive, in RFC 3339 or Stash's "2006-01-02 15:04:05".
	// Remember the newest updated_at seen and pass it next time to mirror
	// a library incrementally.
	UpdatedAfter string `json:"-"`
}
