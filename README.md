# stash-go

[![CI](https://github.com/Anastylosis/stash-go/actions/workflows/ci.yml/badge.svg)](https://github.com/Anastylosis/stash-go/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/Anastylosis/stash-go/branch/master/graph/badge.svg)](https://codecov.io/gh/Anastylosis/stash-go)
[![Go Reference](https://pkg.go.dev/badge/github.com/Anastylosis/stash-go.svg)](https://pkg.go.dev/github.com/Anastylosis/stash-go)
[![Go Report Card](https://goreportcard.com/badge/github.com/Anastylosis/stash-go)](https://goreportcard.com/report/github.com/Anastylosis/stash-go)

A Go client for the GraphQL API of a running [Stash](https://stashapp.cc)
server.

Stash ships a Go client for its *plugins* (`pkg/plugin/util`), but it is wired
to localhost and shaped for that use. Anything talking to a Stash instance from
outside ends up hand-rolling the transport, auth and error handling. This is
that layer, written once.

```go
import "github.com/Anastylosis/stash-go"

c := stash.NewClient("http://localhost:9999", stash.WithAPIKey(key))

scenes, err := c.FindAllScenes(ctx, stash.SceneFilter{StudioName: "Example"}, nil)
```

## What it gives you

- **Few dependencies, none heavy.** A dependency is taken only where it does
  a job better than code written here would; see [docs/design.md](docs/design.md#dependencies).
- **Your HTTP client.** `WithHTTPClient` takes whatever retry, backoff, proxy
  and timeout behaviour your program already uses. The library imposes none.
- **Typed errors.** `*APIError` carries the GraphQL messages, `*HTTPError` the
  status — so you can branch on a schema mismatch versus a bad key without
  matching on error text.
- **The API key never reaches an error string.** Some GraphQL middlewares echo
  the request back on auth failure, and those messages get logged.
- **Sentinel errors where Stash answers with silence.** A filter naming a
  performer that does not exist returns an empty result set, so a typo looks
  exactly like a genuine no-match. `ErrPerformerNotFound`, `ErrStudioNotFound`
  and `ErrTagNotFound` make the difference visible.
- **Partial updates that cannot clear a field by accident** — and separate
  calls for when clearing is what you meant.

## What it covers

Scenes, scene markers, groups, images and galleries; performers, studios and
tags; the files and fingerprints behind them, and the library walked file by
file and folder by folder; the merge, delete and move calls behind
deduplication; saved filters; bulk edits across every object type; plugins and
the package manager; the metadata tasks and the jobs they run; database
backup; scraping through the server, from a stash-box or a page URL, and
listing its scrapers; submitting to a stash-box; and administering the server
itself — status, logs, general and interface settings, the API key, the
database migrations and DLNA.

That is **50 of Stash's 62 queries and 99 of its 126 mutations**, not counting
the ones Stash marks deprecated, and none of its 3 subscriptions yet.

The goal is the whole API, and v1.0.0 is where it lands. What is left: creating
scenes and updating many at once, the play and o-counter histories, the resume
point and screenshots; scraping groups, images and galleries, scraping many
performers at once and the generic URL scraper; filename parsing and the scene
wall; plugin tasks and server directory listing; the scraping, defaults, DLNA,
plugin and UI settings sections; whole-library import and export; and the
subscriptions.

Two things are deliberate rather than pending. Raw SQL (`querySQL`, `execSQL`)
will not be wrapped: arbitrary SQL against somebody's library is a footgun with
no matching benefit. Neither will `setup`, which configures a server that has
none, naming directories a client cannot see or validate.

Until a call is wrapped, `Execute` reaches it with the same transport, auth and
error handling as the typed methods.

## Which Stash it works against

**Stash 0.32.x (schema 86).** That is what this targets, what the live suite
runs against, and the only version anything has been checked on.

Each minor release of stash-go targets one minor release of Stash, for all of
its patch releases:

| stash-go | Stash | Schema |
|---|---|---|
| 1.0.x (next) | 0.32.x | 86 |
| 0.12.x | 0.32.x | 86 |
| 0.11.x | 0.31.x | 85 |

When Stash ships a new minor release, stash-go follows with a new minor
release targeting it (1.1.0 for Stash 0.33, and so on) — a minor and not a
major, because the Go API stays compatible; what changes is the server it is
checked against. A program stuck on an older Stash stays on the matching
stash-go minor. See [docs/design.md](docs/design.md#versioning).

Older servers are not supported. This is a deliberate simplification rather
than an untested hedge: the selection sets name fields directly, and GraphQL
fails the **whole** query when asked for one the schema lacks, so a renamed
field costs the entire response rather than itself. Shapes do drift — Stash's
date criterion requires a `value` even when the modifier ignores it, and
`career_start` is declared `String` although it holds a year — and chasing
them across releases bought less than pinning to one did.

Where a field is known to vary, ask first:

```go
if ok, _ := c.Supports(ctx, "groups"); ok {
    // safe to name it in your own Execute query
}
```

Introspection runs once per client and is cached. It is there for a consumer
reaching past the wrapped surface with `Execute`, not for the wrapped calls
themselves — those name what the target server has. `Scene.captions` used to
be gated behind it and an opt-in option; both are gone, and captions are in
the shared selection set with everything else.


## Three things that surprise people

**A partial update cannot empty a field.** `SceneUpdate` sends only what you
set, so an unset `Title` leaves the stored one alone — which is what makes it
safe, and what makes `Title: ""` mean "leave it" rather than "clear it".

```go
title := "Corrected"
err := c.UpdateScene(ctx, stash.SceneUpdate{ID: id, Title: &title})
err = c.ClearSceneFields(ctx, id, "title")   // actually empties it
```

Lists have a third state: `nil` leaves the list alone, and a non-nil empty
slice (`TagIDs: []string{}`) empties it.

`ClearPerformerFields`, `ClearStudioFields` and `ClearTagFields` do the same
for the others: lists go as `[]`, everything else as `null`, so ratings,
heights and parents clear too.

**List fields replace rather than add.** `SceneUpdate.TagIDs` overwrites a
scene's tags, so adding one through it means a read-modify-write that loses
whatever arrived in between. `AddSceneTags`, `AddScenePerformers` and
`AddSceneURLs` use Stash's own ADD mode instead, for many scenes in one request;
the `Remove` forms are the same the other way.

**Captions are read-only.** A subtitle is attached by writing a sidecar next
to the video and making Stash scan for it; there is no mutation that attaches
one.

```go
job, err := c.MetadataScan(ctx, stash.ScanOptions{Paths: []string{dir}})
```

Scanning and generating are background jobs, so they return an id rather than
waiting:

```go
for {
    j, found, err := c.FindJob(ctx, job)
    if err != nil || !found || j.Status.Done() {
        break
    }
    time.Sleep(2 * time.Second)
}
```

`Status.Done()` covers all three terminal states — treating `CANCELLED` as
still-running turns that loop into a hang.

Every generate flag defaults to off, which is *not* Stash's own default. A
generate across a library is hours of work and gigabytes of output, so ask for
what you want:

```go
job, err := c.MetadataGenerate(ctx, stash.GenerateOptions{
    Sprites: true, Phashes: true, SceneIDs: []string{id},
})
```

## Documentation

- [docs/usage.md](docs/usage.md) — the API, call by call
- [docs/design.md](docs/design.md) — why it is shaped this way, and what it
  deliberately does not do
- [CONTRIBUTING.md](CONTRIBUTING.md) — cutting a release, and the constraints
  any addition has to respect

## Tests

`go test ./...` needs no network — every test drives an `httptest` stub, and
CI enforces that nothing reaches out.

Two properties are asserted across **every** method that talks to the server,
so anything added later is covered the moment it joins the list: that it
reports a problem rather than returning a zero value and no error, against a
GraphQL error, an HTTP 500, an HTTP 401 and a body that is not JSON; and that
it never lets the API key into an error string.

A second suite runs against a real server. It is read-only by contract: it
queries, and never creates, updates or deletes.

```sh
STASH_URL=http://your-server:9999 STASH_API_KEY=… go test -tags integration ./...
```

Without a reachable server the whole suite skips.

The calls that write are therefore **not** exercised live — scans, generates,
backups, package installs, the entity mutations, and the administration calls
that migrate, anonymise or replace the API key are pinned by unit tests, and
the live suite checks the shapes they send against the server's own schema
instead. A scan is an hours-long mutation against somebody's real library; a
test should not start one, and nothing should replace a running server's
credential to prove it can.

## Status

Useful and in production against one library; v0.12 is the last step before
v1.0.0.

Every call is tested against a stub that checks each request against Stash's
own schema, and against a real Stash 0.32.1 — read-only and writing suites —
on every push (see [docs/testing.md](docs/testing.md)).

Versions follow `vMAJOR.MINOR.PATCH`, with each minor release targeting one
Stash minor release (see [Which Stash it works against](#which-stash-it-works-against)).
v0.12 changes signatures and behaviour; [docs/upgrading-to-v1.md](docs/upgrading-to-v1.md)
lists every change for a v0.11 caller. v1.0.0 adds the rest of the API on top
and then freezes it.

## License

MIT — see [LICENSE](LICENSE). Releases before v0.12.0 were GPL-3.0-only.

`testdata/schema/` holds Stash's own GraphQL schema, under Stash's AGPL-3.0,
used only by the tests; it is a separate module, so it is not part of what
`go get` downloads.
