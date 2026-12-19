#!/bin/sh
# Rebuild the rig from nothing: wipe Stash's data and dev/scratch, start the
# pinned Stash, run its setup with a username and password, log in, mint an
# API key, scan and phash dev/media and dev/scratch, and write
# dev/credentials.env. See docs/testing.md.
set -eu
cd "$(dirname "$0")"
URL=http://localhost:9998
GQL=$URL/graphql
JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT

[ -d media ] || ./make-media.sh >/dev/null

gql() { # query [variables-json]
	body=$(jq -nc --arg q "$1" --argjson v "${2:-{\}}" '{query: $q, variables: $v}')
	resp=$(curl -sS -m 120 -b "$JAR" -H 'Content-Type: application/json' ${KEY:+-H "ApiKey: $KEY"} --data-binary "$body" "$GQL")
	if printf '%s' "$resp" | jq -e '.errors' >/dev/null 2>&1; then
		echo "reset: GraphQL error: $resp" >&2
		exit 1
	fi
	printf '%s' "$resp"
}

wait_job() { # id label
	i=0
	while :; do
		s=$(gql 'query($id: ID!) { findJob(input: {id: $id}) { status } }' "{\"id\":\"$1\"}" | jq -r '.data.findJob.status // "GONE"')
		case $s in FINISHED | GONE) return 0 ;; FAILED | CANCELLED) echo "reset: $2 $s" >&2; exit 1 ;; esac
		i=$((i + 1))
		[ "$i" -lt 180 ] || { echo "reset: $2 still $s" >&2; exit 1; }
		sleep 1
	done
}

docker compose down
mkdir -p _stash-data scratch
docker run --rm -v "$PWD/_stash-data:/d" -v "$PWD/scratch:/s" alpine sh -c 'rm -rf /d/* /d/.[!.]* /s/* /s/.[!.]*'
chmod 777 scratch
docker compose up -d

i=0
until curl -sf -m 3 -H 'Content-Type: application/json' -d '{"query":"{ systemStatus { status } }"}' "$GQL" >/dev/null 2>&1; do
	i=$((i + 1))
	[ "$i" -lt 60 ] || { echo "reset: Stash did not come up" >&2; docker compose logs >&2; exit 1; }
	sleep 2
done

PW=$(openssl rand -base64 18 | tr -d '/+=')
gql 'mutation($i: SetupInput!) { setup(input: $i) }' "$(jq -nc --arg pw "$PW" '{i: {
	configLocation: "/data/config.yml",
	stashes: [{path: "/media", excludeVideo: false, excludeImage: false},
	          {path: "/scratch", excludeVideo: false, excludeImage: false}],
	databaseFile: "/data/stash.sqlite", generatedLocation: "/data/generated",
	cacheLocation: "/data/cache", blobsLocation: "/data/blobs",
	storeBlobsInDatabase: false, initialUsername: "admin", initialPassword: $pw}}')" >/dev/null

curl -sSf -c "$JAR" -o /dev/null --data-urlencode username=admin --data-urlencode "password=$PW" "$URL/login"
i=0
until [ "$(gql '{ systemStatus { status } }' | jq -r .data.systemStatus.status)" = OK ]; do
	i=$((i + 1))
	[ "$i" -lt 60 ] || { echo "reset: Stash did not reach OK" >&2; exit 1; }
	sleep 1
done
KEY=$(gql 'mutation { generateAPIKey(input: {}) }' | jq -r .data.generateAPIKey)
# setup has no metadata directory, which a full export and import need.
gql 'mutation { configureGeneral(input: {metadataPath: "/data/metadata"}) { metadataPath } }' >/dev/null
[ -n "$KEY" ] || { echo "reset: no API key" >&2; exit 1; }

job=$(gql 'mutation { metadataScan(input: {scanGenerateCovers: true, scanGeneratePhashes: true, scanGenerateThumbnails: true}) }' | jq -r .data.metadataScan)
wait_job "$job" scan
job=$(gql 'mutation { metadataGenerate(input: {phashes: true}) }' | jq -r .data.metadataGenerate)
wait_job "$job" phashes

# Fictional fixtures the read-only suite looks for: a scene crediting a
# performer (with a stash id on an invented box), a studio and an aliased tag.
BOX=https://stashbox.rig.test/graphql
PERF=$(gql 'mutation($i: PerformerCreateInput!) { performerCreate(input: $i) { id } }' "$(jq -nc --arg box "$BOX" \
	'{i: {name: "Rig Performer", gender: "FEMALE", stash_ids: [{endpoint: $box, stash_id: "00000000-0000-4000-8000-000000000001"}]}}')" | jq -r .data.performerCreate.id)
STUDIO=$(gql 'mutation { studioCreate(input: {name: "Rig Studio"}) { id } }' | jq -r .data.studioCreate.id)
TAG=$(gql 'mutation { tagCreate(input: {name: "rig tag", aliases: ["rig alias"]}) { id } }' | jq -r .data.tagCreate.id)
SCENE=$(gql '{ findScenes(scene_filter: {path: {value: "wide-720p", modifier: INCLUDES}}) { scenes { id } } }' | jq -r '.data.findScenes.scenes[0].id')
gql 'mutation($i: SceneUpdateInput!) { sceneUpdate(input: $i) { id } }' "$(jq -nc --arg s "$SCENE" --arg p "$PERF" --arg st "$STUDIO" --arg t "$TAG" \
	'{i: {id: $s, title: "Rig Scene", date: "2026-01-02", performer_ids: [$p], studio_id: $st, tag_ids: [$t]}}')" >/dev/null

umask 077
printf 'STASH_URL=%s\nSTASH_API_KEY=%s\nSTASH_RIG=1\nSTASH_RIG_USER=admin\nSTASH_RIG_PASSWORD=%s\n' "$URL" "$KEY" "$PW" >credentials.env
gql '{ stats { scene_count image_count gallery_count } }' | jq -c '.data.stats + {rig: "ready", credentials: "dev/credentials.env"}'
