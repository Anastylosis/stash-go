# Design

Why the client is shaped this way, and what it deliberately does not do.

## It does not own the HTTP client

`WithHTTPClient` takes yours. The library ships a plain `http.Client` with a 30s
timeout and no retry.

A client library that bakes in its own retry policy fights the program using it.
One caller already has a pooled transport with backoff; another is inside a
request handler where a retry means a timeout; a third needs a proxy. None of
that is the Stash client's business, and all of it is expressible as an
`*http.Client`.

The cost is that the default is naive. That is the right default: obviously
insufficient beats subtly wrong.

## Dependencies

A dependency is taken where it does a job better than code written here would,
and only if it stays small: a client for one service should not drag a GraphQL
framework into someone's binary.

- `github.com/coder/websocket` — the websocket under the subscriptions. Small,
  no dependencies of its own. Pinned at v1.8.15: v1.8.16 and later declare
  `go 1.26`, which would raise the minimum Go of everything importing
  stash-go; take a newer one when the module moves its own `go` line.
- `github.com/vektah/gqlparser/v2` — **tests only**: checks every request the
  unit tests send against Stash's schema ([testing.md](testing.md)). It is not
  linked into anything that imports this package.

The queries are string constants. That is less elegant than a generated client,
but a generated client from Stash's full schema is enormous, regenerates on
every upstream change, and would make this package a code-generation project
rather than a library. Hand-written queries also make the wire format reviewable
in a diff.

## Errors are typed, not formatted

GraphQL returns HTTP 200 with an `errors` array. Distinguishing "your key is
wrong" from "this server is too old for that field" by substring-matching an
error message is unreliable, so both surface as values:

| type | meaning |
|---|---|
| `*APIError` | the server answered with GraphQL errors — a resolver failing (HTTP 200) or a query rejected before running (HTTP 400, `StatusCode`) |
| `*HTTPError` | a non-2xx response with no GraphQL errors in it; `StatusCode` and the start of `Body` |

### Sentinel errors for missing filter targets

Stash answers a filter naming a non-existent performer with **zero scenes and
no error**. A typo, a stray trailing space and a genuinely empty result are
indistinguishable — a caller exits 0 having done nothing, and reports success.

`FindScenes` resolves those names to IDs first and returns
`ErrPerformerNotFound` / `ErrStudioNotFound` when the lookup finds nothing. It
costs an extra round trip per named filter, which is worth it to turn a silent
no-op into an error.

### The API key is redacted from error text

Some GraphQL middlewares echo the request back on an auth failure, so the key
can appear inside `errors[].message`. Error strings get logged, printed to
stderr, and pasted into issues. Every message is scrubbed before it leaves the
client. A transport error whose text carried the key (a media URL Stash builds
with `?apikey=` in it) is wrapped rather than rebuilt, so `errors.Is`,
`errors.As` and `IsRetryable` still see the original; its own message is
unscrubbed, so print the error you were given, not what it unwraps to.

A response is read up to `DefaultMaxResponseBytes` (overridable with
`WithMaxResponseBytes`): a full page of scenes is large, but a runaway server
should not exhaust the caller's memory.

## Schema capability probing

GraphQL fails the **entire** query when it is asked for a field the schema does
not have. Against an older Stash, one optional field turns a working import into
a total failure with a message about the field, not about the version.

`Supports` introspects `Scene`'s field list once per client and caches it, so a
caller can ask before it commits to a selection set. The alternative — issue the
query, parse the failure, retry without the field — is slower and guesses at
error text. Only a successful introspection is cached: a failed
one (a cancelled context, a timeout, a server still starting) goes back to
that caller and the next call asks again. The fetch runs outside the lock, so
each caller waits on its own context alone, and callers racing on a cold cache
may each introspect once.

## One selection set, and where it stops

Every scene query sends the same field list. Per-call selection sets would let
each caller ask for exactly what it uses, at the cost of a query-building API,
a Scene type full of fields that may or may not be populated, and no single
place to check what this package requires of a server.

So the list is fixed, and the rule for adding to it is that the field must be
cheap and belong to the scene itself. Scene scalars (`code`, `director`,
`rating100`, `o_counter`), the video-file record including fingerprints,
captions, group membership and the playback counters all qualify — a consumer
doing duplicate detection needs hashes and resolutions, and one pushing
metadata pays a few hundred bytes per scene it ignores.

The rule used to have a second half — the field had to exist on every
supported server — and that is what kept `groups`, `play_count` and `captions`
out. Pinning support to one current release retired it. Captions in particular
were behind an introspection probe and an opt-in option for exactly this
reason; both are gone, and the field is simply in the set.

**The target is Stash 0.32.x, schema 86** — the release this is built and
tested against. Older servers are not supported and not worked around: a field
this asks for by name may have been renamed or absent, and GraphQL fails the
whole query rather than the field. `Supports` remains for a consumer that
wants to ask before reaching for something through `Execute`.

The set is exported as `SceneFields` so a consumer writing its own query still
decodes into `Scene` completely. A field list copied by hand is a field list
that drifts: the type gains a field, the copy does not, and the value is
silently zero.

## Partial updates

`SceneUpdate`'s optional fields are pointers and slices with `omitempty`, so an
unset field is absent from the JSON rather than sent as a zero value.

This is load-bearing. A metadata push that sets a title must not blank the
details, and the difference between "set this to empty" and "do not touch this"
is exactly the difference between a nil pointer and a pointer to `""`.

## What it does not do

**It does not download cover images.** An earlier version of this code fetched
an arbitrary scraped URL and base64-encoded it into the mutation. That needs
SSRF validation, a size cap, and a policy for expired signed CDN links — all
application policy, none of it about talking to Stash. `SceneUpdate.CoverImage`
takes a data URI the caller has already produced.

**It does not define an interface for "media manager".** Go's convention is that
consumers declare the interface they need, so a program that wants to swap Stash
for something else writes the two or three methods it actually calls and accepts
anything satisfying them. A shared interface package would be a coordination
point with no benefit.

**It wraps the whole schema, with three exceptions.** Every query, mutation and
subscription of the target release that Stash does not mark deprecated has a
typed call, except raw SQL, `setup` (both below) and `scrapeSingleGroup`, which
Stash answers with "not supported". Each wrapper is tested against the schema
offline and against a real server on the dev rig; an untested wrapper would be
worse than none, because a caller cannot tell the two apart until it fails.

**It does not hand you raw SQL.** Stash exposes `querySQL` and `execSQL`.
A Go client offering arbitrary SQL against somebody's library is a footgun
with no matching benefit, and `Execute` already covers the escape-hatch case
that motivates them.

**It does not set up a Stash.** The `setup` mutation writes the configuration
for a server that has none, naming directories on the server's filesystem that
a client cannot see, validate or create. `SystemStatus` reports `SETUP` so a
program can say what is wrong and stop, which is the useful half.

**Subscriptions run over a websocket, and reconnecting is the caller's.**
`WatchJobs`, `WatchLogs` and `WatchScanComplete` speak `graphql-transport-ws`
through the caller's HTTP client (its transport and proxy settings, without
its timeout, which a stream would trip). Each blocks and calls back rather
than handing out a channel, so nothing outlives the call. When the connection
drops they return the error; whether and how soon to reconnect is application
policy.

**It does not claim to support every Stash version.** Everything here is
verified against 0.32.x, schema 86. Older servers are likely to work and are
untested — see the version note in the README for why the hedge is real rather
than boilerplate.

## Versioning

stash-go follows semver for its **Go API**, and pins **one Stash minor release**
per stash-go minor release:

- **Patch** (1.0.1): fixes, no new surface, same Stash target.
- **Minor** (1.1.0): new surface, or a new Stash target. Retargeting is a
  minor because callers' code keeps compiling; what moves is which server the
  selection sets are written and checked against. A field Stash renamed is
  absorbed inside stash-go, not passed on as a signature change.
- **Major** (2.0.0): only for a Go API change that cannot be avoided, such as a
  Stash change with no compatible way to express it.

The selection constants (`SceneFields`, `PerformerFields`, …,
`ConfigurationFields`) are exported for queries of your own, and their values
grow whenever a Stash release adds a field; their exact text is not part of
the compatibility promise. Struct types gain fields the same way, so do not
compare them with `==`.

Stash patch releases do not change the schema in practice (the schema version
moves with the database migrations of minor releases), so one target covers
every 0.32.x. The README's table maps each stash-go minor to its Stash minor;
on retargeting, the steps are: replace `testdata/schema/`, run the tests (the
schema check lists every request the new schema rejects), fix, run the live
suite against the new release, add the row.

## Server-made URLs

Backups and anonymised copies are served from URLs Stash builds out of the
request it received. Behind a proxy, or with an external URL configured, such
a URL can name a host that answers browsers and not this process, so the
client keeps the URL's path and re-roots it on the address it was built with.

When a download dies of the HTTP client's own timeout, the error says so and
names `WithHTTPClient`: net/http reports that timeout as a wrapped
`context.DeadlineExceeded` too, and the fix (a client without a timeout) is
the opposite of the fix for an expired caller context.

## Pagination

`FindScenes` sorts by `path` ascending. Any stable sort would do; an unstable
one silently drops and repeats rows across pages as the server reorders.

`FindAllScenes` pages at 100. On a library of 60,000 scenes that is 600 requests and
several minutes, which is why it takes a progress callback and why cancellation
returns the partial result alongside `ctx.Err()` rather than discarding the work.
