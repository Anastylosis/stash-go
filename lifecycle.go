package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// MergeOptions says what a merge carries across besides the files. Both default
// to false, as in Stash, which discards the sources' watch history.
type MergeOptions struct {
	PlayHistory bool
	OHistory    bool
}

// MergeScenes folds the sources into the destination, moving their files, and
// deletes them; values is applied to the destination. Not reversible.
func (c *Client) MergeScenes(ctx context.Context, destinationID string, sourceIDs []string, values *SceneUpdate, opts MergeOptions) error {
	if destinationID == "" {
		return fmt.Errorf("stash: merging scenes: no destination")
	}
	if len(sourceIDs) == 0 {
		return fmt.Errorf("stash: merging scenes: no sources")
	}
	for _, id := range sourceIDs {
		if id == destinationID {
			// Stash would fold the destination into itself and delete it.
			return fmt.Errorf("stash: merging scenes: %s is both source and destination", id)
		}
	}
	input := map[string]any{"source": sourceIDs, "destination": destinationID}
	if opts.PlayHistory {
		input["play_history"] = true
	}
	if opts.OHistory {
		input["o_history"] = true
	}
	if values != nil {
		v := *values
		v.ID = destinationID
		fields, err := v.fields()
		if err != nil {
			return fmt.Errorf("stash: merging scenes: %w", err)
		}
		input["values"] = fields
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: SceneMergeInput!) { sceneMerge(input: $input) { id } }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return fmt.Errorf("stash: merging %d scenes into %s: %w", len(sourceIDs), destinationID, err)
	}
	return nil
}

// DeleteOptions says how far a scene deletion reaches. The zero value removes
// only the scene record.
type DeleteOptions struct {
	// DeleteFile removes the video from disk, permanently.
	DeleteFile bool
	// DeleteGenerated removes the sprites, previews and covers made for it.
	DeleteGenerated bool
	// DestroyFileEntry forgets the file record too, so a rescan re-adds the file.
	DestroyFileEntry bool
}

func (o DeleteOptions) fields() map[string]any {
	return map[string]any{
		"delete_file":        o.DeleteFile,
		"delete_generated":   o.DeleteGenerated,
		"destroy_file_entry": o.DestroyFileEntry,
	}
}

// DeleteScene removes one scene.
func (c *Client) DeleteScene(ctx context.Context, id string, opts DeleteOptions) error {
	if id == "" {
		return fmt.Errorf("stash: deleting scene: no id")
	}
	input := opts.fields()
	input["id"] = id
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: SceneDestroyInput!) { sceneDestroy(input: $input) }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return fmt.Errorf("stash: deleting scene %s: %w", id, err)
	}
	return nil
}

// DeleteScenes removes several scenes in one request.
func (c *Client) DeleteScenes(ctx context.Context, ids []string, opts DeleteOptions) error {
	if len(ids) == 0 {
		return nil
	}
	for _, id := range ids {
		if id == "" {
			return fmt.Errorf("stash: deleting scenes: an id is empty")
		}
	}
	input := opts.fields()
	input["ids"] = ids
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: ScenesDestroyInput!) { scenesDestroy(input: $input) }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return fmt.Errorf("stash: deleting %d scenes: %w", len(ids), err)
	}
	return nil
}

// SetPrimaryFile chooses which of a scene's files it streams and reports as its
// own. The file must already belong to the scene.
func (c *Client) SetPrimaryFile(ctx context.Context, sceneID, fileID string) error {
	if sceneID == "" || fileID == "" {
		return fmt.Errorf("stash: setting the primary file: a scene id and a file id are both required")
	}
	if err := c.UpdateScene(ctx, SceneUpdate{ID: sceneID, PrimaryFileID: &fileID}); err != nil {
		return fmt.Errorf("stash: making file %s primary on scene %s: %w", fileID, sceneID, err)
	}
	return nil
}

// AssignFile moves an existing file to a scene.
func (c *Client) AssignFile(ctx context.Context, sceneID, fileID string) error {
	if sceneID == "" || fileID == "" {
		return fmt.Errorf("stash: assigning a file: a scene id and a file id are both required")
	}
	_, err := c.do(ctx, graphqlRequest{
		Query: `mutation($input: AssignSceneFileInput!) { sceneAssignFile(input: $input) }`,
		Variables: map[string]any{"input": map[string]any{
			"scene_id": sceneID, "file_id": fileID,
		}},
	})
	if err != nil {
		return fmt.Errorf("stash: assigning file %s to scene %s: %w", fileID, sceneID, err)
	}
	return nil
}

// MoveTarget is where [Client.MoveFiles] puts files: a folder by id or a path,
// and optionally a new name for a single file.
type MoveTarget struct {
	FolderID string
	Folder   string
	Basename string
}

// MoveFiles moves files on disk, inside a library path, and updates Stash.
func (c *Client) MoveFiles(ctx context.Context, fileIDs []string, to MoveTarget) error {
	if len(fileIDs) == 0 {
		return nil
	}
	if to.FolderID == "" && to.Folder == "" && to.Basename == "" {
		return fmt.Errorf("stash: moving files: no destination given")
	}
	if to.Basename != "" && len(fileIDs) > 1 {
		return fmt.Errorf("stash: moving files: a basename renames one file, and %d were given", len(fileIDs))
	}
	if to.FolderID == "" && to.Folder == "" {
		// A rename in place: Stash wants a destination even then.
		folder, err := c.fileFolderID(ctx, fileIDs[0])
		if err != nil {
			return fmt.Errorf("stash: renaming file %s: %w", fileIDs[0], err)
		}
		to.FolderID = folder
	}
	input := map[string]any{"ids": fileIDs}
	for key, v := range map[string]string{
		"destination_folder_id": to.FolderID,
		"destination_folder":    to.Folder,
		"destination_basename":  to.Basename,
	} {
		if v != "" {
			input[key] = v
		}
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($input: MoveFilesInput!) { moveFiles(input: $input) }`,
		Variables: map[string]any{"input": input},
	})
	if err != nil {
		return fmt.Errorf("stash: moving %d file(s): %w", len(fileIDs), err)
	}
	return nil
}

// DeleteFiles deletes the files from disk and removes their records.
func (c *Client) DeleteFiles(ctx context.Context, fileIDs ...string) error {
	if len(fileIDs) == 0 {
		return nil
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($ids: [ID!]!) { deleteFiles(ids: $ids) }`,
		Variables: map[string]any{"ids": fileIDs},
	})
	if err != nil {
		return fmt.Errorf("stash: deleting %d file(s): %w", len(fileIDs), err)
	}
	return nil
}

// DestroyFiles removes the files' records and leaves them on disk; the next
// scan re-adds them.
func (c *Client) DestroyFiles(ctx context.Context, fileIDs ...string) error {
	if len(fileIDs) == 0 {
		return nil
	}
	_, err := c.do(ctx, graphqlRequest{
		Query:     `mutation($ids: [ID!]!) { destroyFiles(ids: $ids) }`,
		Variables: map[string]any{"ids": fileIDs},
	})
	if err != nil {
		return fmt.Errorf("stash: destroying %d file(s): %w", len(fileIDs), err)
	}
	return nil
}

// FindSceneByHash finds the scene holding a file with this fingerprint
// ("oshash", "md5" or "checksum").
func (c *Client) FindSceneByHash(ctx context.Context, algorithm, hash string) (scene *Scene, found bool, err error) {
	if algorithm == "" || hash == "" {
		return nil, false, fmt.Errorf("stash: finding scene by hash: an algorithm and a hash are both required")
	}
	field := map[string]string{"oshash": "oshash", "checksum": "checksum", "md5": "checksum"}[algorithm]
	if field == "" {
		return nil, false, fmt.Errorf("stash: finding scene by hash: %q is not oshash or checksum", algorithm)
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($input: SceneHashInput!) { findSceneByHash(input: $input) {` + SceneFields + `} }`,
		Variables: map[string]any{"input": map[string]any{
			field: hash,
		}},
	})
	if err != nil {
		return nil, false, fmt.Errorf("stash: finding scene by %s %s: %w", algorithm, hash, err)
	}
	var result struct {
		FindSceneByHash *Scene `json:"findSceneByHash"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, false, fmt.Errorf("stash: decoding scene: %w", err)
	}
	if result.FindSceneByHash == nil {
		return nil, false, nil
	}
	return result.FindSceneByHash, true, nil
}

// FindScenesByPathRegex finds scenes whose path matches a Go regular
// expression, evaluated by the server.
func (c *Client) FindScenesByPathRegex(ctx context.Context, pattern string, page, perPage int) ([]Scene, int, error) {
	if pattern == "" {
		return nil, 0, fmt.Errorf("stash: finding scenes by path: no pattern")
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($filter: FindFilterType) { findScenesByPathRegex(filter: $filter) { count scenes {` + SceneFields + `} } }`,
		Variables: map[string]any{"filter": map[string]any{
			"q": pattern, "page": page, "per_page": perPage,
			"sort": "path", "direction": "ASC",
		}},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("stash: finding scenes matching %q (page %d): %w", pattern, page, err)
	}
	var result struct {
		Found struct {
			Count  int     `json:"count"`
			Scenes []Scene `json:"scenes"`
		} `json:"findScenesByPathRegex"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, 0, fmt.Errorf("stash: decoding scenes: %w", err)
	}
	return result.Found.Scenes, result.Found.Count, nil
}

// FileFields is the selection set [File] decodes from.
const FileFields = `
  id
  basename
  path
  size
  mod_time
  fingerprints { type value }
  ... on VideoFile {
    format
    width
    height
    duration
    video_codec
    audio_codec
    frame_rate
    bit_rate
  }`

// FindFileByPath looks up one file by its path exactly as Stash stored it.
func (c *Client) FindFileByPath(ctx context.Context, path string) (file *File, found bool, err error) {
	if path == "" {
		return nil, false, fmt.Errorf("stash: finding file: no path")
	}
	return c.findFile(ctx, "path", path)
}

// FindFile looks up one file by id.
func (c *Client) FindFile(ctx context.Context, id string) (file *File, found bool, err error) {
	if id == "" {
		return nil, false, fmt.Errorf("stash: finding file: no id")
	}
	return c.findFile(ctx, "id", id)
}

func (c *Client) findFile(ctx context.Context, by, value string) (*File, bool, error) {
	argType := "ID"
	if by == "path" {
		argType = "String"
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `query($v: ` + argType + `) { findFile(` + by + `: $v) {` + FileFields + `} }`,
		Variables: map[string]any{
			"v": value,
		},
	})
	if err != nil {
		if isFileNotFound(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("stash: finding file by %s %s: %w", by, value, err)
	}
	var result struct {
		FindFile *File `json:"findFile"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, false, fmt.Errorf("stash: decoding file: %w", err)
	}
	if result.FindFile == nil {
		return nil, false, nil
	}
	return result.FindFile, true, nil
}

// isFileNotFound recognises the two messages Stash uses for a missing file;
// see docs/usage.md#files-directly.
func isFileNotFound(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || len(apiErr.Errors) != 1 {
		return false
	}
	msg := apiErr.Errors[0].Message
	return msg == "file not found" ||
		(strings.HasPrefix(msg, "getting file by id ") && strings.HasSuffix(msg, ": sql: no rows in result set"))
}

// SetFingerprints sets the given fingerprint types on a file, leaving its
// other types alone. md5 and oshash are Stash's own and cannot be set.
func (c *Client) SetFingerprints(ctx context.Context, fileID string, fingerprints []Fingerprint) error {
	list := make([]map[string]any, 0, len(fingerprints))
	for _, fp := range fingerprints {
		list = append(list, map[string]any{"type": fp.Type, "value": fp.Value})
	}
	return c.fileFingerprints(ctx, "setting fingerprints", fileID, list)
}

// ClearFingerprints removes the given fingerprint types from a file.
func (c *Client) ClearFingerprints(ctx context.Context, fileID string, types ...string) error {
	list := make([]map[string]any, 0, len(types))
	for _, t := range types {
		list = append(list, map[string]any{"type": t, "value": nil})
	}
	return c.fileFingerprints(ctx, "clearing fingerprints", fileID, list)
}

func (c *Client) fileFingerprints(ctx context.Context, what, fileID string, list []map[string]any) error {
	if fileID == "" {
		return fmt.Errorf("stash: %s: no file id", what)
	}
	if len(list) == 0 {
		return nil
	}
	for _, fp := range list {
		if t := fp["type"]; t == "md5" || t == "oshash" {
			return fmt.Errorf("stash: %s: %s is computed by Stash and cannot be changed", what, t)
		}
	}
	return mutate(ctx, c, what+" on file "+fileID,
		`mutation($input: FileSetFingerprintsInput!) { fileSetFingerprints(input: $input) }`,
		map[string]any{"input": map[string]any{"id": fileID, "fingerprints": list}})
}

// fileFolderID returns the id of the folder a file is in.
func (c *Client) fileFolderID(ctx context.Context, fileID string) (string, error) {
	r, err := result[struct {
		ParentFolder struct {
			ID string `json:"id"`
		} `json:"parent_folder"`
	}](ctx, c, "finding the folder of file "+fileID,
		`query($id: ID) { findFile(id: $id) { parent_folder { id } } }`, map[string]any{"id": fileID}, "findFile")
	if err != nil {
		return "", err
	}
	if r.ParentFolder.ID == "" {
		return "", fmt.Errorf("stash: file %s has no folder", fileID)
	}
	return r.ParentFolder.ID, nil
}
