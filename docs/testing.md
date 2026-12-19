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

## Every input field can be set

`TestInputTypesCoverTheSchema` fills each Go input type completely by
reflection, renders it the way the client would send it, and compares the keys
with the schema's input type in both directions: every non-deprecated input
field must be reachable from Go, and nothing the Go type sends may be unknown
to Stash. A new field in a Stash release fails this test until the Go type
gains it.

## The schema files

`testdata/schema/v0.32.1/` is `graphql/schema/` from the Stash release this
module targets, unmodified (Stash is AGPL-3.0; see `testdata/schema/README.md`).
The directory carries its own `go.mod`, which keeps it out of the module zip
that dependents download; the tests read it from the checkout.
On a new target release, replace the directory, change `targetSchema` in
`schema_test.go`, and run the tests: every request the new schema rejects is
listed.

## Live suites

- `-tags integration` — read-only, against any real Stash
  (`STASH_URL`, `STASH_API_KEY`); see CONTRIBUTING.md.
