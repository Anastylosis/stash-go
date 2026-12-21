//go:build integration_rw

package stash

import (
	"archive/zip"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The calls that delete, merge or move, run on files made for the test.

func rigScan(t *testing.T, c *Client) {
	t.Helper()
	job, err := c.MetadataScan(context.Background(), ScanOptions{Paths: []string{"/scratch"}})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, c, job)
}

func rigName(prefix string) string { return strings.ReplaceAll(unique(prefix), " ", "-") }

func rigHost(name string) string { return filepath.Join("dev", "scratch", name) }

func onDisk(name string) bool {
	_, err := os.Stat(rigHost(name))
	return !errors.Is(err, os.ErrNotExist)
}

// rigVideos puts a new video under each name in /scratch, scans them and
// returns their scenes. Whatever is left of them goes when the test ends.
func rigVideos(t *testing.T, c *Client, names ...string) []Scene {
	t.Helper()
	src, err := os.ReadFile("dev/media/captioned.mp4")
	if err != nil {
		t.Skipf("dev/media not here: %v", err)
	}
	ctx := context.Background()
	for _, name := range names {
		// Trailing bytes give each its own oshash.
		if err := os.WriteFile(rigHost(name), append(slices.Clone(src), name...), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if s, _, _ := c.FindScenes(ctx, SceneFilter{PathContains: name}, 1, 5); len(s) == 1 {
				_ = c.DeleteScene(ctx, s[0].ID, DeleteOptions{DeleteGenerated: true, DestroyFileEntry: true})
			}
			_ = os.Remove(rigHost(name))
		})
	}
	rigScan(t, c)
	out := make([]Scene, len(names))
	for i, name := range names {
		out[i] = sceneByPath(t, c, "/scratch/"+name)
	}
	return out
}

func TestRigContainsIsLiteral(t *testing.T) {
	c, ctx := rig(t), context.Background()
	base := rigName("rig-lit")
	rigVideos(t, c, base+"_a.mp4", base+"-a.mp4")
	for in, want := range map[string]int{base + "_a": 1, base + "-a": 1, base + "%a": 0, strings.ToUpper(base) + "_A": 1, base: 2, `"`: 0} {
		if _, n, err := c.FindScenes(ctx, SceneFilter{PathContains: in}, 1, 5); err != nil || n != want {
			t.Errorf("PathContains %q: %d scenes, %v; want %d", in, n, err, want)
		}
	}

	name := unique("rig_tag 100%")
	tag, err := c.CreateTagFrom(ctx, TagInput{Name: name, Aliases: []string{name + "_alias"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteTag(ctx, tag) })
	for _, f := range []TagFilter{{NameContains: name}, {AliasContains: name + "_alias"}} {
		if _, n, err := c.FindTags(ctx, f, 1, 5); err != nil || n != 1 {
			t.Errorf("%+v: %d tags, %v", f, n, err)
		}
	}
	if _, n, err := c.FindTags(ctx, TagFilter{NameContains: strings.Replace(name, "_", "-", 1)}, 1, 5); err != nil || n != 0 {
		t.Errorf("a wildcard matched: %d tags, %v", n, err)
	}
}

func TestRigUnionMergeKeepsWhatTheSourceKnew(t *testing.T) {
	c, ctx := rig(t), context.Background()
	base := rigName("rig-merge")
	scenes := rigVideos(t, c, base+"-1.mp4", base+"-2.mp4")
	dst, src := scenes[0], scenes[1]
	group, err := c.CreateGroup(ctx, GroupInput{Name: unique("rig group")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteGroup(ctx, group) })
	date, index := "2020-01-02", 4
	if err := c.UpdateScene(ctx, SceneUpdate{ID: src.ID, ProductionDate: &date,
		Groups:       []SceneGroupInput{{GroupID: group, SceneIndex: &index}},
		CustomFields: &CustomFieldsUpdate{Partial: map[string]any{"from": "source", "n": 3}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddScenePlay(ctx, src.ID); err != nil {
		t.Fatal(err)
	}
	s, _, err := c.FindScene(ctx, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	values, _ := Union(dst, []Scene{*s}, DefaultUnionPolicy())
	if err := c.MergeScenes(ctx, dst.ID, []string{src.ID}, &values, MergeOptions{PlayHistory: true, OHistory: true}); err != nil {
		t.Fatal(err)
	}
	got, _, err := c.FindScene(ctx, dst.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ProductionDate != date || got.CustomFields["from"] != "source" || got.CustomFields["n"] != 3.0 {
		t.Errorf("production date %q, custom fields %v", got.ProductionDate, got.CustomFields)
	}
	if len(got.Groups) != 1 || got.Groups[0].SceneIndex == nil || *got.Groups[0].SceneIndex != index {
		t.Errorf("groups = %+v", got.Groups)
	}
	if len(got.Files) != 2 || got.PlayCount != 1 {
		t.Errorf("%d files, %d plays; want 2 and 1", len(got.Files), got.PlayCount)
	}
	if _, found, _ := c.FindScene(ctx, src.ID); found {
		t.Error("the source survived")
	}

	// The merged scene has two files: swap the primary, then delete the other.
	other := got.Files[1]
	if err := c.SetPrimaryFile(ctx, dst.ID, other.ID); err != nil {
		t.Fatal(err)
	}
	if got, _, _ = c.FindScene(ctx, dst.ID); got.Files[0].ID != other.ID {
		t.Errorf("primary file = %s, want %s", got.Files[0].ID, other.ID)
	}
	if err := c.DeleteFiles(ctx, other.ID); err == nil {
		t.Error("DeleteFiles: Stash deleted a primary file, which the docs say it refuses")
	}
	gone := got.Files[1]
	if err := c.DeleteFiles(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	if onDisk(filepath.Base(gone.Path)) || !onDisk(filepath.Base(other.Path)) {
		t.Error("DeleteFiles left the wrong file on disk")
	}
}

func TestRigAssignAndDestroyFiles(t *testing.T) {
	c, ctx := rig(t), context.Background()
	base := rigName("rig-assign")
	scenes := rigVideos(t, c, base+"-1.mp4", base+"-2.mp4", base+"-3.mp4")
	a, b, other := scenes[0], scenes[1], scenes[2]
	if err := c.MergeScenes(ctx, a.ID, []string{b.ID}, nil, MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	moved := b.Files[0]
	if err := c.AssignFile(ctx, other.ID, moved.ID); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := c.FindScene(ctx, other.ID); len(got.Files) != 2 {
		t.Errorf("%d files after AssignFile, want 2", len(got.Files))
	}
	if err := c.DestroyFiles(ctx, moved.ID); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := c.FindFile(ctx, moved.ID); found {
		t.Error("the file record survived DestroyFiles")
	}
	if !onDisk(base + "-2.mp4") {
		t.Error("DestroyFiles touched the disk")
	}

	if err := c.DeleteScenes(ctx, []string{a.ID, other.ID}, DeleteOptions{DeleteFile: true}); err != nil {
		t.Fatal(err)
	}
	if onDisk(base+"-1.mp4") || onDisk(base+"-3.mp4") {
		t.Error("DeleteFile left a file on disk")
	}
}

// What docs/usage.md says of the zero DeleteOptions.
func TestRigAScanBringsADeletedSceneBack(t *testing.T) {
	c, ctx := rig(t), context.Background()
	name := rigName("rig-back") + ".mp4"
	for _, opts := range []DeleteOptions{{}, {DestroyFileEntry: true}} {
		scene := rigVideos(t, c, name)[0]
		title := "mine"
		if err := c.UpdateScene(ctx, SceneUpdate{ID: scene.ID, Title: &title}); err != nil {
			t.Fatal(err)
		}
		if err := c.DeleteScene(ctx, scene.ID, opts); err != nil {
			t.Fatal(err)
		}
		_, kept, _ := c.FindFile(ctx, scene.Files[0].ID)
		if kept == opts.DestroyFileEntry {
			t.Errorf("%+v: file record kept = %v", opts, kept)
		}
		rigScan(t, c)
		if back := sceneByPath(t, c, "/scratch/"+name); back.ID == scene.ID || back.Title == title {
			t.Errorf("%+v: the scene came back as %s %q", opts, back.ID, back.Title)
		}
	}
}

func rigZip(t *testing.T, c *Client) (Gallery, []Image) {
	t.Helper()
	ctx := context.Background()
	name := rigName("rig-zip") + ".zip"
	f, err := os.Create(rigHost(name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Remove(rigHost(name))
		if job, err := c.MetadataClean(ctx, CleanOptions{Paths: []string{"/scratch"}}); err == nil {
			waitJob(t, c, job)
		}
	})
	zw := zip.NewWriter(f)
	for i, page := range []string{"a.png", "b.png"} {
		img := image.NewGray(image.Rect(0, 0, 16, 16))
		for p, ch := range []byte(name) {
			img.Set(p%16, p/16+4*i, color.Gray{Y: ch})
		}
		w, _ := zw.Create(page)
		_ = png.Encode(w, img)
	}
	if err := errors.Join(zw.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	rigScan(t, c)
	gs, n, err := c.FindGalleries(ctx, GalleryFilter{PathContains: name}, 1, 5)
	if err != nil || n != 1 {
		t.Fatalf("%d galleries, %v", n, err)
	}
	images, n, err := c.FindImages(ctx, ImageFilter{GalleryIDs: []string{gs[0].ID}}, 1, 5)
	if err != nil || n != 2 {
		t.Fatalf("%d images, %v", n, err)
	}
	return gs[0], images
}

// Stash deletes a zip gallery's images with it, whatever the options.
func TestRigDeletingAZipGalleryDeletesItsImages(t *testing.T) {
	c, ctx := rig(t), context.Background()
	g, images := rigZip(t, c)
	if err := c.DeleteGalleries(ctx, []string{g.ID}, DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, img := range images {
		if _, found, _ := c.FindImage(ctx, img.ID); found {
			t.Error("an image survived: the docs say it does not")
		}
	}
	if !onDisk(filepath.Base(g.Files[0].Path)) {
		t.Error("the zip is gone from disk")
	}
}

func TestRigCleanDryRunAndDeleteImages(t *testing.T) {
	c, ctx := rig(t), context.Background()
	g, images := rigZip(t, c)
	if err := os.Remove(rigHost(filepath.Base(g.Files[0].Path))); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []bool{true, false} {
		job, err := c.MetadataClean(ctx, CleanOptions{Paths: []string{"/scratch"}, DryRun: dry})
		if err != nil {
			t.Fatal(err)
		}
		waitJob(t, c, job)
		if _, found, _ := c.FindGallery(ctx, g.ID); found != dry {
			t.Errorf("dry run %v: gallery there = %v", dry, found)
		}
	}
	if _, found, _ := c.FindImage(ctx, images[0].ID); found {
		t.Error("an image outlived the clean")
	}

	_, images = rigZip(t, c)
	if err := c.DeleteImages(ctx, []string{images[0].ID, images[1].ID}, DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := c.FindImage(ctx, images[1].ID); found {
		t.Error("DeleteImages left an image")
	}
}

func TestRigMergeTagsAndPerformers(t *testing.T) {
	c, ctx := rig(t), context.Background()
	keepName, srcName := unique("rig keep"), unique("rig source")

	keep, err := c.CreatePerformer(ctx, keepName)
	if err != nil {
		t.Fatal(err)
	}
	src, err := c.CreatePerformer(ctx, srcName)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeletePerformer(ctx, keep); _ = c.DeletePerformer(ctx, src) })
	scene, err := c.CreateScene(ctx, SceneInput{Title: unique("rig merged"), PerformerIDs: []string{src}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteScene(ctx, scene, DeleteOptions{}) })
	country := "DE"
	if err := c.MergePerformers(ctx, keep, []string{src}, &PerformerUpdate{Name: &srcName, Country: &country}); err != nil {
		t.Fatal(err)
	}
	p, _, err := c.FindPerformer(ctx, keep)
	if err != nil || p.Name != srcName || p.Country != country {
		t.Errorf("merged performer = %+v, %v", p, err)
	}
	if s, _, _ := c.FindScene(ctx, scene); !slices.Equal(s.PerformerIDs(), []string{keep}) {
		t.Errorf("scene performers = %v, want %s", s.PerformerIDs(), keep)
	}

	keepTag, err := c.CreateTag(ctx, keepName)
	if err != nil {
		t.Fatal(err)
	}
	srcTag, err := c.CreateTag(ctx, srcName)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteTag(ctx, keepTag); _ = c.DeleteTag(ctx, srcTag) })
	if err := c.AddSceneTags(ctx, []string{srcTag}, scene); err != nil {
		t.Fatal(err)
	}
	if err := c.MergeTags(ctx, keepTag, []string{srcTag}, nil); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := c.FindScene(ctx, scene); !slices.Equal(s.TagIDs(), []string{keepTag}) {
		t.Errorf("scene tags = %v, want %s", s.TagIDs(), keepTag)
	}
}

func TestRigBackups(t *testing.T) {
	c, ctx := rig(t), context.Background()
	if _, err := c.BackupDatabase(ctx, BackupOptions{}); err != nil {
		t.Errorf("BackupDatabase: %v", err)
	}
	if _, err := c.AnonymiseDatabase(ctx); err != nil {
		t.Errorf("AnonymiseDatabase: %v", err)
	}
	dir := t.TempDir()
	m, err := c.DownloadVerifiedBackup(ctx, BackupOptions{}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(dir, m.File)); err != nil || fi.Size() != m.Bytes {
		t.Errorf("backup on disk: %v, %v", fi, err)
	}
}

// Stash migrates nothing on a database already at its version, but queues and
// finishes the job as it would a real one.
func TestRigMigrateWaitsForItsJob(t *testing.T) {
	if err := rig(t).Migrate(context.Background(), ""); err != nil {
		t.Errorf("Migrate: %v", err)
	}
}

func TestRigConfigureDefaultsReplacesASection(t *testing.T) {
	c, ctx := rig(t), context.Background()
	scan := func(m map[string]any) {
		t.Helper()
		if err := c.ConfigureDefaults(ctx, map[string]any{"scan": m}); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { scan(map[string]any{"rescan": false}) })
	scan(map[string]any{"scanGenerateCovers": true})
	scan(map[string]any{"rescan": true})
	data, err := c.Execute(ctx, `{ configuration { defaults { scan { rescan scanGenerateCovers } } } }`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"scanGenerateCovers":false`) {
		t.Errorf("%s: Stash merged the section, and the docs say it replaces it", data)
	}
}
