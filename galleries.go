package stash

import (
	"context"
	"fmt"
)

// Gallery is a gallery: a zip, a folder, or a set made by hand. One reached
// through a scene or an image carries only ID and Title.
type Gallery struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Code         string   `json:"code"`
	URLs         []string `json:"urls"`
	Date         string   `json:"date"`
	Details      string   `json:"details"`
	Photographer string   `json:"photographer"`
	Rating100    *int     `json:"rating100"`
	Organized    bool     `json:"organized"`
	// Files is the zip behind a zip gallery; Folder the folder behind a
	// folder gallery. A gallery made by hand has neither.
	Files      []File           `json:"files"`
	Folder     *Folder          `json:"folder"`
	Chapters   []GalleryChapter `json:"chapters"`
	Scenes     []Scene          `json:"scenes"`
	Studio     *Studio          `json:"studio"`
	ImageCount int              `json:"image_count"`
	Tags       []Tag            `json:"tags"`
	Performers []Performer      `json:"performers"`
	// Cover carries only the cover image's ID.
	Cover        *Image         `json:"cover"`
	Paths        GalleryPaths   `json:"paths"`
	CreatedAt    string         `json:"created_at"`
	UpdatedAt    string         `json:"updated_at"`
	CustomFields map[string]any `json:"custom_fields"`
}

// GalleryPaths are a gallery's URLs, for [Client.Fetch].
type GalleryPaths struct {
	Cover   string `json:"cover"`
	Preview string `json:"preview"`
}

// GalleryChapter marks where a chapter starts in a gallery; ImageIndex is
// 1-based.
type GalleryChapter struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	ImageIndex int    `json:"image_index"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// GalleryFields is the selection the gallery queries use; scenes carry only
// id and title.
const GalleryFields = `
	id title code urls date details photographer rating100 organized
	files { id path basename size mod_time fingerprints { type value } }
	folder { id path }
	chapters { id title image_index created_at updated_at }
	scenes { id title }
	studio { id name }
	image_count
	tags { id name }
	performers { id name gender }
	cover { id }
	paths { cover preview }
	created_at updated_at custom_fields`

// GalleryInput is a gallery to create by hand. Every field but Title is
// optional and omitted when empty.
type GalleryInput struct {
	Title        string
	Code         string
	URLs         []string
	Date         string
	Details      string
	Photographer string
	Rating100    *int
	Organized    *bool
	SceneIDs     []string
	StudioID     string
	TagIDs       []string
	PerformerIDs []string
	CustomFields map[string]any
}

func (g GalleryInput) fields() map[string]any {
	in := map[string]any{"title": g.Title}
	putStrings(in, map[string]string{"code": g.Code, "date": g.Date, "details": g.Details, "photographer": g.Photographer, "studio_id": g.StudioID})
	putLists(in, map[string][]string{"urls": g.URLs, "scene_ids": g.SceneIDs, "tag_ids": g.TagIDs, "performer_ids": g.PerformerIDs})
	putBools(in, map[string]*bool{"organized": g.Organized})
	if g.Rating100 != nil {
		in["rating100"] = *g.Rating100
	}
	if len(g.CustomFields) > 0 {
		in["custom_fields"] = g.CustomFields
	}
	return in
}

// GalleryUpdate changes a gallery: a nil field is left alone, a set one is
// written, and a non-nil empty list empties that list.
type GalleryUpdate struct {
	ID string

	Title         *string
	Code          *string
	Date          *string
	Details       *string
	Photographer  *string
	Rating100     *int
	Organized     *bool
	StudioID      *string
	PrimaryFileID *string

	URLs         []string
	SceneIDs     []string
	TagIDs       []string
	PerformerIDs []string
	CustomFields *CustomFieldsUpdate
}

func (u GalleryUpdate) fields() map[string]any {
	in := map[string]any{"id": u.ID}
	putStringPtrs(in, map[string]*string{"title": u.Title, "code": u.Code, "date": u.Date, "details": u.Details,
		"photographer": u.Photographer, "studio_id": u.StudioID, "primary_file_id": u.PrimaryFileID})
	putListPtrs(in, map[string][]string{"urls": u.URLs, "scene_ids": u.SceneIDs, "tag_ids": u.TagIDs, "performer_ids": u.PerformerIDs})
	putBools(in, map[string]*bool{"organized": u.Organized})
	if u.Rating100 != nil {
		in["rating100"] = *u.Rating100
	}
	if u.CustomFields != nil {
		in["custom_fields"] = *u.CustomFields
	}
	return in
}

// GalleryFilter narrows the gallery queries. An unset field does not filter.
type GalleryFilter struct {
	TitleContains string
	PathContains  string
	Organized     *bool
	// Criteria is merged last: any GalleryFilterType criterion.
	Criteria map[string]any
}

func (f GalleryFilter) criteria() map[string]any {
	out := map[string]any{}
	if f.TitleContains != "" {
		out["title"] = contains(f.TitleContains)
	}
	if f.PathContains != "" {
		out["path"] = contains(f.PathContains)
	}
	if f.Organized != nil {
		out["organized"] = *f.Organized
	}
	mergeCriteria(out, f.Criteria)
	return out
}

var galleryPage = page{"findGalleries", "galleries", "gallery_filter", "GalleryFilterType", "id"}

// FindGallery returns one gallery by id.
func (c *Client) FindGallery(ctx context.Context, id string) (*Gallery, bool, error) {
	return findByID[Gallery](ctx, c, "findGallery", GalleryFields, id)
}

// FindGalleries returns one page of galleries, sorted by id, and the total.
func (c *Client) FindGalleries(ctx context.Context, filter GalleryFilter, page, perPage int) ([]Gallery, int, error) {
	return findPage[Gallery](ctx, c, galleryPage, GalleryFields, filter.criteria(), page, perPage)
}

// FindAllGalleries pages through every gallery matching the filter.
func (c *Client) FindAllGalleries(ctx context.Context, filter GalleryFilter, progress Progress) ([]Gallery, error) {
	return paginate(ctx, "galleries", 100, progress, func(page, perPage int) ([]Gallery, int, error) {
		return c.FindGalleries(ctx, filter, page, perPage)
	})
}

// GalleryImage returns the image at index (0-based) in a gallery's order.
func (c *Client) GalleryImage(ctx context.Context, galleryID string, index int) (*Image, error) {
	r, err := result[*struct {
		Image *Image `json:"image"`
	}](ctx, c, fmt.Sprintf("reading image %d of gallery %s", index, galleryID),
		`query($id: ID!, $i: Int!) { findGallery(id: $id) { image(index: $i) {`+ImageFields+`} } }`,
		map[string]any{"id": galleryID, "i": index}, "findGallery")
	if err != nil {
		return nil, err
	}
	if r == nil || r.Image == nil {
		return nil, fmt.Errorf("stash: gallery %s has no image %d", galleryID, index)
	}
	return r.Image, nil
}

// CreateGallery creates a gallery by hand and returns its id.
func (c *Client) CreateGallery(ctx context.Context, in GalleryInput) (string, error) {
	if in.Title == "" {
		return "", fmt.Errorf("stash: creating gallery: no title")
	}
	return mutateID(ctx, c, "galleryCreate", "GalleryCreateInput", in.fields())
}

// UpdateGallery writes the fields that are set and leaves the rest alone.
func (c *Client) UpdateGallery(ctx context.Context, update GalleryUpdate) error {
	if update.ID == "" {
		return fmt.Errorf("stash: updating gallery: no id")
	}
	_, err := mutateID(ctx, c, "galleryUpdate", "GalleryUpdateInput", update.fields())
	return err
}

// UpdateGalleries applies several updates in one request.
func (c *Client) UpdateGalleries(ctx context.Context, updates ...GalleryUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	inputs := make([]map[string]any, len(updates))
	for i, u := range updates {
		if u.ID == "" {
			return fmt.Errorf("stash: updating galleries: update %d has no id", i)
		}
		inputs[i] = u.fields()
	}
	return mutate(ctx, c, fmt.Sprintf("updating %d galleries", len(updates)),
		`mutation($input: [GalleryUpdateInput!]!) { galleriesUpdate(input: $input) { id } }`, map[string]any{"input": inputs})
}

// ClearGalleryFields empties the named GalleryUpdateInput fields.
func (c *Client) ClearGalleryFields(ctx context.Context, id string, fields ...string) error {
	return c.clearFields(ctx, "galleryUpdate", "GalleryUpdateInput", id, fields,
		set("urls", "scene_ids", "tag_ids", "performer_ids"))
}

// DeleteGalleries removes galleries. A zip gallery's image records always go
// with it, metadata included. With DeleteFile, a zip gallery's zip is deleted,
// and a folder gallery's files no other gallery uses, with the folder once empty.
func (c *Client) DeleteGalleries(ctx context.Context, ids []string, opts DeleteOptions) error {
	if len(ids) == 0 {
		return nil
	}
	input := opts.fields()
	input["ids"] = ids
	return mutate(ctx, c, fmt.Sprintf("deleting %d galleries", len(ids)),
		`mutation($input: GalleryDestroyInput!) { galleryDestroy(input: $input) }`, map[string]any{"input": input})
}

// AddGalleryImages adds images to a gallery.
func (c *Client) AddGalleryImages(ctx context.Context, galleryID string, imageIDs ...string) error {
	return c.galleryImages(ctx, "addGalleryImages", "GalleryAddInput", galleryID, imageIDs)
}

// RemoveGalleryImages takes images out of a gallery; the images remain.
func (c *Client) RemoveGalleryImages(ctx context.Context, galleryID string, imageIDs ...string) error {
	return c.galleryImages(ctx, "removeGalleryImages", "GalleryRemoveInput", galleryID, imageIDs)
}

func (c *Client) galleryImages(ctx context.Context, mutation, inputType, galleryID string, imageIDs []string) error {
	if len(imageIDs) == 0 {
		return nil
	}
	return mutate(ctx, c, mutation+" "+galleryID, `mutation($input: `+inputType+`!) { `+mutation+`(input: $input) }`,
		map[string]any{"input": map[string]any{"gallery_id": galleryID, "image_ids": imageIDs}})
}

// SetGalleryCover makes one of the gallery's images its cover.
func (c *Client) SetGalleryCover(ctx context.Context, galleryID, imageID string) error {
	return mutate(ctx, c, "setting the cover of gallery "+galleryID,
		`mutation($input: GallerySetCoverInput!) { setGalleryCover(input: $input) }`,
		map[string]any{"input": map[string]any{"gallery_id": galleryID, "cover_image_id": imageID}})
}

// ResetGalleryCover goes back to the gallery's default cover.
func (c *Client) ResetGalleryCover(ctx context.Context, galleryID string) error {
	return mutate(ctx, c, "resetting the cover of gallery "+galleryID,
		`mutation($input: GalleryResetCoverInput!) { resetGalleryCover(input: $input) }`,
		map[string]any{"input": map[string]any{"gallery_id": galleryID}})
}

// CreateGalleryChapter starts a chapter at imageIndex (1-based) and returns
// its id.
func (c *Client) CreateGalleryChapter(ctx context.Context, galleryID, title string, imageIndex int) (string, error) {
	return mutateID(ctx, c, "galleryChapterCreate", "GalleryChapterCreateInput",
		map[string]any{"gallery_id": galleryID, "title": title, "image_index": imageIndex})
}

// GalleryChapterUpdate changes a chapter; a nil field is left alone.
type GalleryChapterUpdate struct {
	ID         string
	GalleryID  *string
	Title      *string
	ImageIndex *int
}

// UpdateGalleryChapter writes the fields that are set.
func (c *Client) UpdateGalleryChapter(ctx context.Context, update GalleryChapterUpdate) error {
	if update.ID == "" {
		return fmt.Errorf("stash: updating gallery chapter: no id")
	}
	in := map[string]any{"id": update.ID}
	putStringPtrs(in, map[string]*string{"gallery_id": update.GalleryID, "title": update.Title})
	if update.ImageIndex != nil {
		in["image_index"] = *update.ImageIndex
	}
	_, err := mutateID(ctx, c, "galleryChapterUpdate", "GalleryChapterUpdateInput", in)
	return err
}

// DeleteGalleryChapter removes a chapter.
func (c *Client) DeleteGalleryChapter(ctx context.Context, id string) error {
	return mutate(ctx, c, "deleting gallery chapter "+id, `mutation($id: ID!) { galleryChapterDestroy(id: $id) }`, map[string]any{"id": id})
}

// AddGalleryTags adds tags to galleries, keeping the ones they have.
func (c *Client) AddGalleryTags(ctx context.Context, tagIDs []string, galleryIDs ...string) error {
	return c.bulkEntityList(ctx, galleryBulk, "tag_ids", "ids", "ADD", tagIDs, galleryIDs)
}

// RemoveGalleryTags removes tags from galleries.
func (c *Client) RemoveGalleryTags(ctx context.Context, tagIDs []string, galleryIDs ...string) error {
	return c.bulkEntityList(ctx, galleryBulk, "tag_ids", "ids", "REMOVE", tagIDs, galleryIDs)
}

// AddGalleryPerformers adds performers to galleries, keeping the ones they have.
func (c *Client) AddGalleryPerformers(ctx context.Context, performerIDs []string, galleryIDs ...string) error {
	return c.bulkEntityList(ctx, galleryBulk, "performer_ids", "ids", "ADD", performerIDs, galleryIDs)
}

// RemoveGalleryPerformers removes performers from galleries.
func (c *Client) RemoveGalleryPerformers(ctx context.Context, performerIDs []string, galleryIDs ...string) error {
	return c.bulkEntityList(ctx, galleryBulk, "performer_ids", "ids", "REMOVE", performerIDs, galleryIDs)
}

// AddGalleryScenes links scenes to galleries, keeping the links they have.
func (c *Client) AddGalleryScenes(ctx context.Context, sceneIDs []string, galleryIDs ...string) error {
	return c.bulkEntityList(ctx, galleryBulk, "scene_ids", "ids", "ADD", sceneIDs, galleryIDs)
}

// RemoveGalleryScenes unlinks scenes from galleries.
func (c *Client) RemoveGalleryScenes(ctx context.Context, sceneIDs []string, galleryIDs ...string) error {
	return c.bulkEntityList(ctx, galleryBulk, "scene_ids", "ids", "REMOVE", sceneIDs, galleryIDs)
}

// AddGalleryURLs adds urls to galleries, keeping the ones they have.
func (c *Client) AddGalleryURLs(ctx context.Context, urls []string, galleryIDs ...string) error {
	return c.bulkEntityList(ctx, galleryBulk, "urls", "values", "ADD", urls, galleryIDs)
}

// RemoveGalleryURLs removes urls from galleries.
func (c *Client) RemoveGalleryURLs(ctx context.Context, urls []string, galleryIDs ...string) error {
	return c.bulkEntityList(ctx, galleryBulk, "urls", "values", "REMOVE", urls, galleryIDs)
}

// SetGalleriesOrganized marks galleries organized, or not, in one request.
func (c *Client) SetGalleriesOrganized(ctx context.Context, organized bool, galleryIDs ...string) error {
	if len(galleryIDs) == 0 {
		return nil
	}
	return c.bulkEntity(ctx, galleryBulk, "setting galleries organized", map[string]any{"ids": galleryIDs, "organized": organized})
}
