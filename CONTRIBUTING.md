# Contributing

## Cutting a release

Releases are tagged `vMAJOR.MINOR.PATCH`. Pushing the tag runs
[`.github/workflows/release.yml`](.github/workflows/release.yml), which
publishes the GitHub release and opens a linked Discussion in
*Announcements*. There are no release assets: a Go module is consumed from its
git tag through the module proxy, never from a downloaded file.

### Release notes: CHANGELOG.md

The release notes are written by hand, once per release, in `CHANGELOG.md`;
nobody writes them per commit, contributors included. The tag carries the same
text, and the release workflow refuses a tag that has no section there.

1. Draft from the commits since the last release:

   ```sh
   git log --reverse --format='- %s' "$(git describe --tags --abbrev=0)"..HEAD
   ```

2. Add `## vX.Y.Z (YYYY-MM-DD) — a few words` at the top of `CHANGELOG.md`
   and say what changed for someone using the library: new, fixed, changed,
   and breaking (with the upgrade notes, where the repo has them). Leave out
   what only touches tests, CI or docs. Commit it: `changelog for vX.Y.Z`.
3. Tag with that section as the message, signed, and push the tag:

   ```sh
   v=vX.Y.Z
   { echo "$v"; echo; awk -v h="## $v " 'index($0, h) == 1 {f = 1; next} /^## v/ {f = 0} f' CHANGELOG.md; } |
       git tag -s "$v" -F -
   git push origin "$v"
   ```

**A published version cannot be withdrawn.** Once the module proxy has
fetched a tag, that version is permanent — the fix for a bad one is a new
patch release, not a retraction. Worth a moment's thought before pushing the
tag, though not worth an approval gate: the sibling repos have one because
CI genuinely cannot run their smoke tests, and everything that matters here
runs on every commit.

Before tagging, run the live suites on the dev rig ([docs/testing.md](docs/testing.md#the-dev-rig)):

```sh
dev/reset.sh && dev/test.sh
```

and the read-only suite against a real Stash as well:

```sh
# against Stash 0.32.x, the target in the README's table
STASH_URL=http://your-server:9999 STASH_API_KEY=… go test -tags integration ./...
```

## Tests

`go test ./...` must pass with **no outbound network**. Every test drives an
`httptest` stub; anything reaching a real server is a bug, and CI enforces it
with `offline-isolation`.

The integration suite (`-tags integration`) is read-only by contract: it
queries, and never creates, updates or deletes. `MetadataScan` is
deliberately not exercised there — a scan is an hours-long mutation against
someone's real library, so its request shape is pinned by unit tests and
checked against the server's schema instead.

## Moving to a new Stash release

`stash-release.yml` runs the live suites against a new Stash release every
Monday and opens an issue with what failed and what changed in the schema. The
same here, with `RIG_VERSION=v0.33.0` set for each: `dev/reset.sh`,
`dev/test.sh` and `dev/diff.sh`.

1. Replace the directory in `testdata/schema/` and `TestedStashVersion`, and
   run the tests: they list every request the new schema rejects and every
   field not handled yet.
2. Read what changed in the server's code too, not only in its schema.
3. Change the image in `dev/docker-compose.yml`, run `dev/reset.sh` and
   `dev/test.sh`, and update the README's version table.

## Adding to the surface

Two constraints are load-bearing, and both fail in ways that are hard to
attribute later.

**Dependencies stay small.** Take one when it does a job better than code
written here would, and list it with its reason in
[docs/design.md](docs/design.md#dependencies).

**A field the server lacks fails the whole query**, not just that field. The
target is one release — Stash 0.32.x — so a new scene field goes in
`SceneFields` if that server has it and it is cheap. There is no probe to hide
behind any more, and adding one back is a decision about supporting a second
server version, not about a field.

**The goal is the whole API.** A Stash call that is not wrapped is a to-do,
not a boundary — the two standing exceptions are raw SQL and `setup`, both
argued in [docs/design.md](docs/design.md). Wrapping a call means a typed
signature, the errors it can really return, a doc comment saying what it costs
and what it cannot undo, and an httptest-driven test. An untested wrapper is
worse than none, which is the only reason the list is not finished.

## Documentation

Explanations live in these files, not in code comments; keep comments in code
short.

- [docs/usage.md](docs/usage.md) — the API and how to use it
- [docs/design.md](docs/design.md) — why the client is shaped this way
- [docs/testing.md](docs/testing.md) — how the tests check requests against Stash's schema
- [docs/upgrading-to-v1.md](docs/upgrading-to-v1.md) — what a v0.11 or v0.12 caller changes for v1
