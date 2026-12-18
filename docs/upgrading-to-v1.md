# Upgrading from v0.11 to v1

v1.0.0 targets **Stash 0.32.1 (schema 86)** and is the first release whose API
is frozen: nothing below changes again within v1. This page lists every change
a caller of v0.11.x has to make, in the order the changes landed.

## Bumping

```sh
go get github.com/Anastylosis/stash-go@v1.0.0
go build ./... && go vet ./...
```

The compiler finds every signature change below. The entries marked
**behaviour** do not fail to compile, so search for them by name.

Consumers known to be on v0.x: fss, Custodian, Spolia (v0.11.0) and MoanSubs
(v0.10.0 — read `../stash-go-bump-v0.11.0.md` for the v0.11 changes first).

## Changes

### `FindDuplicateScenes` takes a scene filter

```go
// v0.11
groups, err := c.FindDuplicateScenes(ctx, 4, 1.0)
// v1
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
// v1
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
// v1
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
