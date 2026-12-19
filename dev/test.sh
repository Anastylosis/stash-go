#!/bin/sh
# Run the live suites against the rig: the read-only one and the writing one.
#   dev/test.sh [go test flags…]
set -eu
cd "$(dirname "$0")/.."
[ -f dev/credentials.env ] || { echo "no dev/credentials.env; run dev/reset.sh" >&2; exit 1; }
set -a
. dev/credentials.env
set +a
exec go test -tags integration,integration_rw -count=1 "$@" ./...
