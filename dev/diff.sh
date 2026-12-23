#!/bin/sh
# Print how Stash's GraphQL schema at the tag RIG_VERSION differs from the saved
# one.
#   RIG_VERSION=v1.2.3 dev/diff.sh
set -eu
cd "$(dirname "$0")/../testdata/schema"
new=$(mktemp -d)
trap 'rm -rf "$new"' EXIT
git -c advice.detachedHead=false clone -q --depth 1 --branch "$RIG_VERSION" https://github.com/stashapp/stash "$new/server"
mv "$new/server/graphql/schema" "$new/schema"
diff -ruN -x LICENSE v* "$new/schema" | grep -vE '^(diff|\+\+\+) ' || true
