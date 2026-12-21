# Upgrading to v1

v1.0.0 targets **Stash 0.32.x (schema 86)**, wraps its whole API, and freezes
the Go API: nothing below changes again within v1.

- **From v0.12:** v1 adds to it; the changes to check are the entries from
  "`Configuration` returns every setting" on.
- **From v0.11:** make every change below, in the order the changes landed.

## Bumping

```sh
go get github.com/Anastylosis/stash-go@v1.0.0
go build ./... && go vet ./...
```

The compiler finds every signature change below. The entries marked
**behaviour** do not fail to compile, so search for them by name.

A caller still on v0.10 has the v0.11 changes to make as well: exact-match
name lookups, and an error for an empty list where v0.10 sent nothing.

## From v1.0 to v1.1

Nothing stops compiling. What behaves differently:

- `BackupDatabase` and `AnonymiseDatabase` succeed, with an empty path, where
  they reported an error after the server had done the work.
- `Migrate` waits for the migration and returns its error. `StartMigrate` is
  the call that does not wait.
- The `…Contains` filters match `_`, `%` and `"` literally, so they may return
  fewer records.
- `Union`'s default policy also carries groups, the production date and custom
  fields.
- `MetadataIdentify` with `Sources` applies the server's identify options.
- `MergePerformers` accepts a source's own name.
- A redirect to another host is refused for GraphQL requests, and followed
  without the API key for downloads.
- Now errors: `MergeFields` when batch tagging studios or tags, `username`
  without `password` in `ConfigureGeneral`, `MetadataAutoTag` with only
  `Paths`, `GenerateAPIKey` on a server without a login, `Fetch` with no path,
  and `DownloadVerifiedBackup` onto an existing file.
- `ScrapedPerformer.Input` drops heights and weights that are not in
  centimetres and kilograms.

## License

From v0.12.0 the module is MIT-licensed; earlier releases were
GPL-3.0-only. Nothing to change in code.

## Changes

### `FindDuplicateScenes` takes a scene filter

```go
// v0.11
groups, err := c.FindDuplicateScenes(ctx, 4, 1.0)
// v0.12
groups, err := c.FindDuplicateScenes(ctx, 4, 1.0, nil)
```

Pass `nil` for the old behaviour (the whole library), or a `*SceneFilter` to
search only the scenes it selects.

### `CareerLength` is now `CareerStart` and `CareerEnd`

Stash 0.32 deprecates `career_length` on performer input; stash-go no longer
writes it.

```go
// v0.11
stash.PerformerInput{Name: "A", CareerLength: "2010 - 2015"}
stash.PerformerUpdate{ID: id, CareerLength: &length}
// v0.12
stash.PerformerInput{Name: "A", CareerStart: "2010", CareerEnd: "2015"}
stash.PerformerUpdate{ID: id, CareerStart: &start, CareerEnd: &end}
```

`ScrapedPerformer.Input` fills them from the scraper's `career_start` and
`career_end`, falling back to splitting `CareerLength` the way Stash does for
scrapers that only send that. `ScrapedPerformer.CareerLength` is still read.

### Behaviour: `Clear*Fields` send `null`, not `""`

`ClearSceneFields`, `ClearPerformerFields`, `ClearStudioFields` and
`ClearTagFields` now send `null` for every field that is not a list (lists
still go as `[]`). Stash stores that as NULL; before, string fields were set
to an empty string. Fields that could not be cleared at all before —
`rating100`, `height_cm`, `weight`, `parent_id`, `child_ids` — now can.

Clearing a boolean (`favorite`, `organized`, `ignore_auto_tag`) is now an
error; set it to `false` with the update type instead. Reading back through
stash-go shows no difference: a NULL string decodes into a Go `string` as
`""`. Only code reading Stash's database or raw JSON would see `null`.

### Studio and tag updates have their own types

`UpdateStudio` takes a `StudioUpdate` and `UpdateTag` and `MergeTags` take a
`TagUpdate`, pointer-shaped like `PerformerUpdate`. `StudioInput` and
`TagInput` are for creating only and lost their `ID` field.

```go
// v0.11
err := c.UpdateStudio(ctx, stash.StudioInput{ID: id, Details: "corrected"})
err = c.UpdateTag(ctx, stash.TagInput{ID: id, Name: "new name"})
err = c.MergeTags(ctx, keep, sources, &stash.TagInput{Name: "better name"})
// v0.12
details, name := "corrected", "new name"
err := c.UpdateStudio(ctx, stash.StudioUpdate{ID: id, Details: &details})
err = c.UpdateTag(ctx, stash.TagUpdate{ID: id, Name: &name})
err = c.MergeTags(ctx, keep, sources, &stash.TagUpdate{Name: &name})
```

The update types can now write an empty string or an empty list, which the
old shared types silently dropped: `Details: &empty` sets an empty
description, `Aliases: []string{}` removes every alias.

### Behaviour: an empty list in `SceneUpdate` empties it

`UpdateScene` used to return an error for a non-nil empty list
(`TagIDs: []string{}`); it now sends `[]` and empties that list, as
`PerformerUpdate`, `StudioUpdate` and `TagUpdate` do. `nil` still means
"leave it alone". Check code that builds a list by filtering
(`update.TagIDs = without(scene.TagIDs(), id)`): when the filter removes the
last entry, the list is now emptied rather than refused.

### Lookups renamed: `FindX(id)` returns the record, `…IDBy…` returns an id

| v0.11 | v0.12 | returns |
|---|---|---|
| `FindTag(ctx, name)` | `FindTagIDByName(ctx, name)` | id |
| `FindPerformer(ctx, name)` | `FindPerformerIDByName(ctx, name)` | id |
| `FindStudio(ctx, name)` | `FindStudioIDByName(ctx, name)` | id |
| `FindTagByAlias(ctx, alias)` | `FindTagIDByAlias(ctx, alias)` | id |
| `FindPerformerByStashID(ctx, endpoint, id)` | `FindPerformerIDByStashID(ctx, endpoint, id)` | id |
| `FindTagByID(ctx, id)` | `FindTag(ctx, id)` | `*Tag` |
| `FindPerformerByID(ctx, id)` | `FindPerformer(ctx, id)` | `*Performer` |
| `FindStudioByID(ctx, id)` | `FindStudio(ctx, id)` | `*Studio` |
| `FindSavedFilter(ctx, mode, name)` | `FindSavedFilterByName(ctx, mode, name)` | `*SavedFilter` |
| `FindSavedFilterByID(ctx, id)` | `FindSavedFilter(ctx, id)` | `*SavedFilter` |

From v0.12 every `FindX(ctx, id)` returns the record, like `FindScene`, `FindFile`
and `FindJob` always did.

**The compiler does not catch all of this.** `FindTag`, `FindPerformer`,
`FindStudio` and `FindSavedFilter` still exist with a string argument, so an
old call by name still compiles — it now looks the name up as an id, finds
nothing, and returns `found == false`. The return types differ (`*Tag` where
the old call gave a string id), which catches most uses, but not code that
only reads `found`. Rename the name lookups first:

```sh
grep -rnE '\.(FindTag|FindPerformer|FindStudio)\(|\.FindSavedFilter\(ctx, *stash\.' --include='*.go' .
```

Every hit that passes a name becomes the `…IDByName` call (or
`FindSavedFilterByName`); then rename the `…ByID` calls.

### Removed: `Studios`, `Tags`, `Version`

```go
// v0.11
studios, count, err := c.Studios(ctx, page, perPage)
tags, count, err := c.Tags(ctx, page, perPage)
v, err := c.Version(ctx)
// v0.12
studios, count, err := c.FindStudios(ctx, stash.StudioFilter{}, page, perPage)
tags, count, err := c.FindTags(ctx, stash.TagFilter{}, page, perPage)
sv, err := c.ServerVersion(ctx) // sv.Version
```

### Removed: `WithCaptions`

It has been a no-op since captions joined the default selection. Delete the
option from `NewClient` calls; captions are always read.

### Behaviour: a `…Contains` filter matches the whole phrase

`TitleContains`, `PathContains`, `NameContains`, `AliasContains` and
`BasenameContains` now match their value as one substring. Before, a value
with spaces was handed to Stash as is, and Stash matches an unquoted value
with spaces if **any one** of its words appears: `NameContains: "big red"`
matched every name containing "big" or "red". stash-go now quotes the value,
which is Stash's own syntax for "this exact text". Single-word values are
unaffected.

### Behaviour: `Configuration` returns every setting

`Configuration` used to return only the database path and the plugin
settings, whatever its documentation said. It now returns every setting
except the credentials; code reading keys from its map keeps working and sees
many more.

### `Folder` can no longer be compared with `==`

It gained `ParentFolders`, a slice. Compare folders by `ID`. (The other
structs could not be compared before either.)

### Behaviour: a rejected query is an `*APIError`

Stash answers a query it rejects (a field it lacks, a parse error) with HTTP
400. stash-go used to report that as `*HTTPError` with the JSON in `Body`; it
now parses it into `*APIError`, with the new `StatusCode` field set to 400 and
`extensions.code` available. Code that matched 400 as `*HTTPError` should
match `*APIError` instead.

### Behaviour: `SetFingerprints` sets types, it does not replace the list

It was documented as replacing a file's fingerprints; Stash in fact changes
only the types sent and keeps the rest, and refuses `md5` and `oshash`. The
docs now say so, the call refuses those two before sending, and the new
`ClearFingerprints(ctx, fileID, types...)` removes a type.

### Behaviour: `SaveSceneFilter` refuses fields it cannot save

It used to drop `TitleContains`, `Missing`, the resolution fields, the
duration bounds, `MultiFile`, `UpdatedAfter`, `Criteria` and the stash-box
endpoint without a word, saving a filter that matched more than asked. It now
returns an error naming the field; the endpoint is saved.

### Behaviour: date bounds are exclusive together too, and checked

`DateAfter` and `DateBefore` set together used to include both end dates
(Stash's `BETWEEN` is inclusive); they are now exclusive, as each is alone.
A bound that is not a `2006-01-02` date is now an error (Stash compared it
with the zero date and matched everything or nothing), and so is `HasDate`
together with a bound (the bound used to replace it).

### Behaviour: `UpdatedAfter` takes only RFC 3339

Stash compares `updated_at` as text, so the `"2006-01-02 15:04:05"` form the
docs offered never compared correctly; it is now refused. Pass back an
`updated_at` the server returned, which is in the zone and format it stores.

### Behaviour: `Fetch` reports a login redirect as 401

With an expired session or no credential, Stash redirects media requests to
its login page, and `Fetch` used to save that HTML as a successful download.
It now returns an `*HTTPError` with status 401.
