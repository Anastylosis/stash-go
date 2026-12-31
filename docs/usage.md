# Usage

```go
import "github.com/Anastylosis/stash-go"
```

The import path ends in `stash-go`; the package is `stash`. This guide goes by task and
does not name every call: [pkg.go.dev](https://pkg.go.dev/github.com/Anastylosis/stash-go) does.

**Connecting** · [the client](#connecting) · [inside a plugin](#inside-a-stash-plugin) · [your HTTP client](#bring-your-own-http-client) · [retrying](#retrying)

**Scenes** · [markers](#scene-markers) · [groups](#groups) · [images](#images) · [galleries](#galleries) · [reading](#reading-scenes) · [files and fingerprints](#files-and-fingerprints) · [filtering](#filtering) · [any criterion](#any-other-criterion) · [by date](#filtering-by-date) · [the whole library](#whole-library) · [writing](#writing-scenes) · [covers](#cover-images) · [clearing a field](#clearing-a-field) · [media URLs](#media-the-api-will-not-hand-over)

**People and places** · [tags, performers, studios](#tags-performers-and-studios) · [performer details](#performers-and-where-their-details-come-from) · [reading and changing](#reading-changing-and-removing-them) · [deleting and merging](#deleting-and-merging) · [deduplication and files](#deduplication-deletion-and-files) · [find by stash id](#find-by-stash-id-not-by-name) · [studios and tags](#studios-and-tags)

**Tasks and jobs** · [tasks](#tasks) · [the ones that write](#the-ones-that-write) · [stopping](#stopping)

**Stash-box** · [scraping a scene](#scraping-a-scene) · [scraping a stash-box](#scraping-a-stash-box)

**The rest** · [saved filters](#saved-filters) · [adding tags](#adding-tags-without-replacing-them) · [plugins and packages](#plugins-and-packages) · [interface settings](#interface-settings) · [backup](#backing-up-the-database) · [import and export](#import-and-export) · [scrapers](#scrapers) · [server settings](#server-settings-by-section) · [plugin settings and the whole configuration](#plugin-settings-and-the-whole-configuration) · [administering the server](#administering-the-server) · [following live](#following-the-server-live) · [which Stash](#which-stash-this-targets) · [your own queries](#queries-of-your-own) · [errors](#errors)

---

## Connecting

```go
c := stash.NewClient("http://localhost:9999", stash.WithAPIKey(key))

if err := c.Ping(ctx); err != nil {
    return fmt.Errorf("stash unreachable: %w", err)
}
```

Pass the server root; the `/graphql` endpoint URL works too and is not doubled.

`baseURL` is the server root — `/graphql` is appended. Omit `WithAPIKey` for an
instance with authentication disabled.

### Inside a Stash plugin

Stash hands a plugin process a session cookie in `server_connection`, and a
plugin has no API key unless the operator configured one:

```go
c := stash.NewClient(url, stash.WithCookie(cookie))
```

Pass both when you have both — the API key wins. Session cookies expire
mid-run, which on a long task fails partway through rather than at startup.

### Bring your own HTTP client

```go
c := stash.NewClient(url, stash.WithHTTPClient(myRetryingClient))
```

The default is a plain `http.Client` with a 30s timeout and **no retry**. If
your program already has a transport with backoff and pooling, pass it — the
library will not fight it.

Every call takes its context, so a deadline set there is a per-call timeout.
The default client's 30s caps it, though: to give one call longer than that,
pass a client with no `Timeout` and put a deadline on every context instead.

```go
c := stash.NewClient(url, stash.WithHTTPClient(&http.Client{}))
ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
defer cancel()
candidates, err := c.ScrapeMultiScenes(ctx, endpoint, batch)
```

### Retrying

The library never retries; `IsRetryable` says whether an error is worth
retrying unchanged:

```go
for attempt := 0; ; attempt++ {
    err = c.UpdateTag(ctx, update)
    if err == nil || !stash.IsRetryable(err) || ctx.Err() != nil || attempt == 4 {
        break
    }
    time.Sleep(time.Duration(attempt+1) * time.Second)
}
```

It is true for a timeout (including the HTTP client's own), HTTP 429, 502,
503 and 504, and Stash's SQLite answering `database is locked` — a write that
lost a race with another writer, which Stash already retries for a few
seconds itself before giving up. It is false for a cancelled context, for
GraphQL errors such as a constraint violation or an unknown field, and for any
other HTTP status. Stash's resolver errors carry no codes (only validation
and parse failures do), so the lock is recognised by its
message, in one place, here.

A timeout from the caller's own context is also reported retryable, because
Go reports it the same way as the HTTP client's; check `ctx.Err()` before
retrying, as above.

## Reading scenes

```go
scene, found, err := c.FindScene(ctx, "42")
```

`found` is false when no scene has that ID. That is not an error.

Every scene query returns the same selection set: the scene's own metadata
(`Title`, `Code`, `Details`, `Director`, `Date` — the release — and
`ProductionDate` — the shoot — `URLs`, `Rating100`, `Organized`, `OCounter`),
its `Tags`, `Performers`, `Studio`, `StashIDs`, `Galleries` and `Captions`, its
`Groups` membership, the playback counters (`PlayCount`, `PlayDuration` and
`ResumeTime` in seconds, `LastPlayedAt`), `Interactive` and
`InteractiveSpeed` (a funscript beside the video), `CustomFields`, the record's
`CreatedAt`/`UpdatedAt`, and its files.

A tag, performer or studio reached through a scene carries only its id and
name (and a performer's gender, so a rule can skip credits without a lookup):
a page of scenes should not drag a full record along for each credit. The
dedicated queries fill the rest in. `CareerStart` and `CareerEnd` are strings
because Stash declares them so, though they hold years.

`Captions` lists the subtitle tracks Stash found beside the video. They are
read-only over GraphQL — Stash discovers them by scanning, so a caption cannot
be attached over the API, only written to disk and picked up by a scan.
`LanguageCode` is the bare subtag Stash parsed off the filename, so `clip.pt.srt`
gives `pt` and a regional tag like `clip.pt-BR.srt` is not a caption at all as
far as Stash is concerned.

`Groups` is the scene's membership of what Stash called movies before 0.28.
`SceneIndex` is its place within one, and is nil for a group that does not
order its scenes — nil rather than zero, because zero is a real index.

`scene.HasStashID()` reports whether stash-box metadata is attached.
`scene.TagIDs()` and `scene.PerformerIDs()` return the ids of its tags and
performers in order, as an empty non-nil slice when there are none.

### Files and fingerprints

`Scene.Files` carries the full video-file record — path, size, dimensions,
codecs, bitrate, frame rate and content hashes:

```go
if f := scene.PrimaryFile(); f != nil {
    fmt.Println(f.Path, f.Width, f.Height, f.Size)
    if hash, ok := f.Fingerprint("phash"); ok {
        // perceptual hash, for duplicate detection
    }
}
```

`PrimaryFile` is the first file, the one Stash treats as canonical; it returns
nil for a scene with no files. `Fingerprint` looks up a hash by type
(`"oshash"`, `"phash"`, `"md5"`).

`Tier` classes a file by its pixel dimensions rather than by Stash's
`resolution` label, which libraries get wrong (720x404 labelled HD, square
cover art labelled 8K). Bands are on the longer side, so 4K is not 1080-tier
and a portrait file counts by its height:

```go
if f.Tier() == stash.Tier1080 { // 1920 <= longer side < 2560
    // a genuine Full HD copy, not a 4K one
}
t := stash.TierOf(3840, 2160) // stash.Tier4K
```

A scene has more than one file when Stash has attached re-detected duplicates
to it, which is the case deduplication tools care about — see
[Deduplication, deletion and files](#deduplication-deletion-and-files).

`ParseFilename` reads date, title and performers out of a basename that
follows the convention `YYYY-MM-DD_Performers-Title_Resolution.ext` — Stash's
own scan-time parser doesn't handle multiple performers or a dashed title.
It reports `false`, not an error, for anything else:

```go
pf, ok := stash.ParseFilename("2024-12-15_Some.Performer-A.Long.Title_1080p.mp4")
// pf.Date == "2024-12-15", pf.Title == "A Long Title", pf.Performers == []string{"Some Performer"}
```

### Filtering by date

```go
has := false
undated, _, err := c.FindScenes(ctx, stash.SceneFilter{HasDate: &has}, 1, 100)

recent, _, err := c.FindScenes(ctx,
    stash.SceneFilter{DateAfter: "2009-01-01", DateBefore: "2010-01-01"}, 1, 100)
```

`DateBefore` and `DateAfter` are exclusive at both ends, and combine into one
range — Stash takes a single date criterion, so sending them as two filters
would silently keep only the last. A scene with no date matches neither bound:
an absent date is not an early one. Bounds must be `2006-01-02` dates (anything else is an
error: Stash would compare it with the zero date), and `HasDate` cannot be
combined with them.

### Filtering

```go
scenes, total, err := c.FindScenes(ctx, stash.SceneFilter{
    StudioName:   "Example Studio",
    PathContains: "/archive/",
}, 1, 100)
```

Pages are 1-based, sorted by path so paging stays stable.

**Naming a performer or studio that does not exist is an error**, not an empty
page:

```go
_, _, err := c.FindScenes(ctx, stash.SceneFilter{PerformerName: "Typo"}, 1, 100)
if errors.Is(err, stash.ErrPerformerNotFound) {
    // a typo, not "nothing matched"
}
```

Stash itself answers a bad name with zero results and no error, which is why
this distinction is worth an extra lookup.

`TagNames` selects scenes carrying every one of the tags, `ExcludeTagNames`
scenes carrying none of them; both are resolved to ids first, and a tag name
that does not exist is an error for the same reason.

To mirror incrementally, keep the newest `updated_at` you have seen and ask
only for what changed since:

```go
changed, _, err := c.FindScenes(ctx, stash.SceneFilter{UpdatedAfter: since}, 1, 100)
```

`UpdatedAfter` is exclusive and takes an RFC 3339 timestamp — pass back an
`updated_at` the server returned. Stash stores these as text in its own time
zone and compares your value with them as text, so a value in another zone or
format would compare wrong; anything that is not RFC 3339 is refused. The
stamps are whole seconds in local time, so a second change within the newest
second you saw, or one in the hour repeated when clocks go back, is missed. Ask
from a little earlier (over an hour, around a clock change) and skip the ids
you already have.

To find scenes lacking stash-box metadata:

```go
no := false
scenes, _, err := c.FindScenes(ctx, stash.SceneFilter{HasStashID: &no}, 1, 100)
```

`StashIDEndpoint` narrows that to one stash-box, so `false` means "nothing from
this box", whatever other boxes have said. It does nothing without
`HasStashID`. An endpoint containing `'` is refused.

The rest of the scene filter:

```go
scenes, _, err := c.FindScenes(ctx, stash.SceneFilter{
    TitleContains:   "beach",
    Missing:         "date",      // Stash's is_missing names
    ResolutionBelow: "FULL_HD",   // or Resolution, ResolutionAbove: one of the three
    DurationMin:     300,         // whole seconds, inclusive
    DurationMax:     3600,
}, 1, 100)
```

`Missing` takes one of `title`, `code`, `details`, `director`, `date`, `url`,
`studio`, `performers`, `tags`, `stash_id`, `phash`, `cover`, `galleries` or
`group`. The resolution fields compare the video's smaller side with one of
Stash's bands (`STANDARD` is 480p, `FULL_HD` 1080p, `FOUR_K` 2160p);
`ResolutionBelow` and `ResolutionAbove` mean wholly outside the band.

### Any other criterion

The typed fields cover the common questions. Every other criterion Stash has
goes in `Criteria`, in Stash's own notation (the `SceneFilterType`,
`PerformerFilterType`, … input types of its schema). It exists on
`SceneFilter`, `PerformerFilter`, `StudioFilter`, `TagFilter`, `FileFilter` and
`FolderFilter`:

```go
scenes, _, err := c.FindScenes(ctx, stash.SceneFilter{
    StudioName: "Example",
    Criteria: map[string]any{
        "production_date": map[string]any{"value": "2020-01-01", "modifier": "GREATER_THAN"},
        "interactive":     true,
    },
}, 1, 100)

tags, _, err := c.FindTags(ctx, stash.TagFilter{Criteria: map[string]any{
    "scene_count": map[string]any{"value": 5, "modifier": "GREATER_THAN", "depth": -1},
}}, 1, 50)
```

`Criteria` is merged last, so a key there replaces the same key a typed field
produced. `SaveSceneFilter` cannot save it (see [Saved filters](#saved-filters)).

### Scenes with more than one file

```go
multi := true
scenes, total, err := c.FindScenes(ctx, stash.SceneFilter{MultiFile: &multi}, 1, 100)
```

Stash attaches a re-detected file to the scene that already holds its hash
rather than making a second scene, so these are the duplicates that never
became duplicates — invisible to `FindDuplicateScenes`, which compares scenes
to each other. `false` selects the ordinary single-file scenes; leaving it nil
asks about neither.

### Whole library

```go
scenes, err := c.FindAllScenes(ctx, stash.SceneFilter{}, func(fetched, total int) {
    fmt.Printf("\r%d/%d", fetched, total)
})
```

This is slow on a large instance — a library of tens of thousands of scenes is several minutes and
hundreds of requests. Pass a cancellable context; on cancellation you get what
was collected so far *and* the error, so partial work is not thrown away —
whether the context ends between two pages or during a request (then the error
wraps `context.Canceled` or `context.DeadlineExceeded`). Any other failing page
returns what came before it too.

When a pass reads only a few fields, ask for only those. Everything not
selected stays zero on the returned scenes, and the smaller payload makes large
pages affordable — about sixty requests for the same library:

```go
scenes, err := c.FindAllScenesSelecting(ctx, stash.SceneFilter{},
    `id title files { basename size }`, 1000, nil)
```

`FindScenesSelecting` is the single-page form, and `FindSceneSelecting` reads one
scene by id. As with any query, a field the
server lacks fails the whole request: with an older Stash, leave that field out.

The same paging, filtered and with progress, exists for the other lists:
`FindAllPerformers`, `FindAllStudios`, `FindAllTags`, `FindAllFiles` and
`FindAllFolders`. (`AllPerformers` is Stash's unpaged `allPerformers`, one
response for the whole list; Stash deprecates its studio and tag equivalents,
so stash-go has none.)

### Looking up many at once

```go
byHash, err := c.FindScenesByOSHash(ctx, hashes, stash.SceneFields)
byID, err := c.FindScenesByStashID(ctx, endpoint, ids, `id title`)
```

Both send 50 values to a request and return a map by the value asked for, without
those the library lacks. By hash, Stash gives one scene even if several hold the same
file; `FindScenesByMD5` does the same for MD5. By stash id you get every scene
that carries it, compared byte for byte; an empty endpoint matches any.

## Writing scenes

Only the fields you set are sent:

```go
title := "Corrected Title"
organized := true

err := c.UpdateScene(ctx, stash.SceneUpdate{
    ID:        scene.ID,
    Title:     &title,
    Organized: &organized,
})
```

Everything unset is left as it was. The pointer is what distinguishes "set this
to empty" (`&""`) from "do not touch this" (`nil`).

Settable: every field of Stash's `SceneUpdateInput` that is not deprecated —
`Title`, `Code`, `Details`, `Director`, `Date`, `ProductionDate`, `Rating100`,
`URLs`, `TagIDs`, `PerformerIDs`, `StudioID`, `GalleryIDs`, `Groups`,
`Organized`, `StashIDs`, `PrimaryFileID`, `CoverImage`, `PlayDuration` and
`CustomFields`. Play counts, o-counts and the resume point are not fields here
(Stash 0.32 accepts `resume_time` on a scene update and ignores it); they have
calls of their own — see [Plays and o-counts](#plays-and-o-counts).

The list fields (`URLs`, `TagIDs`, `PerformerIDs`, `GalleryIDs`, `Groups`,
`StashIDs`) **replace** what is there rather than adding to it, so union them
with the scene's current values first if that is what you mean. A nil list is
left alone; a non-nil empty one empties it — the same rule as every other
update type. `ClearSceneFields` empties fields by name instead.

### Creating scenes and updating many

```go
id, err := c.CreateScene(ctx, stash.SceneInput{Title: "Placeholder", Date: "2026-01-02"})
id, err = c.CreateScene(ctx, stash.SceneInput{FileIDs: []string{fileID}}) // around an existing file
err = c.UpdateScenes(ctx, stash.SceneUpdate{ID: a, Organized: &yes}, stash.SceneUpdate{ID: b, Organized: &yes})
job, err := c.GenerateSceneScreenshot(ctx, id, &at) // the cover from the frame at `at` seconds; nil: the default frame
```

Scenes normally come from scans; `CreateScene` makes one by hand, with no
files, or around files Stash already knows (the first becomes the primary;
a file is taken from another scene, unless it is that scene's primary).
`UpdateScenes` sends several updates in one request. `SceneWall` returns up to
80 random scenes whose details contain the query — what the UI's scene wall
shows; scenes without details never appear.

### Plays and o-counts

Stash keeps plays and o-counts as histories of timestamps; the counts are
their lengths.

```go
h, err := c.AddScenePlay(ctx, id)                 // one play, now
h, err = c.AddSceneO(ctx, id, when1, when2)       // two o's at given times
h, err = c.DeleteScenePlay(ctx, id)               // the latest play
_, err = c.ResetSceneO(ctx, id)                   // empty the o history
err = c.SaveSceneActivity(ctx, id, &resume, &watched) // resume point; add seconds watched
err = c.ResetSceneActivity(ctx, id, true, false)  // clear the resume point only
```

Each history call returns the new count and the recorded times, newest
first. A scene carries `PlayHistory` and `OHistory` (newest first too)
alongside `PlayCount`, `OCounter`, `ResumeTime` and `PlayDuration`.

### Stash's filename parser

```go
parsed, total, err := c.ParseSceneFilenames(ctx, "{date}.{performer}.{title}.{ext}",
    stash.FilenameParserOptions{WhitespaceCharacters: "._", CapitalizeTitle: true}, 1, 100)
```

This is the UI's "Scene Filename Parser": Stash matches the pattern against
each scene's filename and reports what each placeholder captured, plus the
ids of existing performers, studios, tags and groups a captured name matched.
It writes nothing — apply what you accept with `UpdateScene`. `{}` matches
anything and captures nothing. It is a different thing from `ParseFilename`,
which reads one fixed naming convention locally, without a server.

### Cover images

`CoverImage` takes a data URI you have already produced:

```go
img := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)
update.CoverImage = &img
```

The library will not fetch a URL for you — see [design.md](design.md).

## Scene markers

A marker is a moment (or, with `EndSeconds`, a span) in a scene, labelled by a
primary tag and optionally a title and more tags.

```go
end := 95.0
id, err := c.CreateSceneMarker(ctx, stash.SceneMarkerInput{
    SceneID: sceneID, Title: "Intro", Seconds: 12, EndSeconds: &end, PrimaryTagID: tagID,
})
markers, err := c.FindAllSceneMarkers(ctx, stash.SceneMarkerFilter{SceneIDs: []string{sceneID}}, nil)
err = c.ClearSceneMarkerFields(ctx, id, "end_seconds")      // a span back to a moment
err = c.AddSceneMarkerTags(ctx, []string{tagID}, markerIDs...)
err = c.DeleteSceneMarkers(ctx, markerIDs...)
```

`SceneMarkerUpdate` follows the update rule of every other type. A marker's
`Scene` carries only id and title, and `Stream`, `Preview` and `Screenshot`
are URLs for `Fetch` (the preview exists once generated). Scenes do not carry
their markers in `SceneFields`: a scene's markers are one `FindSceneMarkers`
away, and a page of scenes should not drag them along.

The bulk calls (`AddSceneMarkerTags`, `RemoveSceneMarkerTags`,
`SetSceneMarkersPrimaryTag`, `SetSceneMarkersTitle`) change many markers in
one request. `MarkerStrings` lists the distinct titles in use with their
counts, `SceneMarkerTags` groups one scene's markers by primary tag, and
`MarkerWall` returns up to 80 random markers whose title contains the query —
the UI's marker wall.

## Groups

Groups are what Stash called movies before 0.28: a named collection of scenes,
which can itself sit inside other groups.

```go
id, err := c.CreateGroup(ctx, stash.GroupInput{Name: "A Series", Duration: 5400, StudioID: studioID})
err = c.AddGroupSubGroups(ctx, id, []stash.GroupRelation{{GroupID: partOne}, {GroupID: partTwo}}, nil)
err = c.ReorderSubGroups(ctx, id, []string{partTwo}, partOne, false) // partTwo before partOne
err = c.UpdateScene(ctx, stash.SceneUpdate{ID: sceneID,
    Groups: []stash.SceneGroupInput{{GroupID: id, SceneIndex: &index}}})
groups, err := c.FindAllGroups(ctx, stash.GroupFilter{StudioIDs: []string{studioID}}, nil)
```

A scene joins a group through its own update; the group has no call for it.
`GroupUpdate`, `ClearGroupFields`, `AddGroupTags`/`RemoveGroupTags` and
`AddGroupURLs`/`RemoveGroupURLs` follow the same rules as for studios and
tags. `ContainingGroups` and `SubGroups` on an update replace the whole
relation; `AddGroupSubGroups` and `RemoveGroupSubGroups` change it piecewise,
and a `GroupRelation`'s optional description labels that one link ("part 1").
Related groups in a result carry only id and name, and the group's own scene
list is not selected — `FindScenes` with a group criterion pages through it.
`FrontImage` and `BackImage` are write-only, read back as the image paths.

## Images

Images come from scans; there is no call to create one.

```go
imgs, err := c.FindAllImages(ctx, stash.ImageFilter{GalleryIDs: []string{galleryID}}, nil)
totals, err := c.ImagesTotals(ctx, stash.ImageFilter{PathContains: "/photos/"}) // count, megapixels, bytes
err = c.UpdateImage(ctx, stash.ImageUpdate{ID: id, Title: &title, PerformerIDs: ids})
err = c.SetImagesOrganized(ctx, true, imageIDs...)
n, err := c.IncrementImageO(ctx, id)
err = c.DeleteImages(ctx, imageIDs, stash.DeleteOptions{DeleteFile: true})
```

An image's `Files` are its image files, or a video file for an animated one
(`Duration` set). Two byte-identical files are one image with two files, as
for scenes. `Paths` are URLs for `Fetch`; `Preview` is empty until generated.
`ImagesTotals` asks Stash for the count, summed megapixels and summed file
size of what a filter selects, without fetching a single image.

`UpdateImages` applies several updates in one request. The bulk calls
(`AddImageTags`, `AddImagePerformers`, `AddImagesToGalleries`, `AddImageURLs`
and their `Remove` pairs, `SetImagesOrganized`) change many images at once.
`DeleteImage`/`DeleteImages` take the same `DeleteOptions` as scenes.

## Galleries

A gallery is a zip or a folder of images Stash found (with `Files` or `Folder`
set), or a set made by hand with `CreateGallery`.

```go
id, err := c.CreateGallery(ctx, stash.GalleryInput{Title: "Set 1", SceneIDs: []string{sceneID}})
err = c.AddGalleryImages(ctx, id, imageIDs...)
err = c.SetGalleryCover(ctx, id, imageIDs[0])
chapter, err := c.CreateGalleryChapter(ctx, id, "Part two", 12) // starts at the 12th image
first, err := c.GalleryImage(ctx, id, 0)                        // 0-based, in the gallery's order
err = c.DeleteGalleries(ctx, []string{id}, stash.DeleteOptions{})
```

Chapters exist only inside their gallery (Stash has no chapter query); a
gallery's `Chapters` lists them, and `ImageIndex` is 1-based where
`GalleryImage` counts from 0. `Cover` carries only the image's id; `Paths`
has the cover and preview URLs. Scenes linked to a gallery carry only id and
title.

`DeleteGalleries` with `DeleteFile` deletes a zip gallery's zip, or a folder
gallery's files that no other gallery uses and then the folder if empty.
Without it a folder or hand-made gallery loses only its record, and its images
stay. **A zip gallery takes its images' records with it whatever the options**,
titles, ratings and tags included: Stash does that itself, and a rescan brings
back bare ones. `UpdateGalleries`
and the bulk calls (`AddGalleryTags`, `AddGalleryPerformers`,
`AddGalleryScenes`, `AddGalleryURLs` and their `Remove` pairs,
`SetGalleriesOrganized`) work as for images.

## Tags, performers and studios

Metadata pushes need IDs, and the entity may not exist yet:

```go
tagID, err := c.EnsureTag(ctx, "Cowgirl")
perfID, err := c.EnsurePerformer(ctx, "Someone")
studioID, err := c.EnsureStudio(ctx, "Example Studio")
```

`EnsureTag` checks **aliases** before creating. Stash treats aliases as
first-class, so a tag may already exist under a name you do not know — creating
blindly makes a duplicate that then has to be merged by hand.

The name lookups (`FindTagIDByName`, `FindStudioIDByName`, `FindPerformerIDByName`) check the name
Stash returns. Stash compares with SQL `LIKE`, so `_` and `%` in a name are
wildcards and `fss_import` would also return `fssXimport`; the client keeps
only an entity whose name is the one asked for. Case is ignored, because Stash
refuses a second tag or studio that differs only in case — `EnsureTag("joi")`
finds `JOI` rather than trying to create it. An exact-case match wins over one
that differs in case.

The narrower operations are available when you need them:

```go
id, found, err := c.FindTagIDByName(ctx, name)
id, found, err := c.FindTagIDByAlias(ctx, name)
id, err := c.CreateTag(ctx, name)
```

`FindTagIDByAlias` is checked the same way: it returns a tag only if one of its
aliases is the one asked for (case ignored, an exact-case alias preferred), and
reads every page of candidates so wildcard matches cannot hide it. Before this
it returned the first tag Stash listed, which could be a different tag when the
alias held `_` or `%`.

## Backing up the database

`DownloadBackup` backs up the server's database and streams it to a writer:

```go
f, err := os.Create("local.sqlite.backup")
name, n, err := c.DownloadBackup(ctx, stash.BackupOptions{IncludeBlobs: true}, f)
```

`name` is what the server called the backup — `local.sqlite.85.20260101_000000`,
carrying the schema version and the timestamp — which is worth keeping as the
filename rather than inventing one.

Two things about the transfer are easy to get wrong:

- **The HTTP client's timeout covers all of it.** A database is hundreds of
  megabytes on a real library, and the default client's 30s timeout applies to
  the whole stream, not just the response headers. Pass `WithHTTPClient(&http.Client{})`
  and bound the run with `ctx` instead. A transfer killed by the client's
  timeout says so, and names the option.
- **`WithMaxResponseBytes` does not apply.** That cap protects a caller
  decoding a GraphQL response into memory; this is a stream to a writer you
  chose.

A backup is only worth having if it is intact, and the two ways a downloaded
one arrives broken are both silent. A proxy or login page answering the
download URL writes HTML into a file called `local.sqlite`; a connection
dropped mid-transfer writes a prefix of the database, which opens fine and is
missing the end of the library. `DownloadVerifiedBackup` catches both from the
SQLite header alone — the magic string, and a page count the file's length has
to agree with — and only then gives the file the server's name. It refuses
`IncludeBlobs`: a server that keeps blobs on disk answers that request with a
zip of database and blobs, which is not a SQLite file and cannot be checked.

```go
m, err := c.DownloadVerifiedBackup(ctx, stash.BackupOptions{}, "backups")
if errors.Is(err, stash.ErrNotSQLite) || errors.Is(err, stash.ErrTruncatedBackup) {
	// nothing was kept; the .part file is gone
}
// backups/local.sqlite.85.20260101_000000
// backups/local.sqlite.85.20260101_000000.manifest.json
fmt.Println(m.File, m.Bytes, m.SHA256, m.Server.Version, m.Server.SceneCount)
```

The manifest beside the file records its size and SHA-256 and which server it
came from — version, schema, OS, database path, scene count — because a file
called `local.sqlite` says nothing about which Stash it belongs to. A server
that is not `Ready()` is refused before anything is downloaded. `VerifySQLite`
is the check on its own, for a file you already have.

`BackupDatabase` is the other half: it leaves the backup on the server.

```go
_, err := c.BackupDatabase(ctx, stash.BackupOptions{})
```

A nil error means the backup was written. The returned path is empty on Stash
0.32, which writes it to its log and does not report it: the file is in the
configured backup directory, or beside the database.

`IncludeBlobs` means nothing on a server that keeps blobs in the database,
which is what an empty `blobsPath` in the configuration means: there they are
part of the file either way. It matters where blobs live on the filesystem.

Stash deletes the temporary file it served the download from shortly after
the first request for it. One that was never fetched stays until a restart.

## Studios and tags

The same shape as performers: a full record from the dedicated queries, a
partial update that only sends what you set, a separate call to empty a field,
and a merge for the duplicates every library grows.

```go
studio, found, err := c.FindStudio(ctx, id)
details := "corrected"
err = c.UpdateStudio(ctx, stash.StudioUpdate{ID: id, Details: &details})
err = c.ClearStudioFields(ctx, id, "aliases")

tag, found, err := c.FindTag(ctx, id)
err = c.MergeTags(ctx, keepID, []string{foldedAwayID}, nil)

studios, count, err := c.FindStudios(ctx, stash.StudioFilter{AliasContains: "example"}, 1, 50)
tags, count, err := c.FindTags(ctx, stash.TagFilter{NameContains: "outdoor"}, 1, 50)
```

`FindStudios` and `FindTags` match by substring, case-insensitively, and a
value with spaces matches as one phrase (stash-go quotes it; Stash would
otherwise match any one of its words). `_`, `%` and `"` are matched literally,
here and in every other `…Contains` filter: SQL would read the first two as
wildcards, so stash-go sends such a value as an escaped regexp. A name
and an alias set together must both match; to find "named or also known as",
search twice. `FindStudioIDByName` and `FindTagIDByName` are the exact lookups.

A studio or tag reached **through a scene** carries only `ID` and `Name`: the
shared scene selection asks for no more, because a page of scenes should not
drag a full record along for each one. The queries above fill the rest in.

`Parents` and `Children` on a tag, and `ParentStudio` on a studio, are one
level deep. A hierarchy queried in full would carry the whole tree on every
member of it.

`MergeTags` moves everything the sources were on to the destination and
deletes them. The fourth argument is applied to the destination as part of the
merge — the place to keep a source's better name, since afterwards there is
nothing to copy from. Not reversible.

Creating takes `StudioInput` / `TagInput`, where an empty field is simply not
sent. Updating takes `StudioUpdate` / `TagUpdate`, which have three states per
field: `nil` leaves it alone, a value writes it, and for lists a non-nil empty
slice empties it. `MergeTags` takes a `*TagUpdate` for the values it writes.

`Aliases`, `URLs`, `TagIDs`, `ParentIDs` and `ChildIDs` **replace** what is
stored rather than adding to it. Read first and send the union if adding is
what you meant. Setting a studio's `ChildIDs` takes any studio not listed out
from under it.

## Tasks

Every task is a background job and returns an id for `WaitJob` or `FindJob`.

### Scanning

```go
job, err := c.MetadataScan(ctx, stash.ScanOptions{
    Paths: []string{"/data/new"}, GeneratePhashes: true,
})
```

A scan is the only way to make Stash notice a file that appeared on disk.
Captions are read-only in GraphQL, so writing a subtitle sidecar next to a
video and scanning is the whole mechanism for attaching one. `Paths` empty
scans every library path — hours on a large library — so pass the directory
that changed. `Rescan` re-reads files already indexed. Of the generate flags,
`GeneratePhashes` matters most: without a phash only byte-identical files can
be matched by content.

Every generate flag defaults to off. That is not Stash's own default (the UI
remembers what was ticked last), but a call that quietly started generating
covers, previews and sprites across a library would be an expensive surprise.

### Following a job

```go
job, err := c.WaitJob(ctx, id, time.Second, func(j stash.Job) { … })
```

`WaitJob` returns when the job ends. One that failed or was cancelled is a
`*JobError`; one that left the queue before it was seen to end is `ErrJobLost`,
since Stash remembers only the last ten jobs that ended and forgets them all when it
restarts. A server that is busy or restarting is ridden out for two minutes. Ending the
context ends the wait, not the job: call `StopJob` for that. The function sees the job
at each look and may be nil.

To look yourself:

```go
job, found, err := c.FindJob(ctx, id)
if found && job.Status.Done() { … }
queue, err := c.JobQueue(ctx) // everything queued or running
```

`found` is false once a finished job has aged out of Stash's queue, which
looks the same as a job that never existed — poll from the start. `Progress`
is 0..1 while running and nil while Stash has not worked out a total
yet. `Done` covers all three terminal states (`FINISHED`, `CANCELLED`,
`FAILED`); treating `CANCELLED` as still running is how a poll loop hangs.
`FINISHED` is not proof of success for every job: an import, an export, a
package install and a batch tag end that way whatever went wrong, and only the
server's log (`Logs`, its last 30 entries) says so.

```go
job, err := c.MetadataGenerate(ctx, stash.GenerateOptions{
    Sprites: true, Phashes: true, SceneIDs: []string{"36"},
})
```

`MetadataGenerate` produces what a scan does not: covers, sprites and
perceptual hashes. Those three are what other work depends on — a scene with
no sprite cannot be read for a title card, and one with no phash cannot be
matched against a stash-box.

**Every flag defaults to off**, the same as `ScanOptions`, because generating
across a library is hours of work and gigabytes of output. `SceneIDs` and
`Paths` are omitted when empty rather than sent as empty lists: Stash reads an
absent scope as "the whole library", so the two are different requests.

Without `Overwrite`, Stash skips what it already has, which is what makes a
second run cheap.

### The ones that write

Three of these change data rather than producing files, and each has a way of
being worse than it looks:

- **`MetadataIdentify`** matches scenes against a stash-box and applies what it
  finds. Whether it overwrites existing fields is decided by the server's
  default identify options (set them with `ConfigureDefaults`), which stash-go
  reads and sends along; a source also gets the options configured for it.
  Where none are configured, Stash merges fields, replaces covers and takes the
  first of several matches. `Sources` are tried in order; a stash-box endpoint
  and an installed scraper's id are both accepted, and empty uses the server's
  default sources, or fails if it has none.

  `Rules` replaces all of that for one run:

  ```go
  job, err := c.MetadataIdentify(ctx, stash.IdentifyOptions{
      Sources:  []string{endpoint},
      SceneIDs: ids,
      Rules: &stash.IdentifyRules{
          Fields: []stash.IdentifyField{
              {Field: "studio", CreateMissing: true},
              {Field: "title", Strategy: stash.IdentifyOverwrite},
          },
          SetCoverImage: true,
      },
  })
  ```

  Unlike Stash's own options, rules left empty do the least: they fill in empty
  fields, create nothing, leave the cover alone and skip a scene with several
  matches. An id from the same stash-box is replaced all the same; the rule
  `{Field: "stash_ids", Strategy: stash.IdentifyIgnore}` keeps the old one.

  Beware of Stash's own option to tag scenes where a performer with a one-word name
  was skipped (`skipSingleNamePerformerTag`): in 0.32 it can take all other tags off
  such a scene. `Rules` leaves it out; without `Rules` the server's setting applies.
- **`MetadataClean`** removes the records of files that are no longer on disk,
  of files now outside the library paths or excluded, and of galleries left
  empty. With no `Paths` it covers the whole library.
  An unmounted drive presents as a library whose files were all deleted. Use
  `DryRun` first.
- **`MetadataAutoTag`** attaches performers, studios and tags to scenes whose
  *path* contains their name. That is a guess about filenames; on a library
  with a performer called "Angel" it is a bad one. `"*"` means all of a kind,
  which is what the UI's button sends, and a call with no lists at all is
  refused rather than started as a job that does nothing.

### Cleaning generated files

```go
job, err := c.MetadataCleanGenerated(ctx, stash.CleanGeneratedOptions{
    Sprites: true, Transcodes: true, DryRun: true,
})
```

**This deletes files from the server's disk.** For each kind selected, Stash
removes the generated files it can no longer match to anything in its database
— the sprites of scenes that are gone, transcodes nothing refers to. Generated
files are a cache and `MetadataGenerate` rebuilds them, at the cost of the
hours that took. `BlobFiles` is the exception: a blob file the database does
not reference is the only copy of that cover or image, and a database restored
from an older backup references fewer of them than the disk holds.

Nothing is selected by default, and a call that selects nothing is refused
rather than sent. "Cannot be matched" is judged against the database as it is
now, so a server pointed at a fresh database or another install's generated
directory sees every file there as unmatched. `DryRun` makes Stash log what it
would delete without deleting; the list is in `Logs`, not in the result.

This is not `MetadataClean`, which removes the *database records* of library
files that have gone from disk.

### Stopping

```go
err := c.StopJob(ctx, job)
err := c.StopAllJobs(ctx)
```

Both return without waiting. The job moves to `STOPPING` and then to
`CANCELLED`, which `JobStatus.Done()` counts as terminal — treating it as
still-running is how a poll loop becomes a hang.

## Saved filters

A saved filter is what appears in Stash's sidebar, and its criteria are **not
written the way a query's are**. Stash accepts the query notation, stores it,
and the filter then does nothing in the UI:

```
query:  "date": {"modifier": "NOT_NULL", "value": ""}
saved:  "date": {"modifier": "NOT_NULL", "value": {"value": ""}}

query:  "tags": {"modifier": "EXCLUDES", "value": ["4"], "depth": 0}
saved:  "tags": {"modifier": "EXCLUDES",
                 "value": {"depth": 0, "items": [{"id": "4", "label": "Example Tag"}]}}
```

Booleans are stringly typed there too — `organized` is the string `"false"`.
`SaveSceneFilter` writes the second notation from the same [SceneFilter] that
queries with the first, so the filter is described once:

```go
id, err := c.SaveSceneFilter(ctx, "Made before 2010",
    stash.SceneFilter{DateBefore: "2010-01-01"},
    &stash.FindFilter{Sort: "date", Direction: "ASC", PerPage: 100})
```

`SceneFilterCriteria` renders a `SceneFilter` as the criteria map Stash
queries with, resolving names to ids, for a query of your own through
`Execute`.

`SaveSceneFilter` renders `Organized`, `HasStashID` (with `StashIDEndpoint`),
`HasDate`, the date bounds, `PathContains`, the tag names, `PerformerName`
and `StudioName`. The saved notation of the other fields — `TitleContains`,
`Missing`, the resolution fields, the duration bounds, `MultiFile`,
`UpdatedAfter` and `Criteria` — is not implemented, and a filter using one is
refused rather than saved without it (which would match more than asked).
`SaveFilter` takes an `ObjectFilter` you build yourself, in the saved
notation, for anything else.

Saving under a name that already exists updates that filter rather than adding
a second of the same name, and carries its `ui_options` across (and its sort
and page size, when `find` is nil) — Stash allows
the duplicate, and a program run twice should not leave two identical entries
in someone's sidebar.

`SavedFilters`, `FindSavedFilterByName` and `DestroySavedFilter` are the rest.
`FindSavedFilter` is the lookup by id, which is the only identity a filter
has — names repeat, and a filter renamed in the UI keeps its id:

```go
filter, found, err := c.FindSavedFilter(ctx, id)
```

## Adding tags without replacing them

`SceneUpdate.TagIDs` **replaces** a scene's tags. Adding one through it means
reading the current list, appending and writing it back — which drops any tag
added in between, and drops all of them if the read is skipped.

```go
err := c.AddSceneTags(ctx, []string{tagID}, sceneIDs...)
```

Stash's bulk update takes an ADD mode instead, applied to every scene named in
one request. `RemoveSceneTags` is the same the other way; removing a tag a
scene does not have is not an error.

`AddSceneURLs` and `RemoveSceneURLs` do the same for a scene's URLs through the
same bulk update, which takes strings under `values` where tags take `ids`:

```go
err := c.RemoveSceneURLs(ctx, []string{"https://example.test/old"}, sceneIDs...)
```

### The same for performers, studios and tags

Performers, studios and tags have bulk updates of their own, and the same
add/remove pairs:

```go
err := c.AddPerformerTags(ctx, []string{tagID}, performerIDs...)
err = c.RemovePerformerAliases(ctx, []string{"Old Name"}, performerIDs...)
err = c.AddStudioTags(ctx, []string{tagID}, studioIDs...)
err = c.SetStudiosParent(ctx, parentID, studioIDs...)
err = c.AddTagParents(ctx, []string{parentID}, tagIDs...)   // one parent on many tags
```

| entity | add / remove | other |
| --- | --- | --- |
| performer | `Tags`, `Aliases`, `URLs` | `SetPerformersFavorite` |
| studio | `Tags`, `URLs` | `SetStudiosParent` |
| tag | `Parents`, `Children`, `Aliases` | |

(`AddPerformerTags`, `RemovePerformerTags`, and so on.) Removing something an
entity does not have is not an error, and an empty list on either side sends
nothing. A studio or tag named as its own parent is refused before the request
is sent; a longer cycle is Stash's to refuse, and fails the request. Aliases
and URLs are matched as whole strings, as Stash stores them. `AddTagAliases`
fails the whole request if another tag already uses one of the aliases as its
name or alias.

Deliberately left out: the bulk input's replace mode (`SET`), which is what the
`*Update` calls already do and is how a list gets wiped by mistake; the scalar
fields (gender, measurements, rating, details and the rest), which overwrite
every entity named with one value; and clearing a studio's parent, which the
bulk input has no way to say — `ClearStudioFields` does it for one studio.

### Clearing a field

`SceneUpdate` and the other update types omit what is nil, which is what makes
a partial update safe. A pointer to an empty string empties that field and a
non-nil empty list that list, but a number, a date or an id has no empty value
to point at. Clearing works for all of them, taking the input's own field names:

```go
err := c.ClearSceneFields(ctx, id, "date", "studio_id", "rating100", "tag_ids")
err = c.ClearPerformerFields(ctx, id, "birthdate", "height_cm", "alias_list")
err = c.ClearStudioFields(ctx, id, "parent_id", "child_ids")
err = c.ClearTagFields(ctx, id, "description", "parent_ids")
err = c.SetSceneStashIDs(ctx, sceneID, nil) // stash ids, same effect
```

What goes on the wire follows Stash's own handling of update input:

- **Lists** (`urls`, `tag_ids`, `aliases`, `child_ids` …) are sent as `[]`.
- **Everything else** is sent as `null`, which Stash stores as NULL — for
  strings, dates, numbers and ids alike. (An empty string would store an
  empty string, and is not a valid number, id or, for a date, any different.)
- **Booleans** (`favorite`, `organized`, `ignore_auto_tag`) are refused: they
  have no empty state. Set them to false with the update type.

A name the input type does not have fails the whole mutation rather than
being ignored, so the request fails loudly on a typo.

### Custom fields

Scenes, performers, studios and tags carry `CustomFields`, a map of your own
keys to strings, numbers or booleans (Stash refuses lists and objects).
Creating takes the map as is; updating takes a `CustomFieldsUpdate`:

```go
err := c.UpdatePerformer(ctx, stash.PerformerUpdate{ID: id,
    CustomFields: &stash.CustomFieldsUpdate{
        Partial: map[string]any{"agency": "Example"}, // set these keys
        Remove:  []string{"old_key"},                 // delete these
    }})
err = c.ClearPerformerFields(ctx, id, "custom_fields") // remove them all
```

`Full` replaces every custom field with its map; `Partial` touches only its
own keys. They are alternatives — Stash ignores `Partial` when `Full` is set,
so stash-go refuses the pair. A key in `Remove` must not also be set.

Stash stores the values in SQLite, which has no boolean: `true` reads back as
`1` and `false` as `0` (decoded as `float64`).

## Deduplication, deletion and files

This is the one part of the API that destroys things. The calls are shaped so
that the destructive choice has to be typed out, and nothing here is
reversible.

### Finding the duplicate

```go
scene, found, err := c.FindSceneByHash(ctx, "oshash", hash)
```

An exact lookup: `oshash` (or `md5`/`checksum`) names one file, so one scene.
`phash` is rejected — it is a similarity hash, and this query cannot do
similarity.

Similarity is the other call:

```go
groups, err := c.FindDuplicateScenes(ctx, 4, 1.0, nil)
```

The server groups scenes by perceptual hash and hands back each group whole.
`distance` is how far two hashes may differ: 0 demands identical ones, 4 finds
re-encodes and resolution changes, and past 8 the matches stop being worth
reviewing.

`durationDiff` is the argument that decides whether the result is usable. It
bounds how far apart two runtimes may be, in seconds, and it is the strong
half of the test — phashes collide across unrelated videos often enough to
matter, but a collision that also agrees on length rarely does. Leave it out
and nothing fails; you simply get a much noisier answer. Pass a negative value
to mean it deliberately.

The whole result arrives in one response, every scene with the full
selection set — megabytes on a large library. There is no paged form: Stash
computes the grouping in one pass and has nowhere to keep it between calls.

The last argument narrows the search to the scenes a `SceneFilter`
selects (see [Filtering](#filtering)) — one studio, say, or only unorganized scenes; `nil` searches the
whole library.

When the question is about paths rather than hashes:

```go
scenes, total, err := c.FindScenesByPathRegex(ctx, `S\d\dE\d\d`, 1, 100)
```

The server evaluates the pattern, in Go's regexp syntax, against the whole
path, ignoring case (start it with `(?-i)` to make case count). `SceneFilter.PathContains` covers a plain substring; this is for
everything a substring cannot ask.

### Merging

```go
err := c.MergeScenes(ctx, keepID, []string{foldedAwayID}, &stash.SceneUpdate{
    Title: &betterTitle,
}, stash.MergeOptions{PlayHistory: true, OHistory: true})
```

The sources' files move to the destination and the source scenes are deleted.
No video is touched on disk. The destination's own metadata wins, so the
fourth argument is where a source's better title or date goes — afterwards
there is nothing left to copy from. The `ID` on that update is overwritten
with the destination's, because an update aimed anywhere else would write onto
a scene the merge is about to delete.

A source that is also the destination is refused.

Stash does not union the rest either: a tag or performer only a source had is
gone with the source unless the values put it on the destination. `Union`
computes those values from the scenes themselves, per field, and reports the
stash IDs it had to drop because two scenes claimed different remote entries
on the same stash-box:

```go
values, conflicts := stash.Union(keep, sources, stash.DefaultUnionPolicy())
for _, c := range conflicts {
    log.Printf("%s: kept %s, dropped %s", c.Endpoint, c.Kept, c.Dropped)
}
err := c.MergeScenes(ctx, keep.ID, ids, &values, stash.MergeOptions{PlayHistory: true, OHistory: true})
```

The default policy keeps the destination's scalars unless they are empty,
unions the lists, takes the highest rating and marks the result organized if
any copy was. Each field's `FieldPolicy` can be set otherwise; the zero policy
touches nothing. The update comes back partial, and zero when there is nothing
to carry over.

| policy | effect |
|---|---|
| `Keep` (zero) | never touches the field |
| `FillEmpty` | keeps the destination's value unless empty, then takes the first source's; for a list, every source's |
| `PreferSource` | takes the first source that has a value; an empty source never clears, except that `Organized` follows the first source; for a list, every source's elements |
| `Combine` | lists: every element of every scene, destination first, deduplicated; `Rating100`: the highest; `Organized`: true if any; plain strings: as `FillEmpty` |

Lists deduplicate by id, stash ids by endpoint and id. A scene holds one stash
id per stash-box, so when the scenes disagree for one endpoint the destination
wins over a source and an earlier source over a later one, and each id dropped
that way is reported as a `Conflict` for a person to settle. `Union` is pure:
it reads and writes nothing and leaves its arguments alone. Custom fields are
decided key by key, and a scene group's index comes from the first scene in it.
Files and markers are not in the policy because Stash's merge always moves
them; play and o history move only with the `MergeOptions` below. A source's
cover is lost: pass it as `CoverImage` to keep it.

`MergeOptions` is what the merge carries besides the files. Both fields
default to false, matching Stash's own default, which discards the sources'
watch history. When the scenes really are the same content that is the wrong
default: the times it was watched belong to the copy being kept.

### Deleting

```go
err := c.DeleteScene(ctx, id, stash.DeleteOptions{})
err := c.DeleteScenes(ctx, ids, stash.DeleteOptions{DeleteFile: true})
```

A zero `DeleteOptions` removes the database record and leaves the video where
it is. The next scan makes a new scene of it, without the old one's metadata,
so a scene whose file stays in the library cannot be dismissed for good. The three
fields each go further:

| Field | What it does |
| --- | --- |
| `DeleteFile` | Deletes the video from disk, or moves it to the trash folder if the server has one configured. |
| `DeleteGenerated` | Removes sprites, previews and covers. Regenerable from the video. |
| `DestroyFileEntry` | Forgets the file record too, with its id and fingerprints. |

`DestroyFileEntry` is the subtle one. Without it the file stays listed with no
scene (`FileFilter.HasScenes` finds it) until a scan. The scan attaches it to a
scene with the same fingerprint, or makes a new one, either way.

### Moving and renaming

```go
err := c.MoveFiles(ctx, fileIDs, stash.MoveTarget{FolderID: "12"})
err := c.MoveFiles(ctx, []string{fileID}, stash.MoveTarget{Basename: "better name.mp4"})
```

A real move on the filesystem, with Stash's records updated to match. The
destination has to be inside a configured library path or Stash refuses.
`Basename` with more than one file is refused here, because it would give them
all the same name. `Basename` alone renames the file where it is: Stash needs a
destination folder even then, so the call looks up the file's own folder
first.

### Reattaching a file

```go
err := c.AssignFile(ctx, sceneID, fileID)
```

Moves a file to another scene. Stash refuses one that is the primary file of a
scene: give that scene another primary first, or merge it.

```go
err := c.SetPrimaryFile(ctx, sceneID, fileID)
```

Chooses which of a scene's own files it streams, and whose resolution and
codec it reports as its own. Not the same call: `AssignFile` moves a file
between scenes, this reorders the files one scene already has, and the file
must already belong to it.

A merge is the usual reason to reach for it. Afterwards the destination holds
every file the sources brought, in no particular order — naming the best one
before destroying the rest is what stops a 4K scene from reporting itself as
the 540p copy that happened to sort first.

### Files directly

```go
file, found, err := c.FindFile(ctx, fileID)
file, found, err := c.FindFileByPath(ctx, `Z:\library\a.mp4`)
```

The path must be exactly as Stash stored it, separators included — on a
Windows server, backslashes. A path Stash does not know comes back as
`found == false`, and so is an id that does not exist. Stash reports both as a
GraphQL error, because `findFile` is declared non-null — `file not found` for a
path, `getting file by id N: sql: no rows in result set` for an id — and
exactly those two messages are translated back into absence. Any other error
stays an error.

```go
err := c.SetFingerprints(ctx, fileID, []stash.Fingerprint{{Type: "phash", Value: hash}})
err = c.ClearFingerprints(ctx, fileID, "phash")
```

`SetFingerprints` sets only the types it is given and leaves the file's other
fingerprints alone; `ClearFingerprints` removes types. `md5` and `oshash` are
computed by Stash from the file and cannot be changed or removed — both calls
refuse them before sending.

### Walking the library by file

`FindFiles` and `FindFolders` page through what Stash has indexed, as files
and directories rather than as scenes:

```go
no := false
orphans, err := c.FindAllFiles(ctx, stash.FileFilter{HasScenes: &no}, nil)
page, total, err := c.FindFolders(ctx, stash.FolderFilter{PathContains: "2024"}, 1, 100)
folder, found, err := c.FindFolderByPath(ctx, "/library/2024")   // or FindFolder(ctx, id)
```

Pages are 1-based and sorted by path. `FindAllFiles` and `FindAllFolders` are
the loop, a hundred to a request, with the progress callback and cancellation
behaviour of `FindAllScenes`. Files come back as the same `File` a scene
carries, and are every file Stash knows of — images and zips too — so the
video-only fields are zero on those. `ParentFolderIDs` selects what sits
directly inside a folder, or everything beneath it with `Recursive`.

A `Folder` has no modification time: Stash declares it non-null but stores
none for the folders inside a zip, so asking for it fails the query on any
library with a zipped gallery. `ParentFolder` and `ZipFile` carry just enough
to follow the link. As with `FindFile`, a folder Stash does not know is
`found == false` rather than an error.

### Deleting files

Stash has two mutations here and they are not synonyms. The names suggest the
opposite of what they do, so both are wrapped under names that match Stash's
own, and the difference is spelled out rather than left to the reader:

```go
err := c.DeleteFiles(ctx, fileIDs...)    // deletes the videos from disk
err := c.DestroyFiles(ctx, fileIDs...)   // forgets the records, keeps the videos
```

`DeleteFiles` is permanent. `DestroyFiles` is the reversible one — Stash's own
description is "deletes file entries from the database without deleting the
files from the filesystem", so the next scan finds those files again and
re-adds them. Reach for it when you want Stash to forget a file you are about
to move yourself, and expect it to come back otherwise.

`DeleteScene` without `DeleteFile` is the equivalent at the scene level.

## Media the API will not hand over

A scene carries URLs to things GraphQL does not return as data — the sprite
sheet, its WebVTT, the cover, the stream — and those routes want the same
credential as `/graphql`.

```go
paths, err := c.ScenePaths(ctx, sceneID)
var sprite bytes.Buffer
contentType, n, err := c.Fetch(ctx, paths.Sprite, &sprite)
```

Every scene carries these URLs in `Paths`, and `ScenePaths` reads them for one
scene. Stash returns every URL whether or not the media exists, so a URL is no
sign that something was generated: fetching a sprite, preview or screenshot
that was never made gives `ErrNotFound` (a caption URL for a scene without one
answers with an empty body). The `Funscript` URL carries the API key as
`?apikey=`, so do not log a `Scene` or `ScenePaths` whole. `Sprite` and `VTT` go
together: the sheet is a grid of frames and the WebVTT says which frame is
which moment. `Screenshot` is the cover at the video's resolution, `Preview` a
short video and `Webp` a short animation. `Stream` serves the video itself and
honours range requests, so a frame can be pulled from the middle of a file
without downloading it. `Fetch` takes an absolute URL or a path; like a backup
download it is a stream, so bound it with `ctx` rather than a short client
timeout.

`Fetch` applies the credential and re-roots the URL the way `DownloadBackup`
does, so one the server built from a proxied request still resolves. Stash
answers an unauthenticated media request (an expired session cookie, say) by
redirecting to its login page; `Fetch` reports that as an `*HTTPError` 401
rather than downloading the login page. Stash
generates sprites, previews and covers lazily, so a missing one comes back as
`ErrNotFound` rather than a status code to unwrap — that is an ordinary state
of a scene, not a failure to stop for.

### The ways a scene can be played

```go
streams, err := c.SceneStreams(ctx, sceneID)
for _, s := range streams {
    fmt.Println(s.Label, s.MimeType, s.URL)   // "MP4 HD (720p)  video/mp4  http://…"
}
```

This is what Stash offers for the scene — the original file and each transcode
in MP4, WebM, HLS and DASH — not something it has done. Listing starts no
transcode; fetching one of the URLs does, and that is the expensive part.
`ScenePaths` has the original stream alone.

## Import and export

```go
var buf bytes.Buffer
name, n, err := c.DownloadExport(ctx, stash.ExportSelection{
    Performers: stash.ExportSet{IDs: ids}, IncludeDependencies: true,
}, &buf)                                                         // a zip of JSON, streamed here
job, err := c.ImportObjects(ctx, &buf, name, stash.ImportDuplicatesIgnore, stash.ImportMissingRefsFail)

job, err = c.MetadataExport(ctx) // the whole library into the server's metadata directory
job, err = c.MetadataImport(ctx) // WIPES THE DATABASE, then rebuilds it from that directory
```

`DownloadExport` has the server pack the chosen objects (`ExportSet{All:
true}` for a whole kind) and streams the zip, with the transfer caveats of
`DownloadBackup`. `IncludeDependencies` adds what they refer to — a scene's
performers, studio, tags and so on. `ImportObjects` uploads such a zip and
merges it in as a job; `ImportDuplicates` decides what happens to objects that
already exist (ignore, overwrite, fail) and `ImportMissingRefs` what happens to
references the zip does not resolve (ignore, fail, create).

`MetadataExport` and `MetadataImport` work on the server's metadata directory
(the general setting `metadataPath`, which must be set). **`MetadataImport`
deletes everything in the database first** — it is a restore, not a merge —
and is not reversible; take a `DownloadVerifiedBackup` before it.

## Plugins and packages

The package manager, which arrived in Stash 0.25, installs plugins and
scrapers from an index. A package is identified by id *and* source, because
two indexes may both offer an id:

```go
sources, err := c.PackageSources(ctx, stash.PackagePlugin)
available, err := c.AvailablePackages(ctx, stash.PackagePlugin, sources[0].URL)

job, err := c.InstallPackages(ctx, stash.PackagePlugin, pkg.Spec())
```

`AvailablePackages` makes the *server* fetch that index over the internet, so
it is slower than it looks and fails when the server is offline rather than
when you are.

Install, update and uninstall are background jobs and return an id for
[`FindJob`](#tasks). Two things they do not do:

- **Resolve requirements.** A package whose `Requires` names something absent
  installs anyway, and fails when it runs. Check the field.
- **Reject a spec that matches nothing.** Stash matches on id and source
  together, so a spec missing either runs a job that installs nothing and
  reports success. `InstallPackages` refuses one rather than let that happen.

Installing a package that is already installed reinstalls it at the index's
current version, which is how an update is forced; `UpdatePackages` with no
specs updates every installed package of that type. `UninstallPackages`
deletes the package's directory on the server, with anything the plugin wrote
inside it. `InstalledPackages` lists what is installed whether or not its
source is still configured.

`Plugins` is the separate question of what the server has *loaded*: a plugin
installed from a source appears in both lists, one dropped into the plugins
directory by hand appears only in `Plugins`, and one whose files will not
parse appears in neither.

```go
err := c.SetPluginsEnabled(ctx, map[string]bool{"example": true})
```

`Plugins` lists them enabled or not. `SetPluginsEnabled` changes only the
plugins it names;
`ReloadPlugins` is for files changed by hand, since an install reloads by
itself.

`RunPluginOperation` calls a plugin's raw entry point directly, bypassing the
task-list UI. Stash's return type is `Any`, so this hands back undecoded JSON
for the caller to unmarshal into whatever shape that plugin promises:

```go
raw, err := c.RunPluginOperation(ctx, "example", map[string]any{"mode": "scan"})
var result struct{ Ok bool }
err = json.Unmarshal(raw, &result)
```

## Plugin settings and the whole configuration

```go
settings, err := c.PluginSettings(ctx, "example")           // from example.yml
err = c.SetPluginSettings(ctx, "example", map[string]any{"level": 2}) // replaces all of them
tasks, err := c.PluginTasks(ctx)                            // what every plugin offers in the task list
job, err := c.RunPluginTask(ctx, "example", "Scan", "", map[string]any{"mode": "full"})
all, err := c.Configuration(ctx)                            // every setting, decoded
```

A plugin's id is its config filename without `.yml`. An unconfigured or
unknown plugin returns an empty map, not an error: settings all left at their
defaults look exactly like a plugin that is not installed. Values are
whatever JSON Stash stored — a boolean the user never touched can be nil
rather than false, and a task's declared default arrives as a string.
`SetPluginSettings` replaces the plugin's settings whole. `RunPluginTask`
with a task name applies that task's default arguments, then `args`;
`RunPluginOperation` is the raw entry point without a task.

`Configuration` returns every setting of the target Stash release as a
`map[string]any` — general, interface, DLNA, scraping, task defaults, UI and
plugins — except the credentials (the API key, the password hash, stash-box
keys and the Handy key), which have calls of their own. Its selection is
`ConfigurationFields`, generated from the schema and checked by a test, so a
new setting in a Stash release fails the build until it is added.

## Server settings by section

Each section reads named fields and writes only the keys it is given, like
the general settings:

| section | read | write |
|---|---|---|
| general (Settings > System) | `GeneralConfig` | `ConfigureGeneral` |
| interface | `InterfaceConfig` | `ConfigureInterface` |
| DLNA | `DLNAConfig` | `ConfigureDLNA` |
| scraping (user agent, CDP path, …) | `ScrapingConfig` | `ConfigureScraping` |
| task defaults (scan, generate, identify, auto-tag, delete) | `DefaultsConfig` | `ConfigureDefaults` |

A top-level key left out is left alone, with two traps. `ConfigureDefaults`
replaces each task whole: `{"scan": {"rescan": true}}` turns every other scan
default off, so read the section, change it and send it back. And a call that
fails, on a bad regexp say, may have applied the keys before the bad one until
the server restarts.

The UI's own settings are a free-form map the web interface keeps on the
server: `UIConfig` reads it, `MergeUIConfig` merges keys in,
`SetUISetting(ctx, "a.b.c", value)` sets one by its dot-separated path (`nil`
stores a null; the key stays), and `ReplaceUIConfig` replaces the lot — the
way to remove a key: read with `UIConfig`, delete it, send the map back.

`ListDirectory(ctx, path, locale)` lists the directories inside a path on the
server's filesystem, as the folder picker does — the way to offer library
paths the server can actually see. `RevealFileInFileManager` and
`RevealFolderInFileManager` open a file manager window **on the server
machine's desktop**; useful only when that is the machine in front of the
user.

## Interface settings

`ConfigureInterface` writes interface settings and leaves the rest alone, the
same way `SceneUpdate` does. `InterfaceConfig` reads back the fields you name:

```go
current, err := c.InterfaceConfig(ctx, "javascript", "javascriptEnabled")
err = c.ConfigureInterface(ctx, map[string]any{"javascriptEnabled": true})
```

The caller names the fields because the section is large and version-dependent,
and one field the schema lacks fails the whole query — asking only for what you
are about to write means a field you do not use cannot break you.

Custom JavaScript runs in every browser that opens that Stash. Read it before
writing it, and keep what is there.

## Administering the server

### How big is the library

```go
stats, err := c.LibraryStats(ctx)
```

The server's own tallies, answered from the database in one query — sizing a
library this way costs one round trip where counting the same thing through
`FindScenes` pages through every scene.

`ScenesSize` is bytes and `ScenesDuration` seconds, both `float64` because
that is what the schema declares and a large library overflows the precision
an int would give them. The counts cover what Stash has indexed, which is not
what is on disk: a file the last scan never reached is not in them.

### What state is it in

`Ping` succeeds against a server that is showing its setup wizard or refusing
to open a database it is too new for — answering "I am not ready" is a
successful answer. `SystemStatus` is how the two are told apart:

```go
st, err := c.SystemStatus(ctx)
if !st.Ready() {
    // st.Status is SystemSetup or SystemNeedsMigration
}
```

`AppSchema` being ahead of `DatabaseSchema` *is* the `NEEDS_MIGRATION`
condition. `DatabaseSchema` is nil on a server with no database yet, which is
what `SETUP` means — nil rather than zero, because zero is a real schema
version.

The operating system, the working and home directories and the resolved ffmpeg
and ffprobe paths are left out; `Execute` reaches those.

`ServerVersion` is the release tag with the build hash and time; a binary
built from source outside a release has an empty version and a hash that
identifies it. `LatestVersion` asks the *server* to fetch the newest release
from GitHub, so it fails when the server has no route out — which is not the
same thing as this program having none.

### Logs

```go
entries, err := c.Logs(ctx)   // newest first
```

This is not the log file. Stash keeps a bounded in-memory ring of the last few
hundred entries and serves that, so a server restarted since the event has
nothing to say about it and a busy one has already dropped it. For anything
that must not be missed, read the file `logFile` names. To follow new entries
as they arrive, use `WatchLogs` ([Following the server live](#following-the-server-live)).

### Following the server live

```go
err := c.WatchJobs(ctx, func(u stash.JobUpdate) error {
    fmt.Println(u.Type, u.Job.Description, u.Job.Progress) // ADD, UPDATE, REMOVE
    return nil
})
err = c.WatchLogs(ctx, func(entries []stash.LogEntry) error { … })
err = c.WatchScanComplete(ctx, func() error { … })
```

Stash's three subscriptions, over a websocket with the client's credential.
Each call blocks, calling back for every event, and returns `nil` when `ctx`
ends or the server closes the stream, the callback's own error when it
returns one, or the connection's error when it drops — reconnecting is up to
you. Events that happen while nothing is watching are not replayed: start
watching before starting the job you care about.

A `nil` return does not say the watch ever connected: a context that ends
before the server answers also returns `nil`. If you watch with a deadline and
need to know, count the events your callback saw, or check `ctx.Err()` against
whether you cancelled it yourself.

### General settings

The same read-what-you-name shape as the interface settings, for the section
behind Settings > System:

```go
cfg, err := c.GeneralConfig(ctx, "databasePath", "blobsPath", "logFile")
err = c.ConfigureGeneral(ctx, map[string]any{"logLevel": "Debug"})
```

Two things here bite harder than they do elsewhere. A **list-valued field is
replaced, not extended** — sending one entry of `stashes` makes it the only
library path Stash has, and `SetStashBoxes` exists because the same trap costs
API keys. And several of these fields are how the server reaches its own data:
point `databasePath` or `generatedPath` somewhere new and Stash starts afresh
there rather than moving anything.

`StashBoxConfigs` is the way to read `stashBoxes`; it is the one field in the
section that carries credentials.

`LibraryPaths` reads the `stashes` list as a typed slice, which is what to read
before writing it:

```go
paths, err := c.LibraryPaths(ctx)
for _, p := range paths {
    fmt.Println(p.Path, p.ExcludeVideo, p.ExcludeImage)
}
```

The paths are on the server's filesystem, in its own notation.

### The API key

```go
key, err := c.GenerateAPIKey(ctx)
c = stash.NewClient(url, stash.WithAPIKey(key))
```

There is one key per Stash, so generating a new one invalidates the old — the
one this client is authenticating with included, which stops working the
moment the mutation returns. The new key does not apply itself. `ClearAPIKey`
removes it without issuing another; a session login still works.

A server with authentication disabled (no username and password configured)
has no key to give: Stash answers with an empty one, which `GenerateAPIKey`
reports as an error.

The returned key is a credential in a variable, and nothing redacts it for
you: the scrubbing applies to the key a client was *built* with, not to one it
has just been handed.

### Migrations and maintenance

`Migrate` is the one a `NEEDS_MIGRATION` server is waiting for. It is
irreversible — a migrated database cannot be opened by the Stash that wrote it
— which is what `backupPath` is for. Stash always copies the database before
migrating; with an empty `backupPath` it deletes that copy once the migration
succeeds. A bare file name goes in the backup directory.

```go
err := c.Migrate(ctx, `/root/.stash/pre-migration.sqlite`)
```

Stash runs it as a job. `Migrate` waits for that job and returns its error, so
nil means the database is migrated. Cancelling `ctx` ends the wait and leaves
the migration running. `StartMigrate` returns the job id without waiting.

The rest return their job at once, an id for `FindJob`:

| call | what it is for |
|---|---|
| `MigrateBlobs` | move blob data between the database and the filesystem after `blobsPath` changes |
| `MigrateHashNaming` | rename generated files from MD5 to oshash naming |
| `MigrateSceneScreenshots` | read an old Stash's loose screenshot files in as scene covers |
| `DownloadFFMpeg` | have the server fetch its own ffmpeg and ffprobe |
| `OptimiseDatabase` | vacuum and reindex |

`MigrateBlobs` takes `deleteOld`. Leaving it false writes the data to its new
home without removing it from the old one, which is the undoable way round.

`MigrateHashNaming` only has work on a library older than oshash naming, is
not reversible, and while it runs the files it has not reached are the ones
the UI cannot find. `MigrateSceneScreenshots` is the one-off after upgrading
past the release where covers stopped being files; `OverwriteExisting`
replaces covers scenes already have, `DeleteFiles` removes each screenshot
once read in. `DownloadFFMpeg` is the server downloading for its own
platform: needed by a Stash with no ffmpeg on its PATH, and otherwise gives it
a copy of its own to prefer.

`AnonymiseDatabase` writes a copy with every name, path, URL and free-text
field stripped — the thing a bug report attaches. It keeps the shape of a
library and none of what it is a library of, and it is a copy: nothing about
the live database changes. `DownloadAnonymisedDatabase` streams it here
instead of leaving it on the server, with the same transfer caveats as
`DownloadBackup`.

### DLNA

```go
st, err := c.DLNAStatus(ctx)
err = c.EnableDLNA(ctx, 2*time.Hour)          // 0 means until disabled
err = c.AllowDLNAIP(ctx, "192.0.2.20", 0)   // 0 means until the server restarts
```

None of this touches the configuration: a temporary enable is forgotten on
restart, when `dlnaEnabled` decides again, and the grants sit on top of the
configured whitelist rather than joining it. `DisallowDLNAIP` revokes one it
made; it can say nothing about a configured address.

`Status.Until` reads in whichever direction `Running` points — while running
it is when the service stops, while stopped it is when it starts.

Stash counts durations in whole minutes, and an *absent* duration means "no
expiry". A duration under a minute is therefore refused rather than truncated
to zero, which would silently mean forever.

`RecentIPAddresses` is where the address for `AllowDLNAIP` comes from: a
device that has just tried and been refused is identified by having tried.

## Performers, and where their details come from

`EnsurePerformer` takes a name. `CreatePerformerFrom` takes everything Stash
will store about one, and omits what it was not given — an empty field is not
the same as an absent one, and sending `birthdate: ""` stores an empty
birthdate.

```go
id, err := c.CreatePerformerFrom(ctx, stash.PerformerInput{
    Name:     "Example Performer",
    Gender:   "FEMALE",
    HeightCM: 167,
    Image:    "https://example.test/images/1",
    StashIDs: []stash.StashID{{Endpoint: endpoint, ID: "abc-123"}},
})
```

`Image` may be a URL or a `data:` URI. Given a URL, the *server* fetches it,
so one only the calling machine can reach will not work.

### Reading, changing and removing them

```go
p, found, err := c.FindPerformer(ctx, id)
list, count, err := c.FindPerformers(ctx,
    stash.PerformerFilter{Gender: "FEMALE", HasScenes: &no}, 1, 100)
```

`PerformerFilter.AliasContains` searches aliases the way `NameContains`
searches names.

A performer reached through a scene carries only `ID`, `Name` and `Gender` —
the shared scene selection asks for nothing more, because a page of scenes
would otherwise drag a full record along for every credit. Gender is there so
that a rule leaving some credits out can be applied to a page of scenes
without a lookup per performer. These two fill the rest in.

`AllPerformers` is Stash's `allPerformers`: every performer in one response,
unpaged. It is for a small library; on thousands of performers the response can
exceed `WithMaxResponseBytes`, and `FindPerformers` is the paged form.

`UpdatePerformer` is partial in the same way `UpdateScene` is: only the fields
you set are sent.

```go
details := "Corrected."
err := c.UpdatePerformer(ctx, stash.PerformerUpdate{ID: id, Details: &details})
```

The pointers are what separate "set this to zero" from "leave it alone" — a
`Rating100` of 0 and a `Favorite` of false are real values, not absences. To
empty a date or a number, see [Clearing a field](#clearing-a-field):

```go
err := c.ClearPerformerFields(ctx, id, "birthdate", "alias_list")
```

`Aliases`, `URLs`, `TagIDs` and `StashIDs` on an update **replace** what is
stored rather than adding to it. Read the performer first and send the union
if adding is what you meant. Writing `StashIDs`, on any type, resets the
"last updated" time Stash keeps for each id in the list.

### Deleting and merging

```go
err := c.DeletePerformer(ctx, id)
err := c.DeletePerformers(ctx, ids...)
err := c.MergePerformers(ctx, keepID, []string{foldedAwayID}, nil)
```

`DeletePerformers` is all or nothing: Stash checks every id first, and one
that does not exist fails the call with nothing deleted. That bites after a
merge, which has already removed its sources.

`MergePerformers` moves the sources' scenes, galleries, images and tags to the
destination and deletes them. The destination's own fields win, so the fourth argument is where a
source's better name or birthdate goes — after the merge the sources are gone
and there is nothing to copy from. Taking a source's name needs a second
request, because Stash still holds that name during the merge: if only that
request fails, the error says the merge itself is done. None of this is
reversible.

### Find by stash id, not by name

```go
id, found, err := c.FindPerformerIDByStashID(ctx, endpoint, "abc-123")
id, found, err := c.FindStudioIDByStashID(ctx, endpoint, "def-456")
```

`FindPerformerIDByName` matches a name, and a name is neither unique nor stable — two
performers share one, one performer changes theirs, a scraper writes it with
different punctuation. A stash-box id is the same string forever, which makes
it the check worth making before creating anything.

Stash compares the id with SQL `LIKE`, so `_` and `%` are wildcards on the
server and case is ignored. Both calls therefore compare the ids
they get back with the one asked for, byte for byte, and return a performer or studio
only if it holds exactly that id (under that endpoint, unless the endpoint is
empty).

### Scraping a scene

```go
found, err := c.ScrapeSceneByID(ctx, endpoint, sceneID)   // by the file's fingerprints
found, err := c.ScrapeScenes(ctx, endpoint, "CODE1234")   // by text
```

`ScrapeSceneByID` matches on the file's own fingerprints, which is exact.
`ScrapeScenes` matches on whatever the stash-box searches — titles, in
practice — so it returns the studio's *other* scenes when it does not have the
one asked for. One result is not the same as the right result: check something
about it, ideally something the stash-box did not supply, before believing it.

An empty result is the ordinary answer for a library the stash-box does not
cover, not a failure.

Identifying a whole library one scene at a time is the slow way round:

```go
batch := sceneIDs[:40]
candidates, err := c.ScrapeMultiScenes(ctx, endpoint, batch)
for i, forScene := range candidates {
    // forScene is what the stash-box offered for batch[i]; empty means no match.
}
```

The result is parallel to the ids given — one entry per scene, in order, empty
where the stash-box recognised nothing — so the two slices can be walked
together. Stash sends the stash-box one request per 40 scenes, so 40 is the
natural batch; a larger one only loses more work when a request fails.

Each candidate carries the stash-box record's `Fingerprints`. How many of the
local file's fingerprints appear there, and how far the durations differ, is
the evidence for a match: one shared phash is weaker than an oshash.
`Duration` is the other cheap check: two scenes with the same code and wildly
different lengths are not the same scene. `RemoteSiteID` is the scene's stash
id on that box, and on scraped studios, performers and tags `StoredID` is set
when Stash already has the object — which saves creating a second one under a
name that differs by punctuation.

### Scraping a scene by URL

```go
scene, found, err := c.ScrapeSceneURL(ctx, "https://studio.example/scenes/123")
```

This is a different scraper from the ones above: Stash's per-site URL
scrapers, matched against a studio's own page, not a stash-box. `found` is
false when no scraper matched the URL, which is the ordinary answer for a page
nothing recognises, not a failure.

### Scraping a performer by URL

```go
p, found, err := c.ScrapePerformerURL(ctx, "https://studio.example/performers/jane")
id, err := c.CreatePerformerFrom(ctx, p.Input(""))
```

The same per-site scrapers as `ScrapeSceneURL`, for a performer's page. `found`
is false when no scraper matched. The *server* fetches the page, so a URL only
this machine can reach will not work. This call also asks for `career_start`,
`career_end` and the performer's tags, which `ScrapePerformers` does not.

### Which scrapers there are

```go
scrapers, err := c.ListScrapers(ctx, stash.ScrapesPerformers, stash.ScrapesScenes)
for _, s := range scrapers {
    if s.Performer != nil {
        fmt.Println(s.ID, s.Performer.URLs, s.Performer.SupportedScrapes)
    }
}
err = c.ReloadScrapers(ctx)   // after scraper files change on disk
```

`ListScrapers` has to be told which kinds of object to list for; there is no
"all". A scraper that does not handle a kind has a nil spec for it. `URLs` are
the address fragments a scraper claims, which is what to match a page against
before calling a URL scraper; `SupportedScrapes` says whether it can be
searched by name (`NAME`), matched against an existing object (`FRAGMENT`) or
given a page address (`URL`). An install through the package manager reloads
by itself, and `ReloadScrapers` is for files changed by hand.

### Scraping a stash-box

```go
boxes, err := c.StashBoxes(ctx)
found, err := c.ScrapePerformers(ctx, boxes[0].Endpoint, "abc-123")
id, err := c.CreatePerformerFrom(ctx, found[0].Input(boxes[0].Endpoint))
```

The server does the scraping, with the API key configured for that stash-box;
one with no key returns nothing rather than an error. `StashBox` deliberately
does not carry that key — it is the server's credential for a third party, and
a field for it is an invitation to log one.

`query` is matched against names, so a name returns everything close to it and
a caller picking the first result picks wrong. **Passing a stash id returns
the one performer it belongs to**, which is the reliable way to use this.

Studios and tags are scraped the same way, with the same `query` rules:

```go
studios, err := c.ScrapeStudios(ctx, boxes[0].Endpoint, "Example Studio")
tags, err := c.ScrapeTags(ctx, boxes[0].Endpoint, "Example Tag")
```

A scraped studio carries its parent, its URLs and its image; `URL` is set to
the first of `URLs` for callers that still read it. A scraped tag carries its
description, aliases and parent. `StoredID` is set on either when Stash already
has it.

`Input` does the converting: heights and weights arrive as strings and
sometimes with a unit attached, aliases arrive comma-separated where the input
wants a list, the first image is the one to keep, and a gender spelled as a
site writes it ("Female", "non-binary") becomes Stash's value (`FEMALE`,
`NON_BINARY`) — or is dropped when it is none of them, as Stash itself does.

### Scrapers

The scraping calls follow one naming rule for where they ask:

| form | asks |
|---|---|
| `Scrape…(ctx, endpoint, …)` | a stash-box the server is configured with |
| `Scrape…With(ctx, scraperID, …)` | an installed scraper, by its `ListScrapers` id |
| `Scrape…URL(ctx, url)` | whichever URL scraper claims the page |

```go
scenes, err := c.ScrapeSceneWith(ctx, "builtin_autotag", sceneID)   // by the scene's own data
found, err := c.ScrapeScenesWith(ctx, scraperID, "search words")     // scrapers that support NAME
gals, err := c.ScrapeGalleryWith(ctx, scraperID, galleryID)
imgs, err := c.ScrapeImageWith(ctx, scraperID, imageID)
perfs, err := c.ScrapeMultiPerformers(ctx, endpoint, performerIDs)   // parallel to the ids, like ScrapeMultiScenes
group, ok, err := c.ScrapeGroupURL(ctx, "https://studio.example/series/1")
content, err := c.ScrapeURL(ctx, url, stash.ScrapesGalleries)        // one call for any kind; the matching field is set
```

What Stash 0.32 supports per kind: scenes and performers from either a
stash-box or a scraper; studios and tags from a stash-box only; galleries and
images from a scraper only, by id (a text query is not implemented); groups by
URL only — Stash answers its group scrape query with "not supported", so
stash-go does not wrap it. `ListScrapers` reports, per scraper, what it can do
for each kind (`NAME`, `FRAGMENT`, `URL`).

Stash ships `builtin_autotag`, which scrapes scenes, galleries and images by
matching existing performer, studio and tag names against the path — the same
guess as `MetadataAutoTag`, reviewable before anything is written.

### Configuring stash-boxes

```go
boxes, err := c.StashBoxConfigs(ctx) // with API keys
boxes = append(boxes, stash.StashBoxConfig{Name: "Example", Endpoint: url, APIKey: key})
err = c.SetStashBoxes(ctx, boxes)
valid, status, err := c.ValidateStashBox(ctx, url, key)
```

`SetStashBoxes` **replaces** the list: passing one box removes every other,
API keys and all, without asking. Read, append, send back. An empty list
removes them all and is not refused. `StashBoxConfig` carries the key because
rewriting the list means sending back the keys of the boxes kept; `StashBox`
from `StashBoxes` deliberately does not, and is the one to use for anything
that only needs to know which boxes exist. `MaxRequestsPerMinute` of zero
means the server's default, not "no requests".

`ValidateStashBox` makes the *server* try the box with that key, so it tests
the server's route to the box, which is what matters when the two are on
different machines.

### Submitting to a stash-box

```go
draftID, err := c.SubmitSceneDraft(ctx, sceneID, endpoint)
draftID, err = c.SubmitPerformerDraft(ctx, performerID, endpoint)
ok, err := c.SubmitFingerprints(ctx, endpoint, sceneIDs...)
```

A draft is not an edit: it lands on the stash-box as a proposal that someone,
usually the submitter, turns into a create or a modify through the box's own
interface. Nothing changes upstream until they do. An empty draft id means the
box declined it. `SubmitFingerprints` sends the scenes' file hashes against
the entries they are already linked to; a scene without a stash id for that
box contributes nothing.

### Batch tagging against a stash-box

```go
job, err := c.StashBoxBatchTag(ctx, stash.BatchTagPerformers, stash.BatchTagOptions{
    Endpoint:      boxes[0].Endpoint,
    IDs:           performerIDs,           // empty: every performer not yet linked
    ExcludeFields: []string{"image"},      // never written
    MergeFields:   []string{"aliases", "urls"}, // added to, not replaced
})
```

Stash's own batch tagger, run as a job (follow it with `FindJob`). `IDs` and
`Names` are alternatives: ids name entities the library has, names are looked
up on the box and created here, updating nothing that exists. `Endpoint` is required even with
one box configured. `ExcludeFields` takes the box's field names (`name`,
`aliases`, `description`, `image`). It matches
each entity against the box and writes back the stash id and every field not
excluded; nothing is reviewable in advance, so on a library that trusts its
own data, exclude everything but the stash id. `MergeFields` adds the box's
aliases and URLs to the stored ones instead of replacing them. It works for
performers only: Stash ignores it for studios and tags and replaces the lists,
so stash-go refuses it there; use `ExcludeFields`. `Refresh` switches the job
from entities with no stash id for that box to those that have one.
`CreateParent` creates a missing parent studio or tag.

## Which Stash this targets

**This targets Stash 0.32.x, schema 86** — the version the live suite runs
against, and the only one anything has been checked on. Older servers are not
supported: the selection sets name fields directly, and a field the schema
lacks fails the whole query rather than itself. Which stash-go release goes
with which Stash release is in the README's table.

The wrapped calls do not probe for anything — they name what 0.32 has.
`Supports` is for the other direction: a query of your own, through `Execute`,
against a field you are not sure of.

```go
if ok, err := c.Supports(ctx, "groups"); err == nil && ok {
    // safe to name it in your own query
}
```

Introspection runs once per client and is cached.

`ServerVersion` reports the server's version (with its build hash and time)
if you need to gate on it directly.

## Queries of your own

Every call of the target Stash has a typed method, but a program may want a
different shape — a narrower selection over a whole library, several queries
in one request, or a field an aliased query renames. `Execute` sends any
document with the same transport, auth, size limits and error handling as the
typed methods, and returns the raw `data` object:

```go
query := `query($f: SceneFilterType) {
    findScenes(scene_filter: $f, filter: {per_page: -1}) { scenes { id files { path size } } }
}`
data, err := c.Execute(ctx, query, map[string]any{"f": criteria})
```

When it returns scenes (or performers, studios, …), paste in `SceneFields`
(`PerformerFields`, …) and decode into `Scene` rather than declaring a
parallel type whose field list drifts:

```go
data, err := c.Execute(ctx, `{ a: findScene(id: "1") {`+stash.SceneFields+`} b: findScene(id: "2") {`+stash.SceneFields+`} }`, nil)
var both struct{ A, B *stash.Scene }
err = json.Unmarshal(data, &both)
```

`FindSceneSelecting`, `FindScenesSelecting` and `FindAllScenesSelecting` cover the commonest case —
your own selection over a scene filter — without writing the query.

## Errors

```go
var apiErr *stash.APIError
var httpErr *stash.HTTPError

switch {
case errors.As(err, &httpErr) && httpErr.StatusCode == 401:
    // bad or missing API key; httpErr.Body has the server's own message
case errors.As(err, &apiErr):
    // reached the resolver. Each entry keeps the GraphQL `path` and
    // `extensions`, so you can branch on the failing field or the server's
    // error code rather than on message text:
    for _, e := range apiErr.Errors {
        if e.Extensions["code"] == "GRAPHQL_VALIDATION_FAILED" {
            // asked for a field this server's schema lacks
        }
    }
    // apiErr.Messages() when the structure is not needed
}
```

Branch on the type rather than the message text. A query Stash rejects
before running it (a field it lacks, a parse error) comes back with HTTP 400
and is an `*APIError` with `StatusCode` 400 and `extensions.code` set
(`GRAPHQL_VALIDATION_FAILED`, `GRAPHQL_PARSE_FAILED`); errors from a resolver
come with HTTP 200 and carry only a message and the failing `path`. An
`*HTTPError` is a response with no GraphQL errors in it — a bad key, a wrong
URL, a proxy's error page. `HTTPError.Body` keeps the start
of what the server said, which on an auth failure or a wrong endpoint is the
useful part. The API key, and the query string of any URL (a media URL can hold
the server's own key or a signature), are stripped from error strings before
they leave the client, so these are safe to log. A redirect to another host
never carries the key, and is an error for anything but a download. `IsRetryable` sorts the transient ones from
the rest ([Retrying](#retrying)).
