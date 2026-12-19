package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Folder is a directory Stash has indexed, or a folder inside a zip.
type Folder struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Basename string `json:"basename"`
	// ParentFolder is nil for a library root.
	ParentFolder *Folder `json:"parent_folder"`
	// ParentFolders are every folder above it, in the order Stash gives.
	ParentFolders []Folder `json:"parent_folders"`
	// ZipFile is nil for a folder on disk.
	ZipFile   *File  `json:"zip_file"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// FolderFields is the selection the folder queries use.
const FolderFields = `
	id path basename created_at updated_at
	parent_folder { id path }
	parent_folders { id path }
	zip_file { id path basename }`

// FileFilter selects files for [Client.FindFiles]. An unset field does not
// filter.
type FileFilter struct {
	PathContains     string
	BasenameContains string
	// ParentFolderIDs: directly inside, or anywhere beneath with Recursive.
	ParentFolderIDs []string
	Recursive       bool
	// HasScenes: belongs to a scene (true) or to none (false).
	HasScenes *bool

	// Criteria is merged last: any FileFilterType criterion.
	Criteria map[string]any
}

func (f FileFilter) criteria() map[string]any {
	out := map[string]any{}
	if f.PathContains != "" {
		out["path"] = contains(f.PathContains)
	}
	if f.BasenameContains != "" {
		out["basename"] = contains(f.BasenameContains)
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
	PathContains     string
	BasenameContains string
	// ParentFolderIDs: directly inside, or anywhere beneath with Recursive.
	ParentFolderIDs []string
	Recursive       bool

	// Criteria is merged last: any FolderFilterType criterion.
	Criteria map[string]any
}

func (f FolderFilter) criteria() map[string]any {
	out := map[string]any{}
	if f.PathContains != "" {
		out["path"] = contains(f.PathContains)
	}
	if f.BasenameContains != "" {
		out["basename"] = contains(f.BasenameContains)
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

// FindFiles returns one page of files, sorted by path, and the total: every
// file Stash knows, not only videos.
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

// FindAllFiles pages through every file matching the filter.
func (c *Client) FindAllFiles(ctx context.Context, filter FileFilter, progress Progress) ([]File, error) {
	return paginate(ctx, "files", 100, progress, func(page, perPage int) ([]File, int, error) {
		return c.FindFiles(ctx, filter, page, perPage)
	})
}

// FindFolders returns one page of folders, sorted by path, and the total.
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

// FindAllFolders pages through every folder matching the filter.
func (c *Client) FindAllFolders(ctx context.Context, filter FolderFilter, progress Progress) ([]Folder, error) {
	return paginate(ctx, "folders", 100, progress, func(page, perPage int) ([]Folder, int, error) {
		return c.FindFolders(ctx, filter, page, perPage)
	})
}

func pageFilter(page, perPage int) map[string]any {
	return map[string]any{"page": page, "per_page": perPage, "sort": "path", "direction": "ASC"}
}

// paginate collects every page from fetch, reporting progress. On an error,
// including a cancelled context mid-request, it returns what it collected.
func paginate[T any](ctx context.Context, what string, perPage int, progress Progress, fetch func(page, perPage int) ([]T, int, error)) ([]T, error) {
	var all []T
	var total int
	for page := 1; ; page++ {
		items, count, err := fetch(page, perPage)
		if err != nil {
			return all, fmt.Errorf("stash: paginating %s: %w", what, err)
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

// FindFolder looks up one folder by id.
func (c *Client) FindFolder(ctx context.Context, id string) (folder *Folder, found bool, err error) {
	if id == "" {
		return nil, false, fmt.Errorf("stash: finding folder: no id")
	}
	return c.findFolder(ctx, "id", id)
}

// FindFolderByPath looks up one folder by its path exactly as Stash stored it.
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

// isFolderNotFound recognises the two messages Stash uses for a missing folder.
func isFolderNotFound(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || len(apiErr.Errors) != 1 {
		return false
	}
	msg := apiErr.Errors[0].Message
	return msg == "folder not found" ||
		(strings.HasPrefix(msg, "getting folder by id ") && strings.HasSuffix(msg, ": sql: no rows in result set"))
}

// Directory is one directory on the server's filesystem and the directories
// in it, as the folder picker lists them.
type Directory struct {
	Path        string   `json:"path"`
	Parent      string   `json:"parent"`
	Directories []string `json:"directories"`
}

// ListDirectory lists the directories inside path on the server's
// filesystem (empty: the server's starting point), sorted for locale
// ("en", "pt-BR"…; empty: "en").
func (c *Client) ListDirectory(ctx context.Context, path, locale string) (Directory, error) {
	vars := map[string]any{"path": path}
	if locale != "" {
		vars["locale"] = locale
	}
	return result[Directory](ctx, c, "listing directory "+path,
		`query($path: String, $locale: String) { directory(path: $path, locale: $locale) { path parent directories } }`, vars, "directory")
}

// RevealFileInFileManager opens the server machine's file manager at a file.
// It acts on the server's desktop, so it is only useful when that is the
// machine in front of the user.
func (c *Client) RevealFileInFileManager(ctx context.Context, fileID string) error {
	return mutate(ctx, c, "revealing file "+fileID, `mutation($id: ID!) { revealFileInFileManager(id: $id) }`, map[string]any{"id": fileID})
}

// RevealFolderInFileManager opens the server machine's file manager at a
// folder; see [Client.RevealFileInFileManager].
func (c *Client) RevealFolderInFileManager(ctx context.Context, folderID string) error {
	return mutate(ctx, c, "revealing folder "+folderID, `mutation($id: ID!) { revealFolderInFileManager(id: $id) }`, map[string]any{"id": folderID})
}
