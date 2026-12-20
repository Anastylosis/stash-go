package stash

// Scene is a scene as the scene queries return it.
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

	// PlayDuration and ResumeTime are in seconds.
	PlayCount int `json:"play_count"`
	// PlayHistory and OHistory are the recorded times, newest first.
	PlayHistory  []string `json:"play_history"`
	OHistory     []string `json:"o_history"`
	PlayDuration float64  `json:"play_duration"`
	LastPlayedAt *string  `json:"last_played_at"`
	ResumeTime   float64  `json:"resume_time"`

	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`

	CustomFields map[string]any `json:"custom_fields"`
	// Paths are URLs for [Client.Fetch]; empty where not generated.
	Paths ScenePaths `json:"paths"`

	Interactive      bool `json:"interactive"`
	InteractiveSpeed *int `json:"interactive_speed"`
}

// SceneGroup is a scene's membership of a group; SceneIndex is nil for a group
// that does not order its scenes.
type SceneGroup struct {
	Group      Group `json:"group"`
	SceneIndex *int  `json:"scene_index"`
}

// SceneGroupInput puts a scene in a group.
type SceneGroupInput struct {
	GroupID    string `json:"group_id"`
	SceneIndex *int   `json:"scene_index,omitempty"`
}

// HasStashID reports whether the scene carries stash-box metadata.
func (s *Scene) HasStashID() bool { return len(s.StashIDs) > 0 }

// TagIDs returns the ids of the scene's tags, never nil.
func (s *Scene) TagIDs() []string {
	ids := make([]string, 0, len(s.Tags))
	for _, t := range s.Tags {
		ids = append(ids, t.ID)
	}
	return ids
}

// PerformerIDs returns the ids of the scene's performers, never nil.
func (s *Scene) PerformerIDs() []string {
	ids := make([]string, 0, len(s.Performers))
	for _, p := range s.Performers {
		ids = append(ids, p.ID)
	}
	return ids
}

// PrimaryFile returns the scene's primary file, or nil when it has none.
func (s *Scene) PrimaryFile() *File {
	if len(s.Files) == 0 {
		return nil
	}
	return &s.Files[0]
}

// File is one file backing a scene.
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

// Caption is one subtitle track Stash found beside a scene's video.
type Caption struct {
	LanguageCode string `json:"language_code"`
	CaptionType  string `json:"caption_type"`
}

// Fingerprint is one content hash of a file.
type Fingerprint struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// Tag is a tag; one reached through a scene carries only ID and Name.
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
	// The counts are of objects carrying this tag itself.
	SceneMarkerCount int       `json:"scene_marker_count"`
	ImageCount       int       `json:"image_count"`
	GalleryCount     int       `json:"gallery_count"`
	PerformerCount   int       `json:"performer_count"`
	StudioCount      int       `json:"studio_count"`
	GroupCount       int       `json:"group_count"`
	ParentCount      int       `json:"parent_count"`
	ChildCount       int       `json:"child_count"`
	StashIDs         []StashID `json:"stash_ids"`
	// Parents and Children are one level deep.
	Parents  []Tag `json:"parents"`
	Children []Tag `json:"children"`
}

// Performer is a performer; one reached through a scene carries only ID, Name
// and Gender.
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
	CareerStart    string   `json:"career_start"`
	CareerEnd      string   `json:"career_end"`
	Tattoos        string   `json:"tattoos"`
	Piercings      string   `json:"piercings"`
	Aliases        []string `json:"alias_list"`
	URLs           []string `json:"urls"`
	Details        string   `json:"details"`
	Favorite       bool     `json:"favorite"`
	IgnoreAutoTag  bool     `json:"ignore_auto_tag"`
	Rating100      *int     `json:"rating100"`
	ImagePath      string   `json:"image_path"`
	SceneCount     int      `json:"scene_count"`
	OCounter       int      `json:"o_counter"`
	ImageCount     int      `json:"image_count"`
	GalleryCount   int      `json:"gallery_count"`
	GroupCount     int      `json:"group_count"`
	// PerformerCount is how many other performers this one appears with.
	PerformerCount int `json:"performer_count"`
	// Groups carry only ID and Name.
	Groups    []Group   `json:"groups"`
	Tags      []Tag     `json:"tags"`
	StashIDs  []StashID `json:"stash_ids"`
	CreatedAt string    `json:"created_at"`
	UpdatedAt string    `json:"updated_at"`

	CustomFields map[string]any `json:"custom_fields"`
}

// StashID links an object to its entry on a stash-box: Endpoint is the box's
// GraphQL URL, ID the remote id.
type StashID struct {
	Endpoint string `json:"endpoint"`
	ID       string `json:"stash_id"`
}

// SceneUpdate changes a scene: a nil field is left alone, a set one is
// written, and a non-nil empty list empties that list.
// [Client.ClearSceneFields] empties the others.
type SceneUpdate struct {
	ID             string            `json:"id"`
	Title          *string           `json:"title,omitempty"`
	Code           *string           `json:"code,omitempty"`
	Details        *string           `json:"details,omitempty"`
	Director       *string           `json:"director,omitempty"`
	Date           *string           `json:"date,omitempty"`
	ProductionDate *string           `json:"production_date,omitempty"`
	Rating100      *int              `json:"rating100,omitempty"`
	URLs           []string          `json:"urls,omitempty"`
	TagIDs         []string          `json:"tag_ids,omitempty"`
	PerformerIDs   []string          `json:"performer_ids,omitempty"`
	StudioID       *string           `json:"studio_id,omitempty"`
	GalleryIDs     []string          `json:"gallery_ids,omitempty"`
	Organized      *bool             `json:"organized,omitempty"`
	StashIDs       []StashID         `json:"stash_ids,omitempty"`
	Groups         []SceneGroupInput `json:"groups,omitempty"`
	PlayDuration   *float64          `json:"play_duration,omitempty"`

	// PrimaryFileID picks which of the scene's own files it streams.
	PrimaryFileID *string `json:"primary_file_id,omitempty"`

	// CoverImage is a data URI; write-only.
	CoverImage *string `json:"cover_image,omitempty"`

	CustomFields *CustomFieldsUpdate `json:"custom_fields,omitempty"`
}

// SceneFilter narrows the scene queries. Name fields are resolved to ids first.
type SceneFilter struct {
	Organized     *bool  `json:"organized,omitempty"`
	PerformerName string `json:"-"`
	StudioName    string `json:"-"`

	HasStashID *bool `json:"-"`

	// StashIDEndpoint narrows HasStashID to one stash-box.
	StashIDEndpoint string `json:"-"`

	TitleContains string `json:"-"`

	// Missing is one of Stash's is_missing names.
	Missing string `json:"-"`

	// Set at most one of Resolution, ResolutionBelow and ResolutionAbove.
	Resolution      string `json:"-"`
	ResolutionBelow string `json:"-"`
	ResolutionAbove string `json:"-"`

	// DurationMin and DurationMax are whole seconds, inclusive; zero is unbounded.
	DurationMin int `json:"-"`
	DurationMax int `json:"-"`

	PathContains string `json:"-"`

	HasDate *bool `json:"-"`

	// MultiFile selects scenes with more than one file (true) or exactly one.
	MultiFile *bool `json:"-"`

	// TagNames: every one of these tags; ExcludeTagNames: none of them.
	TagNames        []string `json:"-"`
	ExcludeTagNames []string `json:"-"`

	// DateBefore and DateAfter are exclusive, in "2006-01-02" notation.
	DateBefore string `json:"-"`
	DateAfter  string `json:"-"`

	// UpdatedAfter is exclusive: an updated_at the server returned (RFC 3339).
	UpdatedAfter string `json:"-"`

	// Criteria is merged last: any SceneFilterType criterion, in Stash's notation.
	Criteria map[string]any `json:"-"`
}
