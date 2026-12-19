package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFindFilesPinsTheRequestAndDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findFiles":{"count":2,"files":[
		{"id":"10","basename":"a.mp4","path":"/lib/a.mp4","size":1000,"mod_time":"2022-05-08T15:11:33+02:00",
		 "fingerprints":[{"type":"oshash","value":"abc"}],"format":"mp4","width":1920,"height":1080,
		 "duration":61.5,"video_codec":"h264","audio_codec":"aac","frame_rate":25,"bit_rate":900000},
		{"id":"11","basename":"b.zip","path":"/lib/b.zip","size":2000,"mod_time":"2022-04-29T10:58:59+02:00",
		 "fingerprints":[{"type":"md5","value":"def"}]}]}}}`))
	defer srv.Close()

	no := false
	files, total, err := NewClient(srv.URL).FindFiles(context.Background(), FileFilter{
		PathContains: "/lib", BasenameContains: ".mp4",
		ParentFolderIDs: []string{"5"}, Recursive: true, HasScenes: &no,
	}, 2, 50)
	if err != nil {
		t.Fatalf("FindFiles: %v", err)
	}
	if total != 2 || len(files) != 2 {
		t.Fatalf("got %d files of %d", len(files), total)
	}
	if files[0].Path != "/lib/a.mp4" || files[0].Width != 1920 || files[0].Duration != 61.5 {
		t.Errorf("video file = %+v", files[0])
	}
	if files[1].Width != 0 || files[1].Basename != "b.zip" {
		t.Errorf("non-video file = %+v", files[1])
	}
	if v, ok := files[0].Fingerprint("oshash"); !ok || v != "abc" {
		t.Errorf("fingerprint = %q, %v", v, ok)
	}

	req := capt.reqs[0]
	if !strings.Contains(req.Query, "findFiles(filter: $filter, file_filter: $file_filter)") ||
		!strings.Contains(req.Query, "... on VideoFile") {
		t.Errorf("query = %s", req.Query)
	}
	got, _ := json.Marshal(req.Variables)
	const want = `{"file_filter":{"basename":{"modifier":"INCLUDES","value":"\".mp4\""},` +
		`"parent_folder":{"depth":-1,"modifier":"INCLUDES","value":["5"]},` +
		`"path":{"modifier":"INCLUDES","value":"\"/lib\""},` +
		`"scene_count":{"modifier":"EQUALS","value":0}},` +
		`"filter":{"direction":"ASC","page":2,"per_page":50,"sort":"path"}}`
	if string(got) != want {
		t.Errorf("variables = %s\nwant        %s", got, want)
	}
}

func TestFindFilesEmptyFilterSendsNoCriteria(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findFiles":{"count":0,"files":[]}}}`))
	defer srv.Close()
	if _, _, err := NewClient(srv.URL).FindFiles(context.Background(), FileFilter{}, 1, 10); err != nil {
		t.Fatalf("FindFiles: %v", err)
	}
	got, _ := json.Marshal(capt.reqs[0].Variables["file_filter"])
	if string(got) != `{}` {
		t.Errorf("file_filter = %s", got)
	}
}

func TestFindFoldersPinsTheRequestAndDecodes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findFolders":{"count":2,"folders":[
		{"id":"562","path":"/media/photos","basename":"photos","created_at":"2026-11-17T15:28:29+01:00",
		 "updated_at":"2026-11-17T15:28:29+01:00","parent_folder":null,"zip_file":null},
		{"id":"564","path":"/media/photos/a/b.zip","basename":"b.zip","created_at":"2026-11-17T15:28:29+01:00",
		 "updated_at":"2026-11-17T15:28:29+01:00","parent_folder":{"id":"563","path":"/media/photos/a"},
		 "zip_file":{"id":"6203","path":"/media/photos/a/b.zip","basename":"b.zip"}}]}}}`))
	defer srv.Close()

	folders, total, err := NewClient(srv.URL).FindFolders(context.Background(),
		FolderFilter{PathContains: "photos", ParentFolderIDs: []string{"562"}}, 1, 3)
	if err != nil {
		t.Fatalf("FindFolders: %v", err)
	}
	if total != 2 || len(folders) != 2 {
		t.Fatalf("got %d folders of %d", len(folders), total)
	}
	if folders[0].ParentFolder != nil || folders[0].ZipFile != nil {
		t.Errorf("root = %+v", folders[0])
	}
	if folders[1].ParentFolder == nil || folders[1].ParentFolder.ID != "563" || folders[1].ZipFile == nil || folders[1].ZipFile.ID != "6203" {
		t.Errorf("zipped folder = %+v", folders[1])
	}

	req := capt.reqs[0]
	if !strings.Contains(req.Query, "findFolders(filter: $filter, folder_filter: $folder_filter)") ||
		strings.Contains(req.Query, "mod_time") {
		t.Errorf("query = %s", req.Query)
	}
	got, _ := json.Marshal(req.Variables)
	const want = `{"filter":{"direction":"ASC","page":1,"per_page":3,"sort":"path"},` +
		`"folder_filter":{"parent_folder":{"depth":0,"modifier":"INCLUDES","value":["562"]},` +
		`"path":{"modifier":"INCLUDES","value":"\"photos\""}}}`
	if string(got) != want {
		t.Errorf("variables = %s\nwant        %s", got, want)
	}
}

// pagedServer serves total items, perPage at a time, as findFiles pages.
func pagedFiles(t *testing.T, total int, calls *int) *Client {
	t.Helper()
	return brokenServer(t, func(w http.ResponseWriter, r *http.Request) {
		var req graphqlRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		*calls++
		f := req.Variables["filter"].(map[string]any)
		page, per := int(f["page"].(float64)), int(f["per_page"].(float64))
		var items []string
		for i := (page - 1) * per; i < page*per && i < total; i++ {
			items = append(items, fmt.Sprintf(`{"id":"%d","path":"/f/%d"}`, i, i))
		}
		_, _ = fmt.Fprintf(w, `{"data":{"findFiles":{"count":%d,"files":[%s]}}}`, total, strings.Join(items, ","))
	})
}

func TestFindAllFilesPagesToTheEnd(t *testing.T) {
	var calls int
	c := pagedFiles(t, 250, &calls)
	var last [2]int
	files, err := c.FindAllFiles(context.Background(), FileFilter{}, func(fetched, total int) { last = [2]int{fetched, total} })
	if err != nil {
		t.Fatalf("FindAllFiles: %v", err)
	}
	if len(files) != 250 || calls != 3 || last != [2]int{250, 250} {
		t.Errorf("got %d files in %d calls, progress %v", len(files), calls, last)
	}
}

func TestFindAllFilesStopsWhenCancelled(t *testing.T) {
	var calls int
	c := pagedFiles(t, 1000, &calls)
	ctx, cancel := context.WithCancel(context.Background())
	files, err := c.FindAllFiles(ctx, FileFilter{}, func(fetched, _ int) {
		if fetched >= 200 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(files) != 200 || calls != 2 {
		t.Errorf("got %d files in %d calls, want the 200 fetched before cancelling", len(files), calls)
	}
}

func TestFindAllFoldersPagesToTheEnd(t *testing.T) {
	c := brokenServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"data":{"findFolders":{"count":1,"folders":[{"id":"1","path":"/a","basename":"a"}]}}}`)
	})
	folders, err := c.FindAllFolders(context.Background(), FolderFilter{}, nil)
	if err != nil || len(folders) != 1 || folders[0].Path != "/a" {
		t.Errorf("got %+v, %v", folders, err)
	}
}

func TestFindFolderByIDAndPath(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findFolder":{"id":"563","path":"/media/photos/a","basename":"a",
		"created_at":"x","updated_at":"y","parent_folder":{"id":"562","path":"/media/photos"},"zip_file":null}}}`))
	defer srv.Close()
	c := NewClient(srv.URL)

	byID, found, err := c.FindFolder(context.Background(), "563")
	if err != nil || !found || byID.Basename != "a" || byID.ParentFolder.ID != "562" {
		t.Fatalf("FindFolder = %+v, %v, %v", byID, found, err)
	}
	if _, found, err := c.FindFolderByPath(context.Background(), "/media/photos/a"); err != nil || !found {
		t.Fatalf("FindFolderByPath: found=%v err=%v", found, err)
	}
	if !strings.Contains(capt.reqs[0].Query, "query($v: ID) { findFolder(id: $v) {") ||
		!strings.Contains(capt.reqs[1].Query, "query($v: String) { findFolder(path: $v) {") {
		t.Errorf("queries = %q / %q", capt.reqs[0].Query, capt.reqs[1].Query)
	}
	if capt.reqs[0].Variables["v"] != "563" || capt.reqs[1].Variables["v"] != "/media/photos/a" {
		t.Errorf("variables = %v / %v", capt.reqs[0].Variables, capt.reqs[1].Variables)
	}
}

// findFolder is declared non-null, so absence is an error on the wire; it has
// to reach the caller as found=false, and only for the two messages Stash
// really sends.
func TestFindFolderAbsenceIsNotAnError(t *testing.T) {
	for _, msg := range []string{
		"folder not found",
		"getting folder by id 99999999: sql: no rows in result set",
	} {
		_, c := server(t, reply(`{"errors":[{"message":"`+msg+`"}],"data":null}`))
		folder, found, err := c.FindFolderByPath(context.Background(), "/nowhere")
		if err != nil || found || folder != nil {
			t.Errorf("%q: got (%v, %v, %v)", msg, folder, found, err)
		}
	}
	_, c := server(t, reply(`{"errors":[{"message":"database is locked"}],"data":null}`))
	if _, _, err := c.FindFolder(context.Background(), "1"); err == nil {
		t.Error("an unrelated error was reported as absence")
	}
}

func TestFindFolderRequiresAnArgument(t *testing.T) {
	c := NewClient("http://unused.invalid")
	if _, _, err := c.FindFolder(context.Background(), ""); err == nil {
		t.Error("FindFolder with no id: want an error")
	}
	if _, _, err := c.FindFolderByPath(context.Background(), ""); err == nil {
		t.Error("FindFolderByPath with no path: want an error")
	}
}
