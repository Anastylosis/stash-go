package stash

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
)

// MetadataExport writes the whole library as JSON into the server's metadata
// directory and returns the job id.
func (c *Client) MetadataExport(ctx context.Context) (jobID string, err error) {
	return result[string](ctx, c, "starting a full export", `mutation { metadataExport }`, nil, "metadataExport")
}

// MetadataImport WIPES THE DATABASE and rebuilds it from the JSON in the
// server's metadata directory, returning the job id. See docs/usage.md#import-and-export.
func (c *Client) MetadataImport(ctx context.Context) (jobID string, err error) {
	return result[string](ctx, c, "starting a full import", `mutation { metadataImport }`, nil, "metadataImport")
}

// ExportSet picks objects of one kind for [ExportSelection]: all of them, or
// those with these ids. The zero value picks none.
type ExportSet struct {
	All bool
	IDs []string
}

func (s ExportSet) fields() map[string]any {
	if s.All {
		return map[string]any{"all": true}
	}
	if len(s.IDs) > 0 {
		return map[string]any{"ids": s.IDs}
	}
	return nil
}

// ExportSelection is what [Client.DownloadExport] packs.
type ExportSelection struct {
	Scenes, Images, Galleries, Performers, Studios, Tags, Groups ExportSet
	// IncludeDependencies adds what the chosen objects refer to (a scene's
	// performers, studio, tags…).
	IncludeDependencies bool
}

func (s ExportSelection) fields() map[string]any {
	in := map[string]any{"includeDependencies": s.IncludeDependencies}
	for k, v := range map[string]ExportSet{"scenes": s.Scenes, "images": s.Images, "galleries": s.Galleries,
		"performers": s.Performers, "studios": s.Studios, "tags": s.Tags, "groups": s.Groups} {
		if f := v.fields(); f != nil {
			in[k] = f
		}
	}
	return in
}

// DownloadExport has the server pack the selected objects as a zip of JSON
// and streams it to w, returning the zip's name and the bytes written.
func (c *Client) DownloadExport(ctx context.Context, sel ExportSelection, w io.Writer) (name string, written int64, err error) {
	raw, err := result[*string](ctx, c, "exporting objects",
		`mutation($input: ExportObjectsInput!) { exportObjects(input: $input) }`, map[string]any{"input": sel.fields()}, "exportObjects")
	if err != nil {
		return "", 0, err
	}
	if raw == nil || *raw == "" {
		return "", 0, fmt.Errorf("stash: exporting objects: the server returned no download")
	}
	return c.downloadServerFile(ctx, *raw, w, "export")
}

// ImportDuplicates says what an import does with an object that exists.
type ImportDuplicates string

// ImportDuplicates values.
const (
	ImportDuplicatesIgnore    ImportDuplicates = "IGNORE"
	ImportDuplicatesOverwrite ImportDuplicates = "OVERWRITE"
	ImportDuplicatesFail      ImportDuplicates = "FAIL"
)

// ImportMissingRefs says what an import does with a reference to an object
// that exists neither in the file nor the library.
type ImportMissingRefs string

// ImportMissingRefs values.
const (
	ImportMissingRefsIgnore ImportMissingRefs = "IGNORE"
	ImportMissingRefsFail   ImportMissingRefs = "FAIL"
	ImportMissingRefsCreate ImportMissingRefs = "CREATE"
)

// ImportObjects uploads an export zip (as [Client.DownloadExport] writes) and
// merges it into the library as a job, returning its id. filename is what
// the upload is called.
func (c *Client) ImportObjects(ctx context.Context, zip io.Reader, filename string, duplicates ImportDuplicates, missing ImportMissingRefs) (jobID string, err error) {
	ops, err := json.Marshal(graphqlRequest{
		Query: `mutation($input: ImportObjectsInput!) { importObjects(input: $input) }`,
		Variables: map[string]any{"input": map[string]any{
			"file": nil, "duplicateBehaviour": string(duplicates), "missingRefBehaviour": string(missing)}},
	})
	if err != nil {
		return "", fmt.Errorf("stash: importing objects: %w", err)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("operations", string(ops))
	_ = mw.WriteField("map", `{"0":["variables.input.file"]}`)
	part, err := mw.CreateFormFile("0", filename)
	if err != nil {
		return "", fmt.Errorf("stash: importing objects: %w", err)
	}
	if _, err := io.Copy(part, zip); err != nil {
		return "", fmt.Errorf("stash: importing objects: reading the zip: %w", err)
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("stash: importing objects: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, &body)
	if err != nil {
		return "", fmt.Errorf("stash: importing objects: %w", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	data, err := c.send(req)
	if err != nil {
		return "", fmt.Errorf("stash: importing objects: %w", err)
	}
	var r struct {
		ID string `json:"importObjects"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return "", fmt.Errorf("stash: decoding import job id: %w", err)
	}
	return r.ID, nil
}
