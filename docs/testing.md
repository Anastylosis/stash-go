# Testing

## Every request is checked against Stash's schema

`go test ./...` runs offline against `httptest` stubs, so a stub alone cannot
tell a request Stash would accept from one it would reject: a misspelt field, a
required input left out or a null where the schema wants a list all pass.

`schema_test.go` closes that gap. Its `TestMain` replaces
`http.DefaultTransport` with one that parses each JSON GraphQL request on its
way to the stub and validates it with `gqlparser` against the schema in
`testdata/schema/` — the document itself and the variables it carries. The
tests run as usual; if any request failed validation, the run fails at the end
with every offending query and the reason.

So any wrapper exercised by a unit test is also proven to send something the
target Stash release accepts, field names, argument types, required inputs and
all.

Notes:

- Only clients using the default transport are checked. A test that passes its
  own `http.Client` with a custom `Transport` bypasses the check.
- Queries containing a few test-only names (`schemaExempt` in `schema_test.go`)
  are skipped: tests that deliberately send a field no server has.
- The check covers the request, not the response: decoding is still pinned by
  the stub bodies and, on a real server, by the integration suite.

## Every call reports its errors

Two properties are asserted across every method that talks to the server, found
by reflection so that none is forgotten: that it reports a problem rather than
returning a zero value and no error, against a GraphQL error, an HTTP 500, an
HTTP 401 and a body that is not JSON; and that it never lets the API key into
an error string.

## Every input field can be set

`TestInputTypesCoverTheSchema` fills each Go input type completely by
reflection, renders it the way the client would send it, and compares the keys
with the schema's input type in both directions: every non-deprecated input
field must be reachable from Go, and nothing the Go type sends may be unknown
to Stash. A new field in a Stash release fails this test until the Go type
gains it.

## Every field is read, or left out for a reason

`TestSelectionsCoverTheSchema` checks each object type's selection
(`SceneFields`, `PerformerFields`, …) against the schema: every
non-deprecated field is selected, or listed in the test as excluded with the
call that reaches it instead (a scene's markers, a group's scene list, …).
`TestSelectionsDecodeIntoTheirTypes` checks the other half — that every
selected field lands in the Go type — and `TestConfigurationFieldsSelectEverything`
does the same for the configuration tree. A new field in a Stash release
fails these until it is handled.

## The schema files

`testdata/schema/v0.32.1/` is `graphql/schema/` from the Stash release this
module targets, unmodified (Stash is AGPL-3.0; see `testdata/schema/README.md`).
The directory carries its own `go.mod`, which keeps it out of the module zip
that dependents download; the tests read it from the checkout.
On a new target release, replace the directory, change `TestedStashVersion`, and run the tests: every request the new schema rejects is
listed.

## The dev rig

`dev/` holds a disposable Stash pinned to the target release, for the live
suites and for trying things by hand:

```sh
dev/reset.sh   # wipe, start, set up, scan, seed; writes dev/credentials.env
dev/test.sh    # both live suites against it (extra go test flags pass through)
```

The rig listens on `http://localhost:9998` with authentication on (user
`admin`, a random password and an API key in `dev/credentials.env`, which is
gitignored), and a metadata directory set so full exports work. `reset.sh`
runs Stash's headless `setup` with an initial
username and password — new in 0.32 — then logs in and mints the key, so the
suites exercise the same API-key path a real deployment uses. It needs
Docker, `curl`, `jq` and `openssl`.

The library is generated, never copied from anywhere: `dev/make-media.sh`
renders it with the ffmpeg inside the pinned Stash image, byte-for-byte the
same on every run.

| file | what it is for |
|---|---|
| `multifile-take1.mp4`, `-take2.mp4` | identical bytes, so one scene with two files |
| `dupe-source.mp4`, `dupe-remux.mkv` | same frames, different container: a phash duplicate pair |
| `captioned.mp4` + `.en.srt` + `.funscript` | a caption track and an interactive scene |
| `wide-720p.mp4` | a 720p clip for resolution and duration filters |
| `images/`, `gallery-folder/`, `gallery-zip.zip` | 7 distinct images: two loose, three in a folder, two in a zip gallery |

`reset.sh` then seeds fictional records — "Rig Performer" with a stash id on
the invented box `https://stashbox.rig.test/graphql`, "Rig Studio", and the
tag "rig tag" aliased "rig alias" — credited on the 720p scene, so every
read-only test has something to find. `/media` is mounted read-only and
`/scratch` (`dev/scratch` on the host) writable, for tests that add, move and
delete files.

## Live suites

- `-tags integration` — read-only, against any Stash (`STASH_URL`,
  `STASH_API_KEY`), including a real library; it queries and never writes.
  Without a reachable server the whole suite skips.
- `-tags integration_rw` — creates, updates and deletes, and checks each
  change by reading it back (`rig_test.go`, and `rig_files_test.go` for what
  deletes, merges or moves). It runs only when `STASH_RIG=1`
  **and** the server's library paths are exactly the rig's `/media` and
  `/scratch`; anywhere else it refuses before writing anything. Each test
  removes what it created, so the suite can run repeatedly on one rig. It does
  not cover every call: stash-box lookups and submissions, package installs, a
  real migration and replacing the API key are checked offline only.

```sh
STASH_URL=http://your-server:9999 STASH_API_KEY=… go test -tags integration ./...
```

CI runs both on every push and pull request, in the `rig` job of
`.github/workflows/ci.yml`, with the same two commands — so a failure there
reproduces locally with `dev/reset.sh && dev/test.sh`.

Both run with the schema check of the unit tests, so every request a live test
sends is also validated against the target schema.

The writing suite has already caught what stubs could not: a selection field
the Go type never decoded, and an input field (`resume_time` on a scene
update) that Stash accepts and ignores.
