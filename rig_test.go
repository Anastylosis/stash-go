//go:build integration_rw

package stash

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The writing suite runs only against the dev rig (dev/reset.sh); see
// docs/testing.md.

func rig(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("STASH_RIG") != "1" {
		t.Skip("STASH_RIG=1 not set; this suite writes and runs only against dev/reset.sh's rig")
	}
	c := NewClient(os.Getenv("STASH_URL"), WithAPIKey(os.Getenv("STASH_API_KEY")))
	paths, err := c.LibraryPaths(context.Background())
	if err != nil {
		t.Fatalf("LibraryPaths: %v", err)
	}
	var got []string
	for _, p := range paths {
		got = append(got, p.Path)
	}
	if !slices.Equal(got, []string{"/media", "/scratch"}) {
		t.Fatalf("refusing to write: library paths are %v, not the rig's [/media /scratch]", got)
	}
	return c
}

func unique(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefix + " " + hex.EncodeToString(b)
}

func waitJob(t *testing.T, c *Client, id string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := c.WaitJob(ctx, id, 250*time.Millisecond, nil); err != nil {
		t.Fatalf("WaitJob: %v", err)
	}
}

func sceneByPath(t *testing.T, c *Client, path string) Scene {
	t.Helper()
	scenes, _, err := c.FindScenes(context.Background(), SceneFilter{PathContains: path}, 1, 10)
	if err != nil || len(scenes) != 1 {
		t.Fatalf("scene at %s: %d scenes, %v", path, len(scenes), err)
	}
	return scenes[0]
}

func TestRigTagRoundTrip(t *testing.T) {
	c, ctx := rig(t), context.Background()
	parent, err := c.CreateTag(ctx, unique("rig parent"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteTag(ctx, parent) })
	no := false
	name := unique("rig tag")
	id, err := c.CreateTagFrom(ctx, TagInput{Name: name, Description: "d", Aliases: []string{name + " alias"},
		ParentIDs: []string{parent}, IgnoreAutoTag: &no, CustomFields: map[string]any{"source": "rig", "n": 3}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteTag(ctx, id) })

	tag, found, err := c.FindTag(ctx, id)
	if err != nil || !found {
		t.Fatalf("FindTag: %v %v", found, err)
	}
	if tag.Description != "d" || len(tag.Parents) != 1 || tag.CustomFields["source"] != "rig" || tag.CreatedAt == "" {
		t.Errorf("tag = %+v", tag)
	}
	if got, ok, _ := c.FindTagIDByAlias(ctx, name+" alias"); !ok || got != id {
		t.Errorf("FindTagIDByAlias = %q, %v", got, ok)
	}

	empty := ""
	if err := c.UpdateTag(ctx, TagUpdate{ID: id, Description: &empty, Aliases: []string{},
		CustomFields: &CustomFieldsUpdate{Partial: map[string]any{"n": 4}, Remove: []string{"source"}}}); err != nil {
		t.Fatal(err)
	}
	tag, _, _ = c.FindTag(ctx, id)
	if tag.Description != "" || len(tag.Aliases) != 0 || tag.CustomFields["source"] != nil || tag.CustomFields["n"] == nil {
		t.Errorf("after update: %+v", tag)
	}

	if err := c.ClearTagFields(ctx, id, "parent_ids", "custom_fields"); err != nil {
		t.Fatal(err)
	}
	tag, _, _ = c.FindTag(ctx, id)
	if len(tag.Parents) != 0 || len(tag.CustomFields) != 0 {
		t.Errorf("after clear: parents %v, custom %v", tag.Parents, tag.CustomFields)
	}
	if err := c.ClearTagFields(ctx, id, "favorite"); err == nil {
		t.Error("clearing a boolean was not refused")
	}
}

func TestRigStudioRoundTrip(t *testing.T) {
	c, ctx := rig(t), context.Background()
	child, err := c.CreateStudio(ctx, unique("rig child"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteStudio(ctx, child) })
	rating, yes := 80, true
	id, err := c.CreateStudioFrom(ctx, StudioInput{Name: unique("rig studio"), ChildIDs: []string{child},
		Rating100: &rating, Organized: &yes, URLs: []string{"https://rig.test/s"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteStudio(ctx, id) })

	s, _, err := c.FindStudio(ctx, id)
	if err != nil || s.Rating100 == nil || *s.Rating100 != 80 || !s.Organized {
		t.Fatalf("studio = %+v, %v", s, err)
	}
	kid, _, _ := c.FindStudio(ctx, child)
	if kid.ParentStudio == nil || kid.ParentStudio.ID != id {
		t.Errorf("child's parent = %+v", kid.ParentStudio)
	}

	if err := c.ClearStudioFields(ctx, id, "rating100", "child_ids", "urls"); err != nil {
		t.Fatal(err)
	}
	s, _, _ = c.FindStudio(ctx, id)
	kid, _, _ = c.FindStudio(ctx, child)
	if s.Rating100 != nil || len(s.URLs) != 0 || kid.ParentStudio != nil {
		t.Errorf("after clear: rating %v, urls %v, child's parent %+v", s.Rating100, s.URLs, kid.ParentStudio)
	}
}

func TestRigPerformerRoundTrip(t *testing.T) {
	c, ctx := rig(t), context.Background()
	rating := 60
	id, err := c.CreatePerformerFrom(ctx, PerformerInput{Name: unique("rig performer"), Gender: "FEMALE",
		CareerStart: "2010", CareerEnd: "2015", HeightCM: 170, Weight: 55, PenisLength: 0, Circumcised: "",
		Rating100: &rating, CustomFields: map[string]any{"agency": "rig"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeletePerformer(ctx, id) })

	p, _, err := c.FindPerformer(ctx, id)
	if err != nil || p.CareerStart != "2010" || p.CareerEnd != "2015" || p.HeightCM != 170 || p.CustomFields["agency"] != "rig" {
		t.Fatalf("performer = %+v, %v", p, err)
	}
	length, cut := 14.5, "CUT"
	if err := c.UpdatePerformer(ctx, PerformerUpdate{ID: id, PenisLength: &length, Circumcised: &cut}); err != nil {
		t.Fatal(err)
	}
	p, _, _ = c.FindPerformer(ctx, id)
	if p.PenisLength == nil || *p.PenisLength != 14.5 || p.Circumcised != "CUT" {
		t.Errorf("after update: %v %q", p.PenisLength, p.Circumcised)
	}

	if err := c.ClearPerformerFields(ctx, id, "height_cm", "weight", "rating100", "career_start", "penis_length", "circumcised"); err != nil {
		t.Fatal(err)
	}
	p, _, _ = c.FindPerformer(ctx, id)
	if p.HeightCM != 0 || p.Weight != 0 || p.Rating100 != nil || p.CareerStart != "" || p.PenisLength != nil || p.Circumcised != "" {
		t.Errorf("after clear: %+v", p)
	}
	if got, ok, _ := c.FindPerformerIDByName(ctx, p.Name); !ok || got != id {
		t.Errorf("FindPerformerIDByName = %q, %v", got, ok)
	}
}

func TestRigSceneUpdateAndClear(t *testing.T) {
	c, ctx := rig(t), context.Background()
	scene := sceneByPath(t, c, "/media/captioned.mp4")
	tag, err := c.CreateTag(ctx, unique("rig scene tag"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.ClearSceneFields(ctx, scene.ID, "production_date", "rating100", "tag_ids", "custom_fields")
		_ = c.DeleteTag(ctx, tag)
	})

	shot, rating := "2020-05-06", 70
	if err := c.UpdateScene(ctx, SceneUpdate{ID: scene.ID, ProductionDate: &shot, Rating100: &rating,
		TagIDs:       []string{tag},
		CustomFields: &CustomFieldsUpdate{Full: map[string]any{"checked": true}}}); err != nil {
		t.Fatal(err)
	}
	got, _, _ := c.FindScene(ctx, scene.ID)
	if got.ProductionDate != shot || got.Rating100 == nil || *got.Rating100 != 70 ||
		len(got.Tags) != 1 || got.CustomFields["checked"] != float64(1) {
		t.Fatalf("after update: %+v", got)
	}

	if err := c.UpdateScene(ctx, SceneUpdate{ID: scene.ID, TagIDs: []string{}}); err != nil {
		t.Fatal(err)
	}
	if err := c.ClearSceneFields(ctx, scene.ID, "production_date", "rating100", "custom_fields"); err != nil {
		t.Fatal(err)
	}
	got, _, _ = c.FindScene(ctx, scene.ID)
	if got.ProductionDate != "" || got.Rating100 != nil || len(got.Tags) != 0 || len(got.CustomFields) != 0 {
		t.Errorf("after clear: %+v", got)
	}
}

func TestRigFixturesDecode(t *testing.T) {
	c := rig(t)
	s := sceneByPath(t, c, "/media/captioned.mp4")
	if len(s.Captions) != 1 || s.Captions[0].LanguageCode != "en" {
		t.Errorf("captions = %+v", s.Captions)
	}
	if !s.Interactive {
		t.Error("the funscript did not make the scene interactive")
	}
	multi := sceneByPath(t, c, "multifile-take")
	if len(multi.Files) != 2 {
		t.Errorf("multi-file scene has %d files", len(multi.Files))
	}
}

func TestRigDuplicatesAndCriteria(t *testing.T) {
	c, ctx := rig(t), context.Background()
	groups, err := c.FindDuplicateScenes(ctx, 0, -1, nil)
	if err != nil || len(groups) != 1 || len(groups[0]) != 2 {
		t.Fatalf("duplicates = %d groups, %v", len(groups), err)
	}
	groups, err = c.FindDuplicateScenes(ctx, 0, -1, &SceneFilter{PathContains: "multifile"})
	if err != nil || len(groups) != 0 {
		t.Errorf("duplicates within multifile = %d groups, %v", len(groups), err)
	}

	scenes, _, err := c.FindScenes(ctx, SceneFilter{Criteria: map[string]any{"interactive": true}}, 1, 10)
	if err != nil || len(scenes) != 1 || scenes[0].Files[0].Basename != "captioned.mp4" {
		t.Errorf("interactive scenes = %+v, %v", scenes, err)
	}
	wide, _, err := c.FindScenes(ctx, SceneFilter{Resolution: "STANDARD_HD"}, 1, 10)
	if err != nil || len(wide) != 1 {
		t.Errorf("720p scenes = %d, %v", len(wide), err)
	}
}

func TestRigBulkTags(t *testing.T) {
	c, ctx := rig(t), context.Background()
	scene := sceneByPath(t, c, "/media/wide-720p.mp4")
	a, _ := c.CreateTag(ctx, unique("rig bulk a"))
	b, _ := c.CreateTag(ctx, unique("rig bulk b"))
	t.Cleanup(func() { _ = c.DeleteTags(ctx, a, b) })

	if err := c.AddSceneTags(ctx, []string{a, b}, scene.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveSceneTags(ctx, []string{a}, scene.ID); err != nil {
		t.Fatal(err)
	}
	got, _, _ := c.FindScene(ctx, scene.ID)
	want := append(scene.TagIDs(), b)
	ids := got.TagIDs()
	slices.Sort(want)
	slices.Sort(ids)
	if !slices.Equal(ids, want) {
		t.Errorf("tags = %v, want %v", ids, want)
	}
	_ = c.RemoveSceneTags(ctx, []string{b}, scene.ID)
}

// A file appears in the writable library, a scan picks it up, and deleting
// the scene with DeleteFile removes it from disk.
func TestRigScanAndDeleteFromScratch(t *testing.T) {
	c, ctx := rig(t), context.Background()
	src, err := os.ReadFile("dev/media/captioned.mp4")
	if err != nil {
		t.Skipf("dev/media not here: %v", err)
	}
	name := unique("rig-scan")
	name = name[len("rig-scan "):] + ".mp4"
	host := filepath.Join("dev", "scratch", name)
	// Trailing bytes change the size, hence the oshash, so this is a new scene.
	if err := os.WriteFile(host, append(src, []byte("stash-go rig")...), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(host) })

	job, err := c.MetadataScan(ctx, ScanOptions{Paths: []string{"/scratch"}})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, c, job)
	file, found, err := c.FindFileByPath(ctx, "/scratch/"+name)
	if err != nil || !found {
		t.Fatalf("FindFileByPath: %v %v", found, err)
	}
	scene := sceneByPath(t, c, "/scratch/"+name)
	if scene.Files[0].ID != file.ID {
		t.Errorf("scene file %s, looked-up file %s", scene.Files[0].ID, file.ID)
	}

	if err := c.DeleteScene(ctx, scene.ID, DeleteOptions{DeleteFile: true, DeleteGenerated: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(host); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file still on disk after DeleteFile: %v", err)
	}
	if _, found, _ := c.FindScene(ctx, scene.ID); found {
		t.Error("scene still there")
	}
}

func TestRigSceneMarkers(t *testing.T) {
	c, ctx := rig(t), context.Background()
	scene := sceneByPath(t, c, "/media/wide-720p.mp4")
	primary, _ := c.CreateTag(ctx, unique("rig marker primary"))
	extra, _ := c.CreateTag(ctx, unique("rig marker extra"))
	t.Cleanup(func() { _ = c.DeleteTags(ctx, primary, extra) })

	end := 3.0
	id, err := c.CreateSceneMarker(ctx, SceneMarkerInput{SceneID: scene.ID, Title: "rig intro", Seconds: 1, EndSeconds: &end, PrimaryTagID: primary})
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.CreateSceneMarker(ctx, SceneMarkerInput{SceneID: scene.ID, Title: "rig intro", Seconds: 4, PrimaryTagID: primary})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// One by one: a plural delete naming a missing id deletes nothing.
		_ = c.DeleteSceneMarker(ctx, id)
		_ = c.DeleteSceneMarker(ctx, second)
	})

	m, found, err := c.FindSceneMarker(ctx, id)
	if err != nil || !found || m.Scene.ID != scene.ID || m.EndSeconds == nil || *m.EndSeconds != 3 || m.PrimaryTag.ID != primary {
		t.Fatalf("marker = %+v, %v, %v", m, found, err)
	}
	if err := c.AddSceneMarkerTags(ctx, []string{extra}, id, second); err != nil {
		t.Fatal(err)
	}
	if err := c.ClearSceneMarkerFields(ctx, id, "end_seconds"); err != nil {
		t.Fatal(err)
	}
	title := "rig renamed"
	if err := c.UpdateSceneMarker(ctx, SceneMarkerUpdate{ID: second, Title: &title}); err != nil {
		t.Fatal(err)
	}
	found2, err := c.FindAllSceneMarkers(ctx, SceneMarkerFilter{SceneIDs: []string{scene.ID}, TagIDs: []string{primary}}, nil)
	if err != nil || len(found2) != 2 {
		t.Fatalf("markers on scene with the primary tag = %d, %v", len(found2), err)
	}
	for _, m := range found2 {
		if len(m.Tags) != 1 || m.Tags[0].ID != extra {
			t.Errorf("marker %s tags = %+v", m.ID, m.Tags)
		}
		if m.ID == id && m.EndSeconds != nil {
			t.Errorf("end_seconds not cleared: %v", *m.EndSeconds)
		}
		if m.ID == second && m.Title != title {
			t.Errorf("title = %q", m.Title)
		}
	}
	byTag, err := c.SceneMarkerTags(ctx, scene.ID)
	if err != nil {
		t.Fatal(err)
	}
	var mine int
	for _, g := range byTag {
		if g.Tag.ID == primary {
			mine = len(g.Markers)
		}
	}
	if mine != 2 {
		t.Errorf("SceneMarkerTags gave %d markers under the primary tag", mine)
	}
	strs, err := c.MarkerStrings(ctx, "rig", "")
	if err != nil || len(strs) == 0 {
		t.Errorf("MarkerStrings = %+v, %v", strs, err)
	}
	if _, err := c.MarkerWall(ctx, "rig"); err != nil {
		t.Errorf("MarkerWall: %v", err)
	}
	if err := c.DeleteSceneMarker(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := c.FindSceneMarker(ctx, id); found {
		t.Error("marker still there after delete")
	}
}

func TestRigGroups(t *testing.T) {
	c, ctx := rig(t), context.Background()
	scene := sceneByPath(t, c, "/media/dupe-source.mp4")
	tag, _ := c.CreateTag(ctx, unique("rig group tag"))
	t.Cleanup(func() { _ = c.DeleteTag(ctx, tag) })

	parent, err := c.CreateGroup(ctx, GroupInput{Name: unique("rig series"), Duration: 120, URLs: []string{"https://rig.test/g"},
		CustomFields: map[string]any{"season": 1}})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := c.CreateGroup(ctx, GroupInput{Name: unique("rig part a")})
	b, _ := c.CreateGroup(ctx, GroupInput{Name: unique("rig part b")})
	t.Cleanup(func() { _ = c.DeleteGroups(ctx, parent, a, b) })

	desc := "first"
	if err := c.AddGroupSubGroups(ctx, parent, []GroupRelation{{GroupID: a, Description: &desc}, {GroupID: b}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.ReorderSubGroups(ctx, parent, []string{b}, a, false); err != nil {
		t.Fatal(err)
	}
	g, _, err := c.FindGroup(ctx, parent)
	if err != nil || len(g.SubGroups) != 2 || g.SubGroups[0].Group.ID != b || g.SubGroups[1].Description != "first" {
		t.Fatalf("sub-groups = %+v, %v", g.SubGroups, err)
	}
	if err := c.RemoveGroupSubGroups(ctx, parent, b); err != nil {
		t.Fatal(err)
	}

	index := 2
	if err := c.UpdateScene(ctx, SceneUpdate{ID: scene.ID, Groups: []SceneGroupInput{{GroupID: parent, SceneIndex: &index}}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.ClearSceneFields(ctx, scene.ID, "groups") })
	s, _, _ := c.FindScene(ctx, scene.ID)
	if len(s.Groups) != 1 || s.Groups[0].Group.ID != parent || s.Groups[0].SceneIndex == nil || *s.Groups[0].SceneIndex != 2 {
		t.Errorf("scene groups = %+v", s.Groups)
	}

	if err := c.AddGroupTags(ctx, []string{tag}, parent, a); err != nil {
		t.Fatal(err)
	}
	if err := c.ClearGroupFields(ctx, parent, "duration", "urls", "custom_fields"); err != nil {
		t.Fatal(err)
	}
	g, _, _ = c.FindGroup(ctx, parent)
	if g.Duration != nil || len(g.URLs) != 0 || len(g.CustomFields) != 0 || len(g.Tags) != 1 || len(g.SubGroups) != 1 || g.SceneCount != 1 {
		t.Errorf("group = %+v", g)
	}
	all, err := c.FindAllGroups(ctx, GroupFilter{NameContains: "rig part"}, nil)
	if err != nil || len(all) != 2 {
		t.Errorf("FindAllGroups = %d, %v", len(all), err)
	}
}

func TestRigImages(t *testing.T) {
	c, ctx := rig(t), context.Background()
	all, err := c.FindAllImages(ctx, ImageFilter{}, nil)
	if err != nil || len(all) != 7 {
		t.Fatalf("images = %d, %v", len(all), err)
	}
	totals, err := c.ImagesTotals(ctx, ImageFilter{PathContains: "/media/images/"})
	if err != nil || totals.Count != 2 || totals.Filesize <= 0 {
		t.Errorf("totals = %+v, %v", totals, err)
	}
	loose, _, err := c.FindImages(ctx, ImageFilter{PathContains: "/media/images/"}, 1, 10)
	if err != nil || len(loose) != 2 {
		t.Fatalf("loose images = %d, %v", len(loose), err)
	}
	img := loose[0]
	if len(img.Files) != 1 || img.Files[0].Width != 64 || img.Paths.Image == "" {
		t.Errorf("image = %+v", img)
	}
	if md5, ok := img.Files[0].Fingerprint("md5"); ok {
		if byHash, found, err := c.FindImageByChecksum(ctx, md5); err != nil || !found || byHash.ID != img.ID {
			t.Errorf("FindImageByChecksum = %v, %v", found, err)
		}
	}

	tag, _ := c.CreateTag(ctx, unique("rig image tag"))
	t.Cleanup(func() {
		_ = c.ClearImageFields(ctx, img.ID, "title", "rating100", "tag_ids", "custom_fields")
		_, _ = c.ResetImageO(ctx, img.ID)
		_ = c.SetImagesOrganized(ctx, false, loose[0].ID, loose[1].ID)
		_ = c.DeleteTag(ctx, tag)
	})
	title, rating := "rig image", 40
	if err := c.UpdateImage(ctx, ImageUpdate{ID: img.ID, Title: &title, Rating100: &rating,
		CustomFields: &CustomFieldsUpdate{Partial: map[string]any{"k": "v"}}}); err != nil {
		t.Fatal(err)
	}
	if err := c.AddImageTags(ctx, []string{tag}, loose[0].ID, loose[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := c.SetImagesOrganized(ctx, true, loose[0].ID, loose[1].ID); err != nil {
		t.Fatal(err)
	}
	if n, err := c.IncrementImageO(ctx, img.ID); err != nil || n != 1 {
		t.Errorf("IncrementImageO = %d, %v", n, err)
	}
	got, _, _ := c.FindImage(ctx, img.ID)
	if got.Title != title || got.Rating100 == nil || len(got.Tags) != 1 || !got.Organized || got.CustomFields["k"] != "v" {
		t.Errorf("after update: %+v", got)
	}
	if err := c.ClearImageFields(ctx, img.ID, "rating100", "tag_ids"); err != nil {
		t.Fatal(err)
	}
	got, _, _ = c.FindImage(ctx, img.ID)
	if got.Rating100 != nil || len(got.Tags) != 0 {
		t.Errorf("after clear: rating %v, tags %v", got.Rating100, got.Tags)
	}
}

func TestRigGalleries(t *testing.T) {
	c, ctx := rig(t), context.Background()
	zips, _, err := c.FindGalleries(ctx, GalleryFilter{PathContains: "gallery-zip"}, 1, 10)
	if err != nil || len(zips) != 1 || zips[0].ImageCount != 2 || len(zips[0].Files) != 1 {
		t.Fatalf("zip gallery = %+v, %v", zips, err)
	}
	pages, _, err := c.FindImages(ctx, ImageFilter{PathContains: "/media/gallery-folder/"}, 1, 10)
	if err != nil || len(pages) != 3 {
		t.Fatalf("folder images = %d, %v", len(pages), err)
	}
	scene := sceneByPath(t, c, "/media/captioned.mp4")
	id, ch := rigBuildGallery(t, c, scene.ID, pages)
	rigCheckGallery(t, c, id, scene.ID, pages[2].ID)
	rigTrimGallery(t, c, id, ch, pages[0].ID)

	if err := c.DeleteGalleries(ctx, []string{id}, DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := c.FindGallery(ctx, id); found {
		t.Error("gallery still there")
	}
	if left, _ := c.ImagesTotals(ctx, ImageFilter{PathContains: "/media/gallery-folder/"}); left.Count != 3 {
		t.Errorf("deleting a hand-made gallery took its images: %d left", left.Count)
	}
}

func rigBuildGallery(t *testing.T, c *Client, sceneID string, pages []Image) (id, chapter string) {
	t.Helper()
	ctx := context.Background()
	id, err := c.CreateGallery(ctx, GalleryInput{Title: unique("rig gallery"), SceneIDs: []string{sceneID},
		CustomFields: map[string]any{"made": "by hand"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteGalleries(ctx, []string{id}, DeleteOptions{}) })
	if err := c.AddGalleryImages(ctx, id, pages[0].ID, pages[1].ID, pages[2].ID); err != nil {
		t.Fatal(err)
	}
	if err := c.SetGalleryCover(ctx, id, pages[2].ID); err != nil {
		t.Fatal(err)
	}
	chapter, err = c.CreateGalleryChapter(ctx, id, "rig chapter", 2)
	if err != nil {
		t.Fatal(err)
	}
	three := 3
	if err := c.UpdateGalleryChapter(ctx, GalleryChapterUpdate{ID: chapter, ImageIndex: &three}); err != nil {
		t.Fatal(err)
	}
	return id, chapter
}

func rigCheckGallery(t *testing.T, c *Client, id, sceneID, coverID string) {
	t.Helper()
	ctx := context.Background()
	g, found, err := c.FindGallery(ctx, id)
	if err != nil || !found {
		t.Fatalf("FindGallery: %v %v", found, err)
	}
	if g.ImageCount != 3 || g.Cover == nil || g.Cover.ID != coverID || len(g.Chapters) != 1 || g.Chapters[0].ImageIndex != 3 ||
		len(g.Scenes) != 1 || g.CustomFields["made"] != "by hand" || len(g.Files) != 0 {
		t.Errorf("gallery = %+v", g)
	}
	if img, err := c.GalleryImage(ctx, id, 0); err != nil || img.ID == "" {
		t.Errorf("GalleryImage = %+v, %v", img, err)
	}
	s, _, _ := c.FindScene(ctx, sceneID)
	if len(s.Galleries) != 1 || s.Galleries[0].ID != id {
		t.Errorf("scene galleries = %+v", s.Galleries)
	}
}

func rigTrimGallery(t *testing.T, c *Client, id, chapter, imageID string) {
	t.Helper()
	ctx := context.Background()
	if err := c.RemoveGalleryImages(ctx, id, imageID); err != nil {
		t.Fatal(err)
	}
	if err := c.ResetGalleryCover(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteGalleryChapter(ctx, chapter); err != nil {
		t.Fatal(err)
	}
	if err := c.ClearGalleryFields(ctx, id, "scene_ids", "custom_fields"); err != nil {
		t.Fatal(err)
	}
	g, _, _ := c.FindGallery(ctx, id)
	if g.ImageCount != 2 || len(g.Chapters) != 0 || len(g.Scenes) != 0 || len(g.CustomFields) != 0 {
		t.Errorf("after removals: %+v", g)
	}
}

func TestRigSceneCreateAndScreenshot(t *testing.T) {
	c, ctx := rig(t), context.Background()
	id, err := c.CreateScene(ctx, SceneInput{Title: unique("rig created"), Details: "rig wall details", Date: "2026-03-04",
		CustomFields: map[string]any{"k": "v"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteScene(ctx, id, DeleteOptions{}) })
	s, found, err := c.FindScene(ctx, id)
	if err != nil || !found || s.Date != "2026-03-04" || len(s.Files) != 0 || s.CustomFields["k"] != "v" {
		t.Fatalf("created scene = %+v, %v, %v", s, found, err)
	}

	a := sceneByPath(t, c, "/media/dupe-source.mp4")
	b := sceneByPath(t, c, "/media/dupe-remux.mkv")
	t.Cleanup(func() {
		_ = c.UpdateScenes(ctx, SceneUpdate{ID: a.ID, Organized: &a.Organized}, SceneUpdate{ID: b.ID, Organized: &b.Organized})
	})
	yes := true
	if err := c.UpdateScenes(ctx, SceneUpdate{ID: a.ID, Organized: &yes}, SceneUpdate{ID: b.ID, Organized: &yes}); err != nil {
		t.Fatal(err)
	}
	for _, sid := range []string{a.ID, b.ID} {
		if got, _, _ := c.FindScene(ctx, sid); !got.Organized {
			t.Errorf("scene %s not organized", sid)
		}
	}

	at := 1.0
	job, err := c.GenerateSceneScreenshot(ctx, a.ID, &at)
	if err != nil || job == "" {
		t.Fatalf("GenerateSceneScreenshot = %q, %v", job, err)
	}
	waitJob(t, c, job)

	wall, err := c.SceneWall(ctx, "rig wall")
	if err != nil || len(wall) != 1 || wall[0].ID != id {
		t.Errorf("SceneWall = %d scenes, %v", len(wall), err)
	}
}

func TestRigSceneHistory(t *testing.T) {
	c, ctx := rig(t), context.Background()
	scene := sceneByPath(t, c, "/media/captioned.mp4")
	t.Cleanup(func() {
		_, _ = c.ResetSceneO(ctx, scene.ID)
		_, _ = c.ResetScenePlayCount(ctx, scene.ID)
		_ = c.ResetSceneActivity(ctx, scene.ID, true, true)
	})
	then := time.Date(2025, 6, 7, 8, 9, 10, 0, time.UTC)
	if h, err := c.AddSceneO(ctx, scene.ID, then); err != nil || h.Count != 1 {
		t.Fatalf("AddSceneO = %+v, %v", h, err)
	}
	if h, err := c.AddSceneO(ctx, scene.ID); err != nil || h.Count != 2 {
		t.Fatalf("AddSceneO now = %+v, %v", h, err)
	}
	if h, err := c.DeleteSceneO(ctx, scene.ID, then); err != nil || h.Count != 1 {
		t.Errorf("DeleteSceneO = %+v, %v", h, err)
	}
	plays, err := c.AddScenePlay(ctx, scene.ID, then, then.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(plays.Times) != 2 || plays.Times[0] <= plays.Times[1] {
		t.Errorf("play times %v are not newest first", plays.Times)
	}
	resume, played := 1.5, 2.0
	if err := c.SaveSceneActivity(ctx, scene.ID, &resume, &played); err != nil {
		t.Fatal(err)
	}
	s, _, _ := c.FindScene(ctx, scene.ID)
	if s.OCounter != 1 || len(s.OHistory) != 1 || s.PlayCount != 2 || len(s.PlayHistory) != 2 || s.ResumeTime != 1.5 || s.PlayDuration != 2 {
		t.Errorf("scene = o %d %v, plays %d %v, resume %v, duration %v", s.OCounter, s.OHistory, s.PlayCount, s.PlayHistory, s.ResumeTime, s.PlayDuration)
	}
	if err := c.ResetSceneActivity(ctx, scene.ID, true, false); err != nil {
		t.Fatal(err)
	}
	if n, err := c.ResetScenePlayCount(ctx, scene.ID); err != nil || n != 0 {
		t.Errorf("ResetScenePlayCount = %d, %v", n, err)
	}
	s, _, _ = c.FindScene(ctx, scene.ID)
	if s.ResumeTime != 0 || s.PlayDuration != 2 || s.PlayCount != 0 {
		t.Errorf("after resets: resume %v, duration %v, plays %d", s.ResumeTime, s.PlayDuration, s.PlayCount)
	}
}

func TestRigParseSceneFilenames(t *testing.T) {
	c, ctx := rig(t), context.Background()
	got, n, err := c.ParseSceneFilenames(ctx, "{title}-{}.mp4", FilenameParserOptions{CapitalizeTitle: true}, 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]bool{}
	for _, r := range got {
		titles[r.Title] = true
	}
	if n == 0 || !titles["Multifile"] && !titles["Dupe"] {
		t.Errorf("parsed %d: %+v", n, got)
	}
}

// builtin_autotag matches object names against paths, so a tag named after
// a word in a fixture's path comes back as a scraped tag.
func TestRigScrapeWithAutoTag(t *testing.T) {
	c, ctx := rig(t), context.Background()
	dupe, err := c.CreateTag(ctx, "dupe")
	if err != nil {
		t.Fatal(err)
	}
	gallery, err := c.CreateTag(ctx, "gallery")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteTags(ctx, dupe, gallery) })

	scene := sceneByPath(t, c, "/media/dupe-source.mp4")
	got, err := c.ScrapeSceneWith(ctx, "builtin_autotag", scene.ID)
	if err != nil || len(got) != 1 || !hasScrapedTag(got[0].Tags, dupe) {
		t.Errorf("ScrapeSceneWith = %+v, %v", got, err)
	}
	pages, _, _ := c.FindImages(ctx, ImageFilter{PathContains: "/media/gallery-folder/"}, 1, 1)
	imgs, err := c.ScrapeImageWith(ctx, "builtin_autotag", pages[0].ID)
	if err != nil || len(imgs) != 1 || !hasScrapedTag(imgs[0].Tags, gallery) {
		t.Errorf("ScrapeImageWith = %+v, %v", imgs, err)
	}
	zips, _, _ := c.FindGalleries(ctx, GalleryFilter{PathContains: "gallery-zip"}, 1, 1)
	gals, err := c.ScrapeGalleryWith(ctx, "builtin_autotag", zips[0].ID)
	if err != nil || len(gals) != 1 || !hasScrapedTag(gals[0].Tags, gallery) {
		t.Errorf("ScrapeGalleryWith = %+v, %v", gals, err)
	}
	scrapers, err := c.ListScrapers(ctx, ScrapesGalleries, ScrapesImages)
	if err != nil || len(scrapers) == 0 || scrapers[0].Gallery == nil {
		t.Errorf("ListScrapers = %+v, %v", scrapers, err)
	}
}

func hasScrapedTag(tags []ScrapedTag, id string) bool {
	for _, t := range tags {
		if t.StoredID == id {
			return true
		}
	}
	return false
}

func TestRigConfiguration(t *testing.T) {
	c, ctx := rig(t), context.Background()
	all, err := c.Configuration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	general, _ := all["general"].(map[string]any)
	if general["databasePath"] != "/data/stash.sqlite" {
		t.Errorf("general.databasePath = %v", general["databasePath"])
	}
	if _, leaked := general["apiKey"]; leaked {
		t.Error("Configuration returned the API key")
	}
	for _, section := range []string{"interface", "dlna", "scraping", "defaults", "ui", "plugins"} {
		if _, ok := all[section]; !ok {
			t.Errorf("Configuration lacks %s", section)
		}
	}

	dlna, err := c.DLNAConfig(ctx, "serverName")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.ConfigureDLNA(ctx, map[string]any{"serverName": dlna["serverName"]}) })
	if err := c.ConfigureDLNA(ctx, map[string]any{"serverName": "rig dlna"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.DLNAConfig(ctx, "serverName"); got["serverName"] != "rig dlna" {
		t.Errorf("serverName = %v", got["serverName"])
	}

	defaults, err := c.DefaultsConfig(ctx, "deleteFile")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.ConfigureDefaults(ctx, map[string]any{"deleteFile": defaults["deleteFile"]}) })
	if err := c.ConfigureDefaults(ctx, map[string]any{"deleteFile": true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.DefaultsConfig(ctx, "deleteFile"); got["deleteFile"] != true {
		t.Errorf("deleteFile = %v", got["deleteFile"])
	}
	if _, err := c.ScrapingConfig(ctx, "scraperUserAgent"); err != nil {
		t.Error(err)
	}

	t.Cleanup(func() {
		ui, err := c.UIConfig(ctx)
		if err == nil {
			delete(ui, "rigKey")
			delete(ui, "rigNested")
			_ = c.ReplaceUIConfig(ctx, ui)
		}
	})
	if err := c.MergeUIConfig(ctx, map[string]any{"rigKey": "on"}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetUISetting(ctx, "rigNested.flag", true); err != nil {
		t.Fatal(err)
	}
	ui, _ := c.UIConfig(ctx)
	nested, _ := ui["rigNested"].(map[string]any)
	if ui["rigKey"] != "on" || nested["flag"] != true {
		t.Errorf("ui = %v", ui)
	}
	if err := c.SetUISetting(ctx, "rigKey", nil); err != nil {
		t.Fatal(err)
	}
	if ui, _ = c.UIConfig(ctx); ui["rigKey"] != nil {
		t.Errorf("rigKey = %v after setting nil", ui["rigKey"])
	} else if _, kept := ui["rigKey"]; !kept {
		t.Error("SetUISetting(nil) removed the key; the docs say it stores a null")
	}

	t.Cleanup(func() { _ = c.SetPluginSettings(ctx, "rig-plugin", map[string]any{}) })
	if err := c.SetPluginSettings(ctx, "rig-plugin", map[string]any{"level": 2}); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.PluginSettings(ctx, "rig-plugin"); got["level"] != float64(2) {
		t.Errorf("plugin settings = %v", got)
	}
	if _, err := c.PluginTasks(ctx); err != nil {
		t.Error(err)
	}
	dir, err := c.ListDirectory(ctx, "/media", "")
	if err != nil || !slices.Contains(dir.Directories, "/media/images") {
		t.Errorf("ListDirectory = %+v, %v", dir, err)
	}
}

func TestRigExportAndImport(t *testing.T) {
	c, ctx := rig(t), context.Background()
	tagID, found, err := c.FindTagIDByName(ctx, "rig tag")
	if err != nil || !found {
		t.Fatalf("seeded tag: %v %v", found, err)
	}
	scene := sceneByPath(t, c, "/media/wide-720p.mp4")
	var zipped bytes.Buffer
	name, n, err := c.DownloadExport(ctx, ExportSelection{Tags: ExportSet{IDs: []string{tagID}}, Scenes: ExportSet{IDs: []string{scene.ID}}, IncludeDependencies: true}, &zipped)
	if err != nil || n == 0 || !strings.HasSuffix(name, ".zip") {
		t.Fatalf("DownloadExport = %q, %d, %v", name, n, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipped.Bytes()), int64(zipped.Len()))
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, f := range zr.File {
		kinds[strings.SplitN(f.Name, "/", 2)[0]] = true
	}
	for _, k := range []string{"tags", "scenes", "performers", "studios"} {
		if !kinds[k] {
			t.Errorf("export has no %s/: %v", k, kinds)
		}
	}

	job, err := c.ImportObjects(ctx, bytes.NewReader(zipped.Bytes()), name, ImportDuplicatesIgnore, ImportMissingRefsFail)
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, c, job)
	if tags, _, _ := c.FindTags(ctx, TagFilter{NameContains: "rig tag"}, 1, 10); len(tags) != 1 {
		t.Errorf("after re-import there are %d tags named rig tag", len(tags))
	}

	job, err = c.MetadataExport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, c, job)
}

func TestRigSubscriptions(t *testing.T) {
	c := rig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	type seen struct {
		jobs  []string
		scans int
		logs  int
	}
	var mu sync.Mutex
	var s seen
	done := make(chan error, 3)
	watching := make(chan struct{}, 3)
	go func() {
		watching <- struct{}{}
		done <- c.WatchJobs(ctx, func(u JobUpdate) error {
			mu.Lock()
			s.jobs = append(s.jobs, u.Type)
			mu.Unlock()
			return nil
		})
	}()
	go func() {
		watching <- struct{}{}
		done <- c.WatchScanComplete(ctx, func() error { mu.Lock(); s.scans++; mu.Unlock(); return nil })
	}()
	go func() {
		watching <- struct{}{}
		done <- c.WatchLogs(ctx, func(e []LogEntry) error { mu.Lock(); s.logs += len(e); mu.Unlock(); return nil })
	}()
	for range 3 {
		<-watching
	}
	time.Sleep(500 * time.Millisecond) // let the three subscriptions register

	job, err := c.MetadataScan(context.Background(), ScanOptions{Paths: []string{"/scratch"}})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, c, job)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		ok := s.scans > 0 && slices.Contains(s.jobs, "ADD") && slices.Contains(s.jobs, "REMOVE") && s.logs > 0
		mu.Unlock()
		if ok {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	cancel()
	for range 3 {
		if err := <-done; err != nil {
			t.Errorf("watch ended with %v", err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if s.scans == 0 || !slices.Contains(s.jobs, "ADD") || !slices.Contains(s.jobs, "REMOVE") || s.logs == 0 {
		t.Errorf("saw jobs %v, %d scans, %d log entries", s.jobs, s.scans, s.logs)
	}
}

// A query Stash rejects arrives as *APIError with the validation code.
func TestRigRejectedQuery(t *testing.T) {
	c := rig(t)
	_, err := c.Execute(context.Background(), `{ findScene(id: "1") { id notAField } }`, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Errors[0].Extensions["code"] != "GRAPHQL_VALIDATION_FAILED" {
		t.Fatalf("err = %#v", err)
	}
}

func TestRigIdentifyWithServerDefaults(t *testing.T) {
	c, ctx := rig(t), context.Background()
	if err := c.ConfigureDefaults(ctx, map[string]any{"identify": map[string]any{
		"sources": []any{map[string]any{"source": map[string]any{"scraper_id": "builtin_autotag"}}}}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.ConfigureDefaults(ctx, map[string]any{"identify": map[string]any{"sources": []any{}}}) })
	scene := sceneByPath(t, c, "/media/captioned.mp4")
	job, err := c.MetadataIdentify(ctx, IdentifyOptions{SceneIDs: []string{scene.ID}})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, c, job)
}

func TestRigFingerprints(t *testing.T) {
	c, ctx := rig(t), context.Background()
	scene := sceneByPath(t, c, "/media/wide-720p.mp4")
	file := scene.Files[0]
	phash, _ := file.Fingerprint("phash")
	t.Cleanup(func() {
		_ = c.ClearFingerprints(ctx, file.ID, "rigtype")
		_ = c.SetFingerprints(ctx, file.ID, []Fingerprint{{Type: "phash", Value: phash}})
	})
	if err := c.SetFingerprints(ctx, file.ID, []Fingerprint{{Type: "rigtype", Value: "abc"}}); err != nil {
		t.Fatal(err)
	}
	got, _, _ := c.FindFile(ctx, file.ID)
	if v, ok := got.Fingerprint("rigtype"); !ok || v != "abc" {
		t.Errorf("rigtype = %q, %v", v, ok)
	}
	if _, ok := got.Fingerprint("oshash"); !ok {
		t.Error("setting one type dropped oshash")
	}
	if err := c.ClearFingerprints(ctx, file.ID, "rigtype"); err != nil {
		t.Fatal(err)
	}
	got, _, _ = c.FindFile(ctx, file.ID)
	if _, ok := got.Fingerprint("rigtype"); ok {
		t.Error("rigtype still there after ClearFingerprints")
	}
}

func TestRigMergeScenesWithAnEmptyList(t *testing.T) {
	c, ctx := rig(t), context.Background()
	tag, _ := c.CreateTag(ctx, unique("rig merge tag"))
	t.Cleanup(func() { _ = c.DeleteTag(ctx, tag) })
	dst, err := c.CreateScene(ctx, SceneInput{Title: unique("rig merge dst"), TagIDs: []string{tag}})
	if err != nil {
		t.Fatal(err)
	}
	src, err := c.CreateScene(ctx, SceneInput{Title: unique("rig merge src")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteScene(ctx, dst, DeleteOptions{}); _ = c.DeleteScene(ctx, src, DeleteOptions{}) })
	if err := c.MergeScenes(ctx, dst, []string{src}, &SceneUpdate{TagIDs: []string{}}, MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	got, _, _ := c.FindScene(ctx, dst)
	if len(got.Tags) != 0 {
		t.Errorf("destination tags = %+v, want none", got.Tags)
	}
	if _, found, _ := c.FindScene(ctx, src); found {
		t.Error("source scene survived the merge")
	}
}

func TestRigFindSceneMarkerMissing(t *testing.T) {
	c := rig(t)
	if m, found, err := c.FindSceneMarker(context.Background(), "999999"); err != nil || found || m != nil {
		t.Fatalf("got %v, %v, %v", m, found, err)
	}
}

func TestRigCreatePerformerFromScrapedGender(t *testing.T) {
	c, ctx := rig(t), context.Background()
	id, err := c.CreatePerformerFrom(ctx, ScrapedPerformer{Name: unique("rig scraped"), Gender: "Female"}.Input(""))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeletePerformer(ctx, id) })
	if p, _, _ := c.FindPerformer(ctx, id); p.Gender != "FEMALE" {
		t.Errorf("gender = %q", p.Gender)
	}
}

func TestRigDateBoundsAreExclusive(t *testing.T) {
	c, ctx := rig(t), context.Background()
	var ids []string
	for _, d := range []string{"2001-02-03", "2001-02-04", "2001-02-05"} {
		id, err := c.CreateScene(ctx, SceneInput{Title: unique("rig date " + d), Date: d})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	t.Cleanup(func() {
		for _, id := range ids {
			_ = c.DeleteScene(ctx, id, DeleteOptions{})
		}
	})
	got, _, err := c.FindScenes(ctx, SceneFilter{DateAfter: "2001-02-03", DateBefore: "2001-02-05"}, 1, 10)
	if err != nil || len(got) != 1 || got[0].Date != "2001-02-04" {
		t.Errorf("between the bounds: %+v, %v", got, err)
	}
}

func TestRigFetchWithARejectedSession(t *testing.T) {
	c := rig(t)
	stale := NewClient(os.Getenv("STASH_URL"), WithCookie(&http.Cookie{Name: "session", Value: "expired"}))
	scene := sceneByPath(t, c, "/media/captioned.mp4")
	var out bytes.Buffer
	_, _, err := stale.Fetch(context.Background(), "/scene/"+scene.ID+"/screenshot", &out)
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != 401 || out.Len() != 0 {
		t.Fatalf("err = %v, wrote %d bytes", err, out.Len())
	}
}

func TestRigSavedSceneFilter(t *testing.T) {
	c, ctx := rig(t), context.Background()
	name := unique("rig saved")
	id, err := c.SaveSceneFilter(ctx, name, SceneFilter{TagNames: []string{"rig tag"}}, &FindFilter{Sort: "date", Direction: "DESC", PerPage: 60})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DestroySavedFilter(ctx, id) })
	if _, err := c.SaveSceneFilter(ctx, name, SceneFilter{TagNames: []string{"rig tag"}}, nil); err != nil {
		t.Fatal(err)
	}
	f, found, err := c.FindSavedFilter(ctx, id)
	if err != nil || !found {
		t.Fatalf("FindSavedFilter: %v %v", found, err)
	}
	if f.FindFilter == nil || f.FindFilter.Sort != "date" || f.FindFilter.PerPage != 60 {
		t.Errorf("find filter after re-save = %+v", f.FindFilter)
	}
	b, _ := json.Marshal(f.ObjectFilter["tags"])
	if !strings.Contains(string(b), `"label":"rig tag"`) {
		t.Errorf("tags criterion = %s", b)
	}
}

func TestRigRenameFileInPlace(t *testing.T) {
	c, ctx := rig(t), context.Background()
	src, err := os.ReadFile("dev/media/captioned.mp4")
	if err != nil {
		t.Skipf("dev/media not here: %v", err)
	}
	base := strings.ReplaceAll(unique("rig-rename"), " ", "-")
	oldHost := filepath.Join("dev", "scratch", base+".mp4")
	newHost := filepath.Join("dev", "scratch", base+"-renamed.mp4")
	if err := os.WriteFile(oldHost, append(src, []byte("stash-go rename")...), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(oldHost); _ = os.Remove(newHost) })
	job, err := c.MetadataScan(ctx, ScanOptions{Paths: []string{"/scratch"}})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, c, job)
	file, found, err := c.FindFileByPath(ctx, "/scratch/"+base+".mp4")
	if err != nil || !found {
		t.Fatalf("FindFileByPath: %v %v", found, err)
	}
	scene := sceneByPath(t, c, "/scratch/"+base+".mp4")
	t.Cleanup(func() { _ = c.DeleteScene(ctx, scene.ID, DeleteOptions{DeleteFile: true, DeleteGenerated: true}) })

	if err := c.MoveFiles(ctx, []string{file.ID}, MoveTarget{Basename: base + "-renamed.mp4"}); err != nil {
		t.Fatal(err)
	}
	got, _, _ := c.FindFile(ctx, file.ID)
	if got.Path != "/scratch/"+base+"-renamed.mp4" {
		t.Errorf("path after rename = %q", got.Path)
	}
	if _, err := os.Stat(newHost); err != nil {
		t.Errorf("renamed file not on disk: %v", err)
	}
}

func TestRigLookups(t *testing.T) {
	c, ctx := rig(t), context.Background()
	a, b := sceneByPath(t, c, "/media/captioned.mp4"), sceneByPath(t, c, "/media/dupe-source.mp4")
	oshash := func(s Scene) string {
		for _, fp := range s.Files[0].Fingerprints {
			if fp.Type == "oshash" {
				return fp.Value
			}
		}
		t.Fatalf("scene %s has no oshash", s.ID)
		return ""
	}
	got, err := c.FindScenesByOSHash(ctx, []string{oshash(a), oshash(b), "0000000000000000"}, SceneFields)
	if err != nil || len(got) != 2 || got[oshash(a)].ID != a.ID || got[oshash(b)].Files[0].Path != b.Files[0].Path {
		t.Errorf("by oshash: %d scenes, %v", len(got), err)
	}

	const box = "https://box.test/graphql"
	idA, idB := unique("a"), unique("b")
	if err := c.SetSceneStashIDs(ctx, a.ID, []StashID{{Endpoint: box, ID: idA}, {Endpoint: "https://other.test/graphql", ID: idB}}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSceneStashIDs(ctx, b.ID, []StashID{{Endpoint: "https://other.test/graphql", ID: idA}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.SetSceneStashIDs(ctx, a.ID, a.StashIDs)
		_ = c.SetSceneStashIDs(ctx, b.ID, b.StashIDs)
	})
	for endpoint, want := range map[string][3]int{box: {1, 0, 1}, "": {2, 1, 2}} {
		got, err := c.FindScenesByStashID(ctx, endpoint, []string{idA, idB, "none"}, "id")
		if err != nil || len(got[idA]) != want[0] || len(got[idB]) != want[1] || len(got) != want[2] {
			t.Errorf("by stash id under %q: %v, %v", endpoint, got, err)
		}
	}
}

func TestRigFindStudioIDByStashID(t *testing.T) {
	c, ctx := rig(t), context.Background()
	const box = "https://box.test/graphql"
	stashID := unique("studio")
	id, err := c.CreateStudioFrom(ctx, StudioInput{Name: unique("Rig studio"), StashIDs: []StashID{{Endpoint: box, ID: stashID}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteStudio(ctx, id) })
	for _, endpoint := range []string{box, ""} {
		if got, found, err := c.FindStudioIDByStashID(ctx, endpoint, stashID); err != nil || !found || got != id {
			t.Errorf("under %q: %q, %v, %v; want %s", endpoint, got, found, err, id)
		}
	}
	if _, found, err := c.FindStudioIDByStashID(ctx, "https://other.test/graphql", stashID); err != nil || found {
		t.Errorf("under another endpoint: %v, %v", found, err)
	}
}

// The zero rules create nothing; with CreateMissing the same run may. The
// built-in auto-tag scraper finds only what exists, so that is what it can show.
func TestRigIdentifyWithRules(t *testing.T) {
	c, ctx := rig(t), context.Background()
	scene := sceneByPath(t, c, "/media/captioned.mp4")
	tag, err := c.CreateTag(ctx, "captioned")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ids := []string{}
		for _, x := range scene.Tags {
			ids = append(ids, x.ID)
		}
		organized := scene.Organized
		_ = c.UpdateScene(ctx, SceneUpdate{ID: scene.ID, TagIDs: ids, Organized: &organized})
		_ = c.DeleteTag(ctx, tag)
	})
	run := func(rules IdentifyRules) Scene {
		t.Helper()
		job, err := c.MetadataIdentify(ctx, IdentifyOptions{Sources: []string{"builtin_autotag"}, SceneIDs: []string{scene.ID}, Rules: &rules})
		if err != nil {
			t.Fatal(err)
		}
		waitJob(t, c, job)
		return sceneByPath(t, c, "/media/captioned.mp4")
	}
	has := func(s Scene) bool {
		return slices.ContainsFunc(s.Tags, func(x Tag) bool { return x.ID == tag })
	}
	if s := run(IdentifyRules{Fields: []IdentifyField{{Field: "tags", Strategy: IdentifyIgnore}}, SetOrganized: true}); has(s) {
		t.Error("an ignored field was written")
	}
	if s := run(IdentifyRules{SetOrganized: true}); !has(s) || !s.Organized {
		t.Errorf("tags %v, organized %v", s.Tags, s.Organized)
	}
}
