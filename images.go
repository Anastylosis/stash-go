package stash

import (
	"context"
	"fmt"
)

// Image is an image Stash has indexed.
type Image struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Code         string   `json:"code"`
	Rating100    *int     `json:"rating100"`
	URLs         []string `json:"urls"`
	Date         string   `json:"date"`
	Details      string   `json:"details"`
	Photographer string   `json:"photographer"`
	OCounter     *int     `json:"o_counter"`
	Organized    bool     `json:"organized"`
	// Files are the image files behind it, or a video file for an animated
	// image; Duration is zero on an image file.
	Files []File `json:"visual_files"`
	// Paths are URLs for [Client.Fetch].
	Paths        ImagePaths     `json:"paths"`
	Galleries    []Gallery      `json:"galleries"`
	Studio       *Studio        `json:"studio"`
	Tags         []Tag          `json:"tags"`
	Performers   []Performer    `json:"performers"`
	CreatedAt    string         `json:"created_at"`
	UpdatedAt    string         `json:"updated_at"`
	CustomFields map[string]any `json:"custom_fields"`
}

// ImagePaths are an image's URLs.
type ImagePaths struct {
	Thumbnail string `json:"thumbnail"`
	Preview   string `json:"preview"`
	Image     string `json:"image"`
}

// ImageFields is the selection the image queries use.
const ImageFields = `
	id title code rating100 urls date details photographer o_counter organized
	visual_files {
		... on BaseFile { id path basename size mod_time fingerprints { type value } }
		... on ImageFile { format width height }
		... on VideoFile { format width height duration video_codec audio_codec frame_rate bit_rate }
	}
	paths { thumbnail preview image }
	galleries { id title }
	studio { id name }
	tags { id name }
	performers { id name gender }
	created_at updated_at custom_fields`

// ImageUpdate changes an image: a nil field is left alone, a set one is
// written, and a non-nil empty list empties that list.
type ImageUpdate struct {
	ID string

	Title        *string
	Code         *string
	Rating100    *int
	Organized    *bool
	Date         *string
	Details      *string
	Photographer *string
	StudioID     *string
	// PrimaryFileID must already be one of the image's files.
	PrimaryFileID *string

	URLs         []string
	PerformerIDs []string
	TagIDs       []string
	GalleryIDs   []string
	CustomFields *CustomFieldsUpdate
}

func (u ImageUpdate) fields() map[string]any {
	in := map[string]any{"id": u.ID}
	putStringPtrs(in, map[string]*string{"title": u.Title, "code": u.Code, "date": u.Date, "details": u.Details,
		"photographer": u.Photographer, "studio_id": u.StudioID, "primary_file_id": u.PrimaryFileID})
	putListPtrs(in, map[string][]string{"urls": u.URLs, "performer_ids": u.PerformerIDs, "tag_ids": u.TagIDs, "gallery_ids": u.GalleryIDs})
	putBools(in, map[string]*bool{"organized": u.Organized})
	if u.Rating100 != nil {
		in["rating100"] = *u.Rating100
	}
	if u.CustomFields != nil {
		in["custom_fields"] = *u.CustomFields
	}
	return in
}

// ImageFilter narrows the image queries. An unset field does not filter.
type ImageFilter struct {
	PathContains string
	// GalleryIDs: images in any of these galleries.
	GalleryIDs []string
	Organized  *bool
	// Criteria is merged last: any ImageFilterType criterion.
	Criteria map[string]any
}

func (f ImageFilter) criteria() map[string]any {
	out := map[string]any{}
	if f.PathContains != "" {
		out["path"] = contains(f.PathContains)
	}
	if len(f.GalleryIDs) > 0 {
		out["galleries"] = map[string]any{"value": f.GalleryIDs, "modifier": "INCLUDES"}
	}
	if f.Organized != nil {
		out["organized"] = *f.Organized
	}
	mergeCriteria(out, f.Criteria)
	return out
}

var imagePage = page{"findImages", "images", "image_filter", "ImageFilterType", "path"}

// FindImage returns one image by id.
func (c *Client) FindImage(ctx context.Context, id string) (*Image, bool, error) {
	return findByID[Image](ctx, c, "findImage", ImageFields, id)
}

// FindImageByChecksum returns the image whose file has this MD5 checksum.
func (c *Client) FindImageByChecksum(ctx context.Context, checksum string) (*Image, bool, error) {
	v, err := result[*Image](ctx, c, "finding image by checksum "+checksum,
		`query($c: String) { findImage(checksum: $c) {`+ImageFields+`} }`, map[string]any{"c": checksum}, "findImage")
	if err != nil || v == nil {
		return nil, false, err
	}
	return v, true, nil
}

// FindImages returns one page of images, sorted by path, and the total.
func (c *Client) FindImages(ctx context.Context, filter ImageFilter, page, perPage int) ([]Image, int, error) {
	return findPage[Image](ctx, c, imagePage, ImageFields, filter.criteria(), page, perPage)
}

// FindAllImages pages through every image matching the filter.
func (c *Client) FindAllImages(ctx context.Context, filter ImageFilter, progress Progress) ([]Image, error) {
	return paginate(ctx, "images", 100, progress, func(page, perPage int) ([]Image, int, error) {
		return c.FindImages(ctx, filter, page, perPage)
	})
}

// ImageTotals is what Stash counts over the images a filter selects.
type ImageTotals struct {
	Count int `json:"count"`
	// Megapixels and Filesize (bytes) are sums over the images.
	Megapixels float64 `json:"megapixels"`
	Filesize   float64 `json:"filesize"`
}

// ImagesTotals counts the images matching the filter, and sums their
// megapixels and file sizes, without fetching them.
func (c *Client) ImagesTotals(ctx context.Context, filter ImageFilter) (ImageTotals, error) {
	return result[ImageTotals](ctx, c, "counting images",
		`query($f: ImageFilterType) { findImages(image_filter: $f, filter: {per_page: 0}) { count megapixels filesize } }`,
		map[string]any{"f": filter.criteria()}, "findImages")
}

// UpdateImage writes the fields that are set and leaves the rest alone.
func (c *Client) UpdateImage(ctx context.Context, update ImageUpdate) error {
	if update.ID == "" {
		return fmt.Errorf("stash: updating image: no id")
	}
	_, err := mutateID(ctx, c, "imageUpdate", "ImageUpdateInput", update.fields())
	return err
}

// UpdateImages applies several updates in one request.
func (c *Client) UpdateImages(ctx context.Context, updates ...ImageUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	inputs := make([]map[string]any, len(updates))
	for i, u := range updates {
		if u.ID == "" {
			return fmt.Errorf("stash: updating images: update %d has no id", i)
		}
		inputs[i] = u.fields()
	}
	return mutate(ctx, c, fmt.Sprintf("updating %d images", len(updates)),
		`mutation($input: [ImageUpdateInput!]!) { imagesUpdate(input: $input) { id } }`, map[string]any{"input": inputs})
}

// ClearImageFields empties the named ImageUpdateInput fields.
func (c *Client) ClearImageFields(ctx context.Context, id string, fields ...string) error {
	return c.clearFields(ctx, "imageUpdate", "ImageUpdateInput", id, fields,
		set("urls", "performer_ids", "tag_ids", "gallery_ids"))
}

// DeleteImage removes an image; opts says whether its file goes too.
func (c *Client) DeleteImage(ctx context.Context, id string, opts DeleteOptions) error {
	input := opts.fields()
	input["id"] = id
	return mutate(ctx, c, "deleting image "+id, `mutation($input: ImageDestroyInput!) { imageDestroy(input: $input) }`,
		map[string]any{"input": input})
}

// DeleteImages removes several images in one request.
func (c *Client) DeleteImages(ctx context.Context, ids []string, opts DeleteOptions) error {
	if len(ids) == 0 {
		return nil
	}
	input := opts.fields()
	input["ids"] = ids
	return mutate(ctx, c, fmt.Sprintf("deleting %d images", len(ids)),
		`mutation($input: ImagesDestroyInput!) { imagesDestroy(input: $input) }`, map[string]any{"input": input})
}

// IncrementImageO adds one to an image's o-counter and returns the new value.
func (c *Client) IncrementImageO(ctx context.Context, id string) (int, error) {
	return c.imageO(ctx, "imageIncrementO", id)
}

// DecrementImageO takes one from an image's o-counter and returns the new value.
func (c *Client) DecrementImageO(ctx context.Context, id string) (int, error) {
	return c.imageO(ctx, "imageDecrementO", id)
}

// ResetImageO sets an image's o-counter to zero.
func (c *Client) ResetImageO(ctx context.Context, id string) (int, error) {
	return c.imageO(ctx, "imageResetO", id)
}

func (c *Client) imageO(ctx context.Context, mutation, id string) (int, error) {
	return result[int](ctx, c, mutation+" "+id, `mutation($id: ID!) { `+mutation+`(id: $id) }`, map[string]any{"id": id}, mutation)
}

// AddImageTags adds tags to images, keeping the ones they have.
func (c *Client) AddImageTags(ctx context.Context, tagIDs []string, imageIDs ...string) error {
	return c.bulkEntityList(ctx, imageBulk, "tag_ids", "ids", "ADD", tagIDs, imageIDs)
}

// RemoveImageTags removes tags from images.
func (c *Client) RemoveImageTags(ctx context.Context, tagIDs []string, imageIDs ...string) error {
	return c.bulkEntityList(ctx, imageBulk, "tag_ids", "ids", "REMOVE", tagIDs, imageIDs)
}

// AddImagePerformers adds performers to images, keeping the ones they have.
func (c *Client) AddImagePerformers(ctx context.Context, performerIDs []string, imageIDs ...string) error {
	return c.bulkEntityList(ctx, imageBulk, "performer_ids", "ids", "ADD", performerIDs, imageIDs)
}

// RemoveImagePerformers removes performers from images.
func (c *Client) RemoveImagePerformers(ctx context.Context, performerIDs []string, imageIDs ...string) error {
	return c.bulkEntityList(ctx, imageBulk, "performer_ids", "ids", "REMOVE", performerIDs, imageIDs)
}

// AddImagesToGalleries puts images in galleries, keeping the ones they are in.
func (c *Client) AddImagesToGalleries(ctx context.Context, galleryIDs []string, imageIDs ...string) error {
	return c.bulkEntityList(ctx, imageBulk, "gallery_ids", "ids", "ADD", galleryIDs, imageIDs)
}

// RemoveImagesFromGalleries takes images out of galleries.
func (c *Client) RemoveImagesFromGalleries(ctx context.Context, galleryIDs []string, imageIDs ...string) error {
	return c.bulkEntityList(ctx, imageBulk, "gallery_ids", "ids", "REMOVE", galleryIDs, imageIDs)
}

// AddImageURLs adds urls to images, keeping the ones they have.
func (c *Client) AddImageURLs(ctx context.Context, urls []string, imageIDs ...string) error {
	return c.bulkEntityList(ctx, imageBulk, "urls", "values", "ADD", urls, imageIDs)
}

// RemoveImageURLs removes urls from images.
func (c *Client) RemoveImageURLs(ctx context.Context, urls []string, imageIDs ...string) error {
	return c.bulkEntityList(ctx, imageBulk, "urls", "values", "REMOVE", urls, imageIDs)
}

// SetImagesOrganized marks images organized, or not, in one request.
func (c *Client) SetImagesOrganized(ctx context.Context, organized bool, imageIDs ...string) error {
	if len(imageIDs) == 0 {
		return nil
	}
	return c.bulkEntity(ctx, imageBulk, "setting images organized", map[string]any{"ids": imageIDs, "organized": organized})
}
