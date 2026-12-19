package stash

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

func TestFullExportAndImportJobs(t *testing.T) {
	ctx := context.Background()
	runCallCases(t, []callCase{
		{"export", `{"data":{"metadataExport":"31"}}`, `null`, func(cl *Client) error {
			job, err := cl.MetadataExport(ctx)
			checkLen(t, len(job), 2)
			return err
		}},
		{"import", `{"data":{"metadataImport":"32"}}`, `null`, func(cl *Client) error { _, err := cl.MetadataImport(ctx); return err }},
	})
}

func TestDownloadExport(t *testing.T) {
	var sent map[string]any
	srv, c := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/downloads/abc/export.zip" {
			_, _ = io.WriteString(w, "PK zip bytes")
			return
		}
		var req graphqlRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		sent = req.Variables
		_, _ = io.WriteString(w, `{"data":{"exportObjects":"http://elsewhere.test/downloads/abc/export.zip"}}`)
	})
	_ = srv
	var out bytes.Buffer
	name, n, err := c.DownloadExport(context.Background(), ExportSelection{Tags: ExportSet{IDs: []string{"1"}}, Scenes: ExportSet{All: true}, IncludeDependencies: true}, &out)
	if err != nil || name != "export.zip" || n != int64(out.Len()) || out.String() != "PK zip bytes" {
		t.Fatalf("got %q, %d, %q, %v", name, n, out.String(), err)
	}
	b, _ := json.Marshal(sent)
	if string(b) != `{"input":{"includeDependencies":true,"scenes":{"all":true},"tags":{"ids":["1"]}}}` {
		t.Errorf("variables = %s", b)
	}
}

func TestImportObjectsSendsAGraphQLMultipartRequest(t *testing.T) {
	var ops, fileMap, fileName, fileBody string
	_, c := server(t, func(w http.ResponseWriter, r *http.Request) {
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		form, err := multipart.NewReader(r.Body, params["boundary"]).ReadForm(1 << 20)
		if err != nil {
			t.Errorf("not multipart: %v", err)
			return
		}
		ops, fileMap = form.Value["operations"][0], form.Value["map"][0]
		f := form.File["0"][0]
		fileName = f.Filename
		rd, _ := f.Open()
		b, _ := io.ReadAll(rd)
		fileBody = string(b)
		_, _ = io.WriteString(w, `{"data":{"importObjects":"33"}}`)
	})
	job, err := c.ImportObjects(context.Background(), strings.NewReader("PK zip bytes"), "export.zip", ImportDuplicatesIgnore, ImportMissingRefsCreate)
	if err != nil || job != "33" {
		t.Fatalf("job = %q, %v", job, err)
	}
	if !strings.Contains(ops, `"file":null`) || !strings.Contains(ops, `"duplicateBehaviour":"IGNORE"`) || !strings.Contains(ops, `"missingRefBehaviour":"CREATE"`) {
		t.Errorf("operations = %s", ops)
	}
	if fileMap != `{"0":["variables.input.file"]}` || fileName != "export.zip" || fileBody != "PK zip bytes" {
		t.Errorf("map %s, file %q %q", fileMap, fileName, fileBody)
	}
}
