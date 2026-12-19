# Stash GraphQL schema

`v0.32.1/` is `graphql/schema/` from [stashapp/stash](https://github.com/stashapp/stash)
at tag `v0.32.1`, copied unmodified. It is licensed by its authors under the
GNU Affero General Public License v3.0; it is used here only as test data, to
validate the requests this module's tests send (see `docs/testing.md`).

The `go.mod` beside this file makes the directory a module of its own, which
keeps it out of the stash-go module zip: anyone depending on stash-go (MIT)
downloads none of these files. The tests read them by path from a checkout.
