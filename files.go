package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Folder is a directory Stash has indexed, or a folder inside a zip it has.
//
// ModTime is not carried: Stash declares a folder's mod_time non-null but
// stores none for the folders inside a zip, so selecting it fails the whole
// query on any library with a zipped gallery in it.
type Folder struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Basename string `json:"basename"`
	// ParentFolder is one level up, with only its ID and Path; it is nil
	// for a library root.
	ParentFolder *Folder `json:"parent_folder"`
	// ZipFile is the archive a folder inside a zip lives in, with only its
	// ID, Path and Basename, and is nil for a folder on disk.
	ZipFile   *File  `json:"zip_file"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// FolderFields is the selection the folder queries use, exported for the same
// reason [SceneFields] is.
const FolderFields = `
	id path basename created_at updated_at
	parent_folder { id path }
	zip_file { id path basename }`

// FileFilter selects files for [Client.FindFiles]. An unset field does not
// filter.
type FileFilter struct {
	// PathContains matches the full path anywhere, BasenameContains only the
	// file name.
	PathContains     string
	BasenameContains string
	// ParentFolderIDs selects files directly inside any of these folders,
	// or anywhere beneath them when Recursive is set.
	ParentFolderIDs []string
	Recursive       bool
	// HasScenes selects files that belong to a scene (true) or to none
	// (false) — the second is how files a scan found but nothing uses are
	// listed.
	HasScenes *bool

	// Criteria is merged into the criteria last, overriding a typed field on
	// the same key: any criterion of Stash's FileFilterType, in its own notation.
	Criteria map[string]any
}

func (f FileFilter) criteria() map[string]any {
	out := map[string]any{}
	if f.PathContains != "" {
		out["path"] = map[string]any{"value": f.PathContains, "modifier": "INCLUDES"}
	}
	if f.BasenameContains != "" {
		out["basename"] = map[string]any{"value": f.BasenameContains, "modifier": "INCLUDES"}
	}
	if len(f.ParentFolderIDs) > 0 {
		out["parent_folder"] = parentFolderCriterion(f.ParentFolderIDs, f.Recursive)
	}
	if f.HasScenes != nil {
		modifier := "EQUALS"
		if *f.HasScenes {
			modifier = "GREATER_THAN"
		}
		out["scene_count"] = map[string]any{"value": 0, "modifier": modifier}
	}
	mergeCriteria(out, f.Criteria)
	return out
}

// FolderFilter selects folders for [Client.FindFolders]. An unset field does
// not filter.
type FolderFilter struct {
	// PathContains matches the full path anywhere, BasenameContains only the
	// folder's own name.
	PathContains     string
	BasenameContains string
	// ParentFolderIDs selects folders directly inside any of these, or
	// anywhere beneath them when Recursive is set.
	ParentFolderIDs []string
	Recursive       bool

	// Criteria is merged into the criteria last, overriding a typed field on
	// the same key: any criterion of Stash's FolderFilterType, in its own notation.
	Criteria map[string]any
}

func (f FolderFilter) criteria() map[string]any {
	out := map[string]any{}
	if f.PathContains != "" {
		out["path"] = map[string]any{"value": f.PathContains, "modifier": "INCLUDES"}
	}
	if f.BasenameContains != "" {
		out["basename"] = map[string]any{"value": f.BasenameContains, "modifier": "INCLUDES"}
	}
	if len(f.ParentFolderIDs) > 0 {
		out["parent_folder"] = parentFolderCriterion(f.ParentFolderIDs, f.Recursive)
	}
	mergeCriteria(out, f.Criteria)
	return out
}

func parentFolderCriterion(ids []string, recursive bool) map[string]any {
	depth := 0
	if recursive {
		depth = -1
	}
	return map[string]any{"value": ids, "modifier": "INCLUDES", "depth": depth}
}

// FindFiles returns one page of files plus the total count matching the
// filter. Pages are 1-based and sorted by path, so paging is stable.
//
// This is every file Stash knows of — videos, images and zips — not only the
// ones a scene uses. The fields of [File] that only a video has (dimensions,
// codecs, duration) are zero on any other kind.
func (c *Client) FindFiles(ctx context.Context, filter FileFilter, page, perPage int) ([]File, int, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($filter: FindFilterType, $file_filter: FileFilterType) {
			findFiles(filter: $filter, file_filter: $file_filter) {
				count files {` + FileFields + `} } }`,
		Variables: map[string]any{
			"filter":      pageFilter(page, perPage),
			"file_filter": filter.criteria(),
		},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("stash: finding files (page %d): %w", page, err)
	}
	var result struct {
		FindFiles struct {
			Count int    `json:"count"`
			Files []File `json:"files"`
		} `json:"findFiles"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding files: %w", err)
	}
	return result.FindFiles.Files, result.FindFiles.Count, nil
}

// FindAllFiles pages through every file matching the filter, a hundred to a
// request. Like [Client.FindAllScenes], on a large library it is hundreds of
// requests: pass a non-nil progress to report it, and a cancellable context —
// cancellation returns what was collected so far alongside ctx.Err().
func (c *Client) FindAllFiles(ctx context.Context, filter FileFilter, progress Progress) ([]File, error) {
	return paginate(ctx, "files", 100, progress, func(page, perPage int) ([]File, int, error) {
		return c.FindFiles(ctx, filter, page, perPage)
	})
}

// FindFolders returns one page of folders plus the total count matching the
// filter. Pages are 1-based and sorted by path, so paging is stable.
func (c *Client) FindFolders(ctx context.Context, filter FolderFilter, page, perPage int) ([]Folder, int, error) {
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($filter: FindFilterType, $folder_filter: FolderFilterType) {
			findFolders(filter: $filter, folder_filter: $folder_filter) {
				count folders {` + FolderFields + `} } }`,
		Variables: map[string]any{
			"filter":        pageFilter(page, perPage),
			"folder_filter": filter.criteria(),
		},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("stash: finding folders (page %d): %w", page, err)
	}
	var result struct {
		FindFolders struct {
			Count   int      `json:"count"`
			Folders []Folder `json:"folders"`
		} `json:"findFolders"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding folders: %w", err)
	}
	return result.FindFolders.Folders, result.FindFolders.Count, nil
}

// FindAllFolders pages through every folder matching the filter, with the
// progress and cancellation behaviour of [Client.FindAllFiles].
func (c *Client) FindAllFolders(ctx context.Context, filter FolderFilter, progress Progress) ([]Folder, error) {
	return paginate(ctx, "folders", 100, progress, func(page, perPage int) ([]Folder, int, error) {
		return c.FindFolders(ctx, filter, page, perPage)
	})
}

func pageFilter(page, perPage int) map[string]any {
	return map[string]any{"page": page, "per_page": perPage, "sort": "path", "direction": "ASC"}
}

// paginate is the loop [Client.FindAllScenesSelecting] runs, for a finder
// that returns a page and the total.
func paginate[T any](ctx context.Context, what string, perPage int, progress Progress, fetch func(page, perPage int) ([]T, int, error)) ([]T, error) {
	var all []T
	var total int
	for page := 1; ; page++ {
		items, count, err := fetch(page, perPage)
		if err != nil {
			return nil, fmt.Errorf("stash: paginating %s: %w", what, err)
		}
		if page == 1 {
			total = count
		}
		all = append(all, items...)
		if progress != nil {
			progress(len(all), total)
		}
		if len(items) < perPage {
			return all, nil
		}
		if err := ctx.Err(); err != nil {
			return all, err
		}
	}
}

// FindFolder looks up one folder by id. found is false when there is no such
// folder, which is not an error.
func (c *Client) FindFolder(ctx context.Context, id string) (folder *Folder, found bool, err error) {
	if id == "" {
		return nil, false, fmt.Errorf("stash: finding folder: no id")
	}
	return c.findFolder(ctx, "id", id)
}

// FindFolderByPath looks up one folder by its path on disk, exactly as Stash
// stored it, separators included. found is false when no such folder is
// known, which is not an error.
func (c *Client) FindFolderByPath(ctx context.Context, path string) (folder *Folder, found bool, err error) {
	if path == "" {
		return nil, false, fmt.Errorf("stash: finding folder: no path")
	}
	return c.findFolder(ctx, "path", path)
}

func (c *Client) findFolder(ctx context.Context, by, value string) (*Folder, bool, error) {
	argType := "ID"
	if by == "path" {
		argType = "String"
	}
	data, err := c.do(ctx, graphqlRequest{
		Query:     `query($v: ` + argType + `) { findFolder(` + by + `: $v) {` + FolderFields + `} }`,
		Variables: map[string]any{"v": value},
	})
	if err != nil {
		if isFolderNotFound(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("stash: finding folder by %s %s: %w", by, value, err)
	}
	var result struct {
		FindFolder *Folder `json:"findFolder"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, false, fmt.Errorf("stash: decoding folder: %w", err)
	}
	if result.FindFolder == nil {
		return nil, false, nil
	}
	return result.FindFolder, true, nil
}

// isFolderNotFound reports the errors findFolder raises for a folder that
// simply is not there, for the reason [isFileNotFound] gives: the field is
// non-null, so absence is an error. A lookup by path says "folder not found";
// one by id leaks the database's "no rows" instead. Both are matched whole,
// and anything else stays an error.
func isFolderNotFound(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || len(apiErr.Errors) != 1 {
		return false
	}
	msg := apiErr.Errors[0].Message
	return msg == "folder not found" ||
		(strings.HasPrefix(msg, "getting folder by id ") && strings.HasSuffix(msg, ": sql: no rows in result set"))
}
