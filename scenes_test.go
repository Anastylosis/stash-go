package stash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// capture records the decoded GraphQL request bodies the stub received.
type capture struct{ reqs []graphqlRequest }

func (c *capture) handler(bodies ...string) http.HandlerFunc {
	i := 0
	return func(w http.ResponseWriter, r *http.Request) {
		var req graphqlRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		c.reqs = append(c.reqs, req)
		body := bodies[len(bodies)-1]
		if i < len(bodies) {
			body = bodies[i]
		}
		i++
		_, _ = io.WriteString(w, body)
	}
}

func TestFindSceneNotFoundIsNotAnError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findScene":null}}`))
	scene, found, err := c.FindScene(context.Background(), "404")
	if err != nil {
		t.Fatalf("FindScene: %v", err)
	}
	if found || scene != nil {
		t.Errorf("got (%v, %v), want (nil, false)", scene, found)
	}
}

func TestFindSceneDecodesFields(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findScene":{
      "id":"12","title":"T","code":"ABC-1","date":"2024-01-02","organized":true,
      "director":"D","rating100":75,"o_counter":3,
      "urls":["https://e/1"],
      "files":[{"id":"9","basename":"a.mp4","path":"/v/a.mp4","duration":1800.5,
        "size":123456789,"width":3840,"height":2160,"video_codec":"h264","bit_rate":8000000,
        "fingerprints":[{"type":"oshash","value":"deadbeef"}]}],
      "tags":[{"id":"1","name":"tag"}],
      "performers":[{"id":"2","name":"perf"}],
      "studio":{"id":"3","name":"studio"},
      "stash_ids":[{"endpoint":"https://sb","stash_id":"uuid"}],
      "galleries":[{"id":"7","title":"G"}]}}}`))

	scene, found, err := c.FindScene(context.Background(), "12")
	if err != nil || !found {
		t.Fatalf("FindScene: %v, found=%v", err, found)
	}
	if scene.Title != "T" || !scene.Organized {
		t.Errorf("scene = %+v", scene)
	}
	if scene.Code != "ABC-1" || scene.Director != "D" || scene.OCounter != 3 {
		t.Errorf("scene = %+v", scene)
	}
	if scene.Rating100 == nil || *scene.Rating100 != 75 {
		t.Errorf("rating100 = %v", scene.Rating100)
	}
	if len(scene.Files) != 1 || scene.Files[0].Duration != 1800.5 {
		t.Errorf("files = %+v", scene.Files)
	}
	f := scene.PrimaryFile()
	if f == nil || f.ID != "9" || f.Size != 123456789 || f.Height != 2160 || f.BitRate != 8000000 {
		t.Errorf("primary file = %+v", f)
	}
	if v, ok := f.Fingerprint("oshash"); !ok || v != "deadbeef" {
		t.Errorf("oshash = %q, %v", v, ok)
	}
	if _, ok := f.Fingerprint("phash"); ok {
		t.Error("phash reported present")
	}
	if len(scene.Galleries) != 1 || scene.Galleries[0].ID != "7" {
		t.Errorf("galleries = %+v", scene.Galleries)
	}
	if !scene.HasStashID() {
		t.Error("HasStashID reported false for a scene carrying one")
	}
	if (&Scene{}).HasStashID() {
		t.Error("HasStashID reported true for a scene with none")
	}
	if scene.Studio == nil || scene.Studio.Name != "studio" {
		t.Errorf("studio = %+v", scene.Studio)
	}
	// stash_ids maps onto StashID.ID, not .StashID — the JSON tag is what
	// keeps the Go field name from stuttering.
	if len(scene.StashIDs) != 1 || scene.StashIDs[0].ID != "uuid" {
		t.Errorf("stash_ids = %+v", scene.StashIDs)
	}
}

// An unknown performer must be a distinguishable error, not an empty page:
// Stash answers a bad name with zero results and no error, so a typo would
// otherwise look exactly like a genuine no-match.
func TestFindScenesUnknownPerformerIsSentinelError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findPerformers":{"performers":[]}}}`))
	_, _, err := c.FindScenes(context.Background(), SceneFilter{PerformerName: "Nobody"}, 1, 10)
	if !errors.Is(err, ErrPerformerNotFound) {
		t.Fatalf("error = %v, want ErrPerformerNotFound", err)
	}
	if !strings.Contains(err.Error(), "Nobody") {
		t.Errorf("error = %q, should name the performer searched for", err)
	}
}

func TestFindScenesUnknownStudioIsSentinelError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findStudios":{"studios":[]}}}`))
	_, _, err := c.FindScenes(context.Background(), SceneFilter{StudioName: "Nope"}, 1, 10)
	if !errors.Is(err, ErrStudioNotFound) {
		t.Fatalf("error = %v, want ErrStudioNotFound", err)
	}
}

func TestFindScenesBuildsFilter(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findScenes":{"count":0,"scenes":[]}}}`))
	defer srv.Close()

	organized := true
	hasStashID := false
	_, _, err := NewClient(srv.URL).FindScenes(context.Background(), SceneFilter{
		Organized:    &organized,
		HasStashID:   &hasStashID,
		PathContains: "/archive/",
	}, 2, 50)
	if err != nil {
		t.Fatalf("FindScenes: %v", err)
	}

	vars := capt.reqs[0].Variables
	find := vars["filter"].(map[string]any)
	if find["page"] != float64(2) || find["per_page"] != float64(50) {
		t.Errorf("find filter = %#v", find)
	}
	// Sorting by path keeps paging stable across requests.
	if find["sort"] != "path" {
		t.Errorf("sort = %v, want path", find["sort"])
	}

	sf := vars["scene_filter"].(map[string]any)
	if sf["organized"] != true {
		t.Errorf("organized = %v", sf["organized"])
	}
	if got := sf["stash_id_endpoint"].(map[string]any)["modifier"]; got != "IS_NULL" {
		t.Errorf("HasStashID=false should map to IS_NULL, got %v", got)
	}
	if got := sf["path"].(map[string]any)["value"]; got != "/archive/" {
		t.Errorf("path value = %v", got)
	}
}

func TestFindScenesOmitsSceneFilterWhenEmpty(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findScenes":{"count":0,"scenes":[]}}}`))
	defer srv.Close()

	if _, _, err := NewClient(srv.URL).FindScenes(context.Background(), SceneFilter{}, 1, 10); err != nil {
		t.Fatalf("FindScenes: %v", err)
	}
	if _, ok := capt.reqs[0].Variables["scene_filter"]; ok {
		t.Error("scene_filter should be omitted entirely when no filter is set")
	}
}

func TestFindAllScenesPaginatesUntilShortPage(t *testing.T) {
	full := `{"data":{"findScenes":{"count":250,"scenes":[` +
		strings.TrimSuffix(strings.Repeat(`{"id":"x"},`, 100), ",") + `]}}}`
	short := `{"data":{"findScenes":{"count":250,"scenes":[{"id":"last"}]}}}`

	capt := &capture{}
	srv := httptest.NewServer(capt.handler(full, full, short))
	defer srv.Close()

	var lastFetched, lastTotal int
	all, err := NewClient(srv.URL).FindAllScenes(context.Background(), SceneFilter{},
		func(fetched, total int) { lastFetched, lastTotal = fetched, total })
	if err != nil {
		t.Fatalf("FindAllScenes: %v", err)
	}
	if len(all) != 201 {
		t.Errorf("collected %d scenes, want 201", len(all))
	}
	if len(capt.reqs) != 3 {
		t.Errorf("made %d requests, want 3 (stop on the short page)", len(capt.reqs))
	}
	if lastFetched != 201 || lastTotal != 250 {
		t.Errorf("progress = (%d, %d), want (201, 250)", lastFetched, lastTotal)
	}
}

func TestFindAllScenesCancellationReturnsPartial(t *testing.T) {
	full := `{"data":{"findScenes":{"count":9999,"scenes":[` +
		strings.TrimSuffix(strings.Repeat(`{"id":"x"},`, 100), ",") + `]}}}`
	srv := httptest.NewServer(http.HandlerFunc(reply(full)))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	got, err := NewClient(srv.URL).FindAllScenes(ctx, SceneFilter{}, func(fetched, _ int) {
		if fetched >= 200 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if len(got) == 0 {
		t.Error("cancellation should still return what was collected")
	}
}

func TestFindScenesSelectingSendsTheSelection(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findScenes":{"count":1,"scenes":[{"id":"7","files":[{"basename":"a.mp4","size":42}]}]}}}`))
	defer srv.Close()

	scenes, total, err := NewClient(srv.URL).FindScenesSelecting(context.Background(), SceneFilter{},
		"id files { basename size }", 3, 1000)
	if err != nil {
		t.Fatalf("FindScenesSelecting: %v", err)
	}
	q := capt.reqs[0].Query
	if !strings.Contains(q, "id files { basename size }") || strings.Contains(q, "stash_ids") {
		t.Errorf("query should carry only the given selection:\n%s", q)
	}
	find := capt.reqs[0].Variables["filter"].(map[string]any)
	if find["page"] != float64(3) || find["per_page"] != float64(1000) {
		t.Errorf("find filter = %#v", find)
	}
	if total != 1 || len(scenes) != 1 || scenes[0].Files[0].Size != 42 {
		t.Errorf("decoded %d/%d scenes: %+v", len(scenes), total, scenes)
	}
}

func TestFindScenesSelectingRefusesEmptySelection(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{}}`))
	defer srv.Close()

	if _, _, err := NewClient(srv.URL).FindScenesSelecting(context.Background(), SceneFilter{}, " ", 1, 10); err == nil {
		t.Fatal("an empty selection is not a valid query and should be refused")
	}
	if len(capt.reqs) != 0 {
		t.Error("refusal should happen before any request")
	}
}

func TestFindAllScenesSelectingUsesTheGivenPageSize(t *testing.T) {
	full := `{"data":{"findScenes":{"count":3,"scenes":[{"id":"1"},{"id":"2"}]}}}`
	short := `{"data":{"findScenes":{"count":3,"scenes":[{"id":"3"}]}}}`
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(full, short))
	defer srv.Close()

	all, err := NewClient(srv.URL).FindAllScenesSelecting(context.Background(), SceneFilter{}, "id", 2, nil)
	if err != nil {
		t.Fatalf("FindAllScenesSelecting: %v", err)
	}
	if len(all) != 3 || len(capt.reqs) != 2 {
		t.Errorf("collected %d scenes in %d requests, want 3 in 2", len(all), len(capt.reqs))
	}
	if got := capt.reqs[0].Variables["filter"].(map[string]any)["per_page"]; got != float64(2) {
		t.Errorf("per_page = %v, want 2", got)
	}
	if _, err := NewClient(srv.URL).FindAllScenesSelecting(context.Background(), SceneFilter{}, "id", 0, nil); err == nil {
		t.Error("a page size of 0 would never finish and should be refused")
	}
}

// Only the fields explicitly set may be sent, or a partial push would blank
// everything the caller did not mention.
func TestUpdateSceneOmitsUnsetFields(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"sceneUpdate":{"id":"1"}}}`))
	defer srv.Close()

	title := "New"
	err := NewClient(srv.URL).UpdateScene(context.Background(), SceneUpdate{ID: "1", Title: &title})
	if err != nil {
		t.Fatalf("UpdateScene: %v", err)
	}

	input := capt.reqs[0].Variables["input"].(map[string]any)
	if input["title"] != "New" {
		t.Errorf("title = %v", input["title"])
	}
	for _, absent := range []string{"code", "details", "director", "date", "production_date", "rating100", "urls", "tag_ids", "performer_ids", "studio_id", "gallery_ids", "organized", "stash_ids", "cover_image"} {
		if _, ok := input[absent]; ok {
			t.Errorf("unset field %q was sent; a partial update would blank it", absent)
		}
	}
}

func TestUpdateSceneSendsSetFields(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"sceneUpdate":{"id":"1"}}}`))
	defer srv.Close()

	code, director, rating, shot := "ABC-123", "Someone", 80, "2026-01-02"
	err := NewClient(srv.URL).UpdateScene(context.Background(), SceneUpdate{
		ID:             "1",
		ProductionDate: &shot,
		Code:           &code,
		Director:       &director,
		Rating100:      &rating,
		StashIDs:       []StashID{{Endpoint: "https://sb", ID: "uuid"}},
	})
	if err != nil {
		t.Fatalf("UpdateScene: %v", err)
	}

	input := capt.reqs[0].Variables["input"].(map[string]any)
	if input["code"] != "ABC-123" || input["director"] != "Someone" || input["rating100"] != float64(80) || input["production_date"] != shot {
		t.Errorf("input = %v", input)
	}
	ids, ok := input["stash_ids"].([]any)
	if !ok || len(ids) != 1 {
		t.Fatalf("stash_ids = %v", input["stash_ids"])
	}
	if got := ids[0].(map[string]any)["stash_id"]; got != "uuid" {
		t.Errorf("stash_ids[0].stash_id = %v", got)
	}
}

// A caller writing its own query pastes SceneFields into it and decodes the
// result into Scene, so a field on the type but not in the set is silently
// zero for them.
func TestSceneFieldsCoversTheSceneType(t *testing.T) {
	for _, field := range []string{
		"id", "title", "code", "date", "details", "director", "urls", "rating100",
		"organized", "o_counter", "tags", "performers", "studio", "stash_ids",
		"galleries", "fingerprints", "video_codec", "bit_rate", "width", "height",
	} {
		if !strings.Contains(SceneFields, field) {
			t.Errorf("SceneFields is missing %q, which Scene decodes", field)
		}
	}
}

func TestUpdateSceneRequiresID(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	if err := c.UpdateScene(context.Background(), SceneUpdate{}); err == nil {
		t.Fatal("want an error when ID is empty")
	}
}

func ExampleClient_FindAllScenes() {
	c := NewClient("http://localhost:9999", WithAPIKey("key"))

	scenes, err := c.FindAllScenes(context.Background(), SceneFilter{StudioName: "Example"},
		func(fetched, total int) { fmt.Printf("\r%d/%d", fetched, total) })
	if err != nil {
		return
	}
	fmt.Println(len(scenes))
}

func TestSceneFilterHasDate(t *testing.T) {
	for _, want := range []struct {
		has      bool
		modifier string
	}{{true, "NOT_NULL"}, {false, "IS_NULL"}} {
		capt := &capture{}
		srv := httptest.NewServer(capt.handler(`{"data":{"findScenes":{"count":0,"scenes":[]}}}`))
		if _, _, err := NewClient(srv.URL).FindScenes(context.Background(),
			SceneFilter{HasDate: &want.has}, 1, 10); err != nil {
			t.Fatalf("FindScenes: %v", err)
		}
		srv.Close()
		b, _ := json.Marshal(capt.reqs[0].Variables["scene_filter"])
		if !strings.Contains(string(b), want.modifier) {
			t.Errorf("HasDate=%v sent %s, want %s", want.has, b, want.modifier)
		}
		// Stash declares value non-null even where the modifier ignores it,
		// and rejects the whole query when it is missing.
		if !strings.Contains(string(b), `"value"`) {
			t.Errorf("HasDate=%v sent %s, want a value alongside the modifier", want.has, b)
		}
	}
}

// Stash takes one date criterion, so two bounds have to become one range —
// sending them as two filters would silently keep only the last.
func TestSceneFilterDateBounds(t *testing.T) {
	for _, tc := range []struct {
		filter   SceneFilter
		modifier string
	}{
		{SceneFilter{DateAfter: "2009-01-01"}, "GREATER_THAN"},
		{SceneFilter{DateBefore: "2010-01-01"}, "LESS_THAN"},
		{SceneFilter{DateAfter: "2009-01-01", DateBefore: "2010-01-01"}, "BETWEEN"},
	} {
		capt := &capture{}
		srv := httptest.NewServer(capt.handler(`{"data":{"findScenes":{"count":0,"scenes":[]}}}`))
		if _, _, err := NewClient(srv.URL).FindScenes(context.Background(), tc.filter, 1, 10); err != nil {
			t.Fatalf("FindScenes: %v", err)
		}
		srv.Close()
		b, _ := json.Marshal(capt.reqs[0].Variables["scene_filter"])
		if !strings.Contains(string(b), tc.modifier) {
			t.Errorf("%+v sent %s, want %s", tc.filter, b, tc.modifier)
		}
	}
}

func TestSceneFilterTagNames(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(
		`{"data":{"findTags":{"tags":[{"id":"9","name":"date_from_scene"}]}}}`,
		`{"data":{"findScenes":{"count":0,"scenes":[]}}}`))
	defer srv.Close()

	if _, _, err := NewClient(srv.URL).FindScenes(context.Background(),
		SceneFilter{ExcludeTagNames: []string{"date_from_scene"}}, 1, 10); err != nil {
		t.Fatalf("FindScenes: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[1].Variables["scene_filter"])
	if !strings.Contains(string(b), "EXCLUDES") || !strings.Contains(string(b), `"9"`) {
		t.Errorf("filter = %s", b)
	}
}

// A tag name nothing carries is a typo, and Stash answers a typo with an
// empty result set — indistinguishable from a filter that legitimately
// matched nothing.
func TestSceneFilterUnknownTagIsAnError(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findTags":{"tags":[]}}}`))
	_, _, err := c.FindScenes(context.Background(), SceneFilter{TagNames: []string{"nope"}}, 1, 10)
	if !errors.Is(err, ErrTagNotFound) {
		t.Fatalf("err = %v, want ErrTagNotFound", err)
	}
}

// Stash takes one tags criterion, so sending both would silently keep only
// the second.
func TestSceneFilterRefusesBothTagDirections(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	_, _, err := c.FindScenes(context.Background(), SceneFilter{
		TagNames: []string{"a"}, ExcludeTagNames: []string{"b"}}, 1, 10)
	if err == nil {
		t.Fatal("want an error when both tag filters are set")
	}
}

// SceneUpdate omits empty fields so that an unset one leaves the stored value
// alone — which means it cannot clear a list at all. Removing the last stash
// id silently did nothing until this existed.
func TestSetSceneStashIDsSendsAnEmptyList(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"sceneUpdate":{"id":"1"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).SetSceneStashIDs(context.Background(), "1", nil); err != nil {
		t.Fatalf("SetSceneStashIDs: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if !strings.Contains(string(b), `"stash_ids":[]`) {
		t.Errorf("input = %s, want an explicit empty list", b)
	}
}

func TestSetSceneStashIDsKeepsTheOthers(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"sceneUpdate":{"id":"1"}}}`))
	defer srv.Close()

	err := NewClient(srv.URL).SetSceneStashIDs(context.Background(), "1",
		[]StashID{{Endpoint: "https://other.test/graphql", ID: "keep-me"}})
	if err != nil {
		t.Fatalf("SetSceneStashIDs: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if !strings.Contains(string(b), "keep-me") {
		t.Errorf("input = %s", b)
	}
}

func TestSetSceneStashIDsNeedsASceneID(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	if err := c.SetSceneStashIDs(context.Background(), "", nil); err == nil {
		t.Error("want an error without a scene id")
	}
}

// SceneUpdate omits empty fields, so it cannot empty one. A title written
// over a scene that never had one has to be removable.
func TestClearSceneFieldsSendsTheRightEmptyValue(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"sceneUpdate":{"id":"1"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).ClearSceneFields(context.Background(), "1", "title", "urls"); err != nil {
		t.Fatalf("ClearSceneFields: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if !strings.Contains(string(b), `"title":null`) {
		t.Errorf("input = %s, want a null title", b)
	}
	if !strings.Contains(string(b), `"urls":[]`) {
		t.Errorf("input = %s, want an empty list for urls", b)
	}
}

func TestClearSceneFieldsRefusesAnythingButAFieldName(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	if err := c.ClearSceneFields(context.Background(), "1", "title details"); err == nil {
		t.Error("want an error for something that is not a field name")
	}
	if err := c.ClearSceneFields(context.Background(), "", "title"); err == nil {
		t.Error("want an error without an id")
	}
}

func TestFindDuplicateScenesGroupsScenes(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findDuplicateScenes":[
		[{"id":"1","files":[{"id":"11","size":100}]},{"id":"2","files":[{"id":"22","size":50}]}],
		[{"id":"3"},{"id":"4"},{"id":"5"}]
	]}}`))
	defer srv.Close()

	groups, err := NewClient(srv.URL).FindDuplicateScenes(context.Background(), 4, 1.0, nil)
	if err != nil {
		t.Fatalf("FindDuplicateScenes: %v", err)
	}
	if len(groups) != 2 {
		t.Fatalf("len(groups) = %d, want 2", len(groups))
	}
	if len(groups[0]) != 2 || len(groups[1]) != 3 {
		t.Errorf("group sizes = %d, %d; want 2, 3", len(groups[0]), len(groups[1]))
	}
	// The grouping is the whole point: a flattened result would lose which
	// scene is a duplicate of which.
	if groups[0][0].ID != "1" || groups[0][1].ID != "2" {
		t.Errorf("group 0 = %v", groups[0])
	}
	if len(groups[0][0].Files) != 1 || groups[0][0].Files[0].Size != 100 {
		t.Errorf("files did not decode: %+v", groups[0][0].Files)
	}

	vars := capt.reqs[0].Variables
	if vars["distance"] != float64(4) {
		t.Errorf("distance = %v, want 4", vars["distance"])
	}
	if vars["duration_diff"] != 1.0 {
		t.Errorf("duration_diff = %v, want 1", vars["duration_diff"])
	}
}

func TestFindDuplicateScenesWithinAFilter(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"findDuplicateScenes":[]}}`))
	defer srv.Close()

	organized := false
	if _, err := NewClient(srv.URL).FindDuplicateScenes(context.Background(), 4, 1, &SceneFilter{Organized: &organized}); err != nil {
		t.Fatalf("FindDuplicateScenes: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["scene_filter"])
	if string(b) != `{"organized":false}` {
		t.Errorf("scene_filter = %s", b)
	}
	if _, ok := capt.reqs[0].Variables["scene_filter"]; !ok {
		t.Error("no scene_filter sent")
	}
}

func TestFindDuplicateScenesEmptyLibrary(t *testing.T) {
	_, c := server(t, reply(`{"data":{"findDuplicateScenes":[]}}`))
	groups, err := c.FindDuplicateScenes(context.Background(), 0, 0, nil)
	if err != nil {
		t.Fatalf("FindDuplicateScenes: %v", err)
	}
	if len(groups) != 0 {
		t.Errorf("len(groups) = %d, want 0", len(groups))
	}
}

func TestSceneFilterUpdatedAfterCriterion(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	ctx := context.Background()

	got, err := c.SceneFilterCriteria(ctx, SceneFilter{UpdatedAfter: "2026-08-01T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	crit, ok := got["updated_at"].(map[string]any)
	if !ok {
		t.Fatalf("no updated_at criterion in %v", got)
	}
	if crit["modifier"] != "GREATER_THAN" || crit["value"] != "2026-08-01T00:00:00Z" {
		t.Errorf("updated_at = %v, want GREATER_THAN the timestamp", crit)
	}

	got, err = c.SceneFilterCriteria(ctx, SceneFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if _, present := got["updated_at"]; present {
		t.Errorf("empty UpdatedAfter sent an updated_at criterion: %v", got)
	}
}

func TestSceneFilterMultiFileCriterion(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	ctx := context.Background()

	yes, no := true, false
	for _, tc := range []struct {
		name     string
		value    *bool
		modifier string
	}{
		{"more than one file", &yes, "GREATER_THAN"},
		{"exactly one file", &no, "EQUALS"},
	} {
		got, err := c.SceneFilterCriteria(ctx, SceneFilter{MultiFile: tc.value})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		crit, ok := got["file_count"].(map[string]any)
		if !ok {
			t.Fatalf("%s: no file_count criterion in %v", tc.name, got)
		}
		if crit["modifier"] != tc.modifier || crit["value"] != 1 {
			t.Errorf("%s: file_count = %v, want value 1 modifier %s", tc.name, crit, tc.modifier)
		}
	}

	// Nil must not send the criterion at all — an unasked filter that
	// silently selects single-file scenes would hide most of a library.
	got, err := c.SceneFilterCriteria(ctx, SceneFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if _, present := got["file_count"]; present {
		t.Errorf("nil MultiFile sent a file_count criterion: %v", got)
	}
}

func TestSceneTagAndPerformerIDs(t *testing.T) {
	s := Scene{
		Tags:       []Tag{{ID: "3", Name: "b"}, {ID: "1", Name: "a"}},
		Performers: []Performer{{ID: "9"}, {ID: "2"}},
	}
	if got := s.TagIDs(); !reflect.DeepEqual(got, []string{"3", "1"}) {
		t.Errorf("TagIDs = %v, want [3 1]", got)
	}
	if got := s.PerformerIDs(); !reflect.DeepEqual(got, []string{"9", "2"}) {
		t.Errorf("PerformerIDs = %v, want [9 2]", got)
	}
}

func TestSceneIDsAreEmptyNotNil(t *testing.T) {
	var s Scene
	if got := s.TagIDs(); got == nil || len(got) != 0 {
		t.Errorf("TagIDs = %#v, want an empty non-nil slice", got)
	}
	if got := s.PerformerIDs(); got == nil || len(got) != 0 {
		t.Errorf("PerformerIDs = %#v, want an empty non-nil slice", got)
	}
}

// An empty non-nil list would be omitted from the request, so the clear the
// caller meant would be dropped without a word. nil stays "leave it alone".
func TestUpdateSceneRejectsEmptyListFields(t *testing.T) {
	for _, tc := range []struct {
		field    string
		hint     string
		empty    SceneUpdate
		nilled   SceneUpdate
		populate SceneUpdate
	}{
		{"urls", "ClearSceneFields", SceneUpdate{ID: "1", URLs: []string{}}, SceneUpdate{ID: "1", URLs: nil}, SceneUpdate{ID: "1", URLs: []string{"u"}}},
		{"tag_ids", "ClearSceneFields", SceneUpdate{ID: "1", TagIDs: []string{}}, SceneUpdate{ID: "1", TagIDs: nil}, SceneUpdate{ID: "1", TagIDs: []string{"2"}}},
		{"performer_ids", "ClearSceneFields", SceneUpdate{ID: "1", PerformerIDs: []string{}}, SceneUpdate{ID: "1", PerformerIDs: nil}, SceneUpdate{ID: "1", PerformerIDs: []string{"2"}}},
		{"gallery_ids", "ClearSceneFields", SceneUpdate{ID: "1", GalleryIDs: []string{}}, SceneUpdate{ID: "1", GalleryIDs: nil}, SceneUpdate{ID: "1", GalleryIDs: []string{"2"}}},
		{"stash_ids", "SetSceneStashIDs", SceneUpdate{ID: "1", StashIDs: []StashID{}}, SceneUpdate{ID: "1", StashIDs: nil}, SceneUpdate{ID: "1", StashIDs: []StashID{{Endpoint: "e", ID: "i"}}}},
	} {
		t.Run(tc.field, func(t *testing.T) {
			capt := &capture{}
			srv := httptest.NewServer(capt.handler(`{"data":{"sceneUpdate":{"id":"1"}}}`))
			defer srv.Close()
			c := NewClient(srv.URL)

			err := c.UpdateScene(context.Background(), tc.empty)
			if err == nil {
				t.Fatal("empty non-nil slice: want an error")
			}
			if !strings.Contains(err.Error(), tc.field) || !strings.Contains(err.Error(), tc.hint) {
				t.Errorf("error %q should name %q and %q", err, tc.field, tc.hint)
			}
			if len(capt.reqs) != 0 {
				t.Errorf("sent %d requests for a refused update", len(capt.reqs))
			}

			if err := c.UpdateScene(context.Background(), tc.nilled); err != nil {
				t.Errorf("nil slice: %v", err)
			}
			if err := c.UpdateScene(context.Background(), tc.populate); err != nil {
				t.Errorf("populated slice: %v", err)
			}
			if len(capt.reqs) != 2 {
				t.Fatalf("sent %d requests, want 2", len(capt.reqs))
			}
			sent := capt.reqs[0].Variables["input"].(map[string]any)
			if _, ok := sent[tc.field]; ok {
				t.Errorf("nil %s was sent", tc.field)
			}
			sent = capt.reqs[1].Variables["input"].(map[string]any)
			if _, ok := sent[tc.field]; !ok {
				t.Errorf("populated %s was not sent", tc.field)
			}
		})
	}
}

// An empty string is not a valid ID, so the studio is unset with null; the
// string fields keep sending "".
func TestClearSceneFieldsSendsNullForScalars(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"sceneUpdate":{"id":"1"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).ClearSceneFields(context.Background(), "1", "studio_id", "rating100", "title"); err != nil {
		t.Fatalf("ClearSceneFields: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if want := `{"id":"1","rating100":null,"studio_id":null,"title":null}`; string(b) != want {
		t.Errorf("input = %s, want %s", b, want)
	}
}

func TestSceneFilterStashIDEndpoint(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	ctx := context.Background()
	no := false

	got, err := c.SceneFilterCriteria(ctx, SceneFilter{HasStashID: &no, StashIDEndpoint: "https://box.test/graphql"})
	if err != nil {
		t.Fatal(err)
	}
	crit := got["stash_id_endpoint"].(map[string]any)
	if crit["modifier"] != "IS_NULL" || crit["endpoint"] != "https://box.test/graphql" {
		t.Errorf("stash_id_endpoint = %v", crit)
	}

	got, _ = c.SceneFilterCriteria(ctx, SceneFilter{StashIDEndpoint: "https://box.test/graphql"})
	if _, ok := got["stash_id_endpoint"]; ok {
		t.Errorf("an endpoint without HasStashID sent %v", got)
	}

	if _, err := c.SceneFilterCriteria(ctx, SceneFilter{HasStashID: &no, StashIDEndpoint: "x' OR '1'='1"}); !errors.Is(err, errQuoteInEndpoint) {
		t.Errorf("quoted endpoint: err = %v", err)
	}
}

func TestSceneFilterTitleAndMissing(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	got, err := c.SceneFilterCriteria(context.Background(), SceneFilter{TitleContains: "beach", Missing: "date"})
	if err != nil {
		t.Fatal(err)
	}
	if title := got["title"].(map[string]any); title["value"] != "beach" || title["modifier"] != "INCLUDES" {
		t.Errorf("title = %v", title)
	}
	if got["is_missing"] != "date" {
		t.Errorf("is_missing = %v", got["is_missing"])
	}
}

func TestSceneFilterResolution(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	ctx := context.Background()
	for _, tc := range []struct {
		filter   SceneFilter
		modifier string
	}{
		{SceneFilter{Resolution: "FULL_HD"}, "EQUALS"},
		{SceneFilter{ResolutionBelow: "FULL_HD"}, "LESS_THAN"},
		{SceneFilter{ResolutionAbove: "FULL_HD"}, "GREATER_THAN"},
	} {
		got, err := c.SceneFilterCriteria(ctx, tc.filter)
		if err != nil {
			t.Fatal(err)
		}
		crit := got["resolution"].(map[string]any)
		if crit["value"] != "FULL_HD" || crit["modifier"] != tc.modifier {
			t.Errorf("%+v: resolution = %v", tc.filter, crit)
		}
	}
	if _, err := c.SceneFilterCriteria(ctx, SceneFilter{Resolution: "FULL_HD", ResolutionBelow: "FOUR_K"}); !errors.Is(err, errTwoResolutions) {
		t.Errorf("two resolutions: err = %v", err)
	}
}

// The bounds are inclusive, and Stash's one-sided comparisons are strict, so
// a lone bound has to move by one second.
func TestSceneFilterDuration(t *testing.T) {
	_, c := server(t, reply(`{"data":{}}`))
	ctx := context.Background()
	for _, tc := range []struct {
		filter SceneFilter
		want   map[string]any
	}{
		{SceneFilter{DurationMin: 600}, map[string]any{"value": 599, "modifier": "GREATER_THAN"}},
		{SceneFilter{DurationMax: 600}, map[string]any{"value": 601, "modifier": "LESS_THAN"}},
		{SceneFilter{DurationMin: 300, DurationMax: 600}, map[string]any{"value": 300, "value2": 600, "modifier": "BETWEEN"}},
	} {
		got, err := c.SceneFilterCriteria(ctx, tc.filter)
		if err != nil {
			t.Fatal(err)
		}
		crit := got["duration"].(map[string]any)
		for k, v := range tc.want {
			if crit[k] != v {
				t.Errorf("%+v: duration = %v, want %v", tc.filter, crit, tc.want)
				break
			}
		}
	}
	got, _ := c.SceneFilterCriteria(ctx, SceneFilter{})
	if _, ok := got["duration"]; ok {
		t.Errorf("an empty filter sent duration %v", got["duration"])
	}
}

func TestSceneSelectionAsksForPerformerGender(t *testing.T) {
	if !strings.Contains(SceneFields, "performers { id name gender }") {
		t.Error("SceneFields no longer asks for each performer's gender")
	}
}

func TestUpdateSceneSendsGroupsAndPlayback(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"sceneUpdate":{"id":"1"}}}`))
	defer srv.Close()

	index, resume := 2, 61.5
	err := NewClient(srv.URL).UpdateScene(context.Background(), SceneUpdate{ID: "1",
		Groups: []SceneGroupInput{{GroupID: "7", SceneIndex: &index}, {GroupID: "8"}}, ResumeTime: &resume})
	if err != nil {
		t.Fatalf("UpdateScene: %v", err)
	}
	b, _ := json.Marshal(capt.reqs[0].Variables["input"])
	if string(b) != `{"groups":[{"group_id":"7","scene_index":2},{"group_id":"8"}],"id":"1","resume_time":61.5}` {
		t.Errorf("input = %s", b)
	}
}
