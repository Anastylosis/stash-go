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
