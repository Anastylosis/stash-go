# Changelog

What changed in each release of stash-go, newest first. Breaking changes
come with before/after code in the upgrade notes where the repo has them;
how this file is kept is in [CONTRIBUTING.md](CONTRIBUTING.md#cutting-a-release).

## v1.2.0 (2026-12-31) — many scenes at once, waiting for jobs, identify rules

For Stash 0.32.x (schema 86), as v1.1.0. Nothing breaks. Go 1.26 is the minimum now.

- `WaitJob` follows a job until it ends. A job that failed is a `*JobError`, and one that
  Stash forgot, or replaced by another after a restart, is `ErrJobLost`
- `FindScenesByOSHash`, `FindScenesByMD5` and `FindScenesByStashID` look up many scenes, 50
  to a request
- `FindSceneSelecting` reads one scene with the fields you name
- `FindStudioIDByStashID`, as there is for performers
- `IdentifyOptions.Rules`: what one identify job may write, in place of the server's
  settings. Left empty it does the least: it creates nothing, keeps the cover and skips a
  scene with several matches
- `TestedStashVersion` is the Stash release this version was tested with

**Beware of a bug in Stash 0.32:** its option to tag scenes where a performer with a
one-word name was skipped can take all other tags off the scene. `Rules` does not offer it.
Without `Rules`, `MetadataIdentify` uses the server's settings, this one included.

## v1.1.0 (2026-12-21) — fixes from a full review

Targets Stash 0.32.x (schema 86), as v1.0 does. Nothing stops compiling;
docs/upgrading-to-v1.md lists what behaves differently.

Fixed, most important first: BackupDatabase and AnonymiseDatabase no longer
report an error after the server did the work; Migrate waits for the
migration and returns its failure; the Contains filters match _, % and "
literally instead of as wildcards; the API key no longer follows a redirect
to another host; keys and signatures in media URLs stay out of errors;
MergePerformers can keep a source's name; MetadataIdentify applies the
server's identify options to the sources you name; heights and weights in
feet, metres or pounds are no longer read as centimetres and kilograms; a
verified backup never overwrites an earlier one.

New: StartMigrate; Union carries groups, the production date and custom
fields.

Now refused: MergeFields when batch tagging studios or tags, which Stash
ignores and would replace; a username without a password in
ConfigureGeneral; auto-tagging with only paths; Fetch with no path.

Docs corrected: deleting a zip gallery deletes its images' records whatever
the options; a rescan brings back a deleted scene whose file is still there;
an update with an empty string clears the field; ConfigureDefaults replaces
each task's settings whole.

## v1.0.0 (2026-12-20) — the whole Stash 0.32 API, frozen

Targets Stash 0.32.x (schema 86). From here the API is frozen within v1:
nothing changes in a way that breaks a caller until v2. Coming from v0.11 or
v0.12, docs/upgrading-to-v1.md lists every change with before/after code.

Coverage: 61 of Stash's 62 queries, 122 of its 125 mutations and all 3
subscriptions, not counting deprecated ones. Left out on purpose: raw SQL,
setup, and scrapeSingleGroup, which Stash 0.32 answers with "not supported".

New: scene creation, bulk scene updates and the scene wall; play and o
history; the filename parser; scraping scenes, performers, galleries, images
and groups by installed scraper, stash-box or URL; DLNA, scraping, task and
UI settings, plugin settings and tasks, server directories; object export
and import as zip uploads, full metadata export and import; live job, log
and scan subscriptions over graphql-transport-ws; every remaining object
field; ClearFingerprints.

Changed: a query Stash rejects is an *APIError with its code; fingerprints
are set per type; SaveSceneFilter refuses fields it cannot save; date bounds
are exclusive together and validated; UpdatedAfter takes only RFC 3339;
Fetch and downloads report a login redirect as 401; Configuration returns
every setting but the credentials.

Fixed: identify with no sources uses the server defaults; MergeScenes
empties a list given empty; a missing scene marker is found == false; FindAll
returns what it collected when the context ends mid-request; the API key is
scrubbed from subscription and URL-parse errors while errors.Is/As still
work; scraped genders map to Stash's values; MoveFiles renames in place;
saved-filter items are written as the UI writes them; Watch ends with nil on
a clean close.

Every request in the unit tests is checked against Stash's schema, and CI
runs the read-only and writing live suites against a real Stash 0.32.1.

## v0.12.0 (2026-12-19) — Stash 0.32, the API v1.0.0 will freeze, MIT

Targets Stash 0.32.x (schema 86). This release breaks the v0.11 API on
purpose, ahead of v1.0.0; docs/upgrading-to-v1.md lists every change with
before/after code.

New: scene markers, groups, images and galleries (find, create, update,
clear, delete, bulk edits, sub-groups, gallery images, covers and chapters);
production dates, custom fields and every remaining input field on scenes,
performers, studios and tags; a Criteria passthrough on every filter;
IsRetryable; FindAll for performers, studios and tags.

Changed: update types are three-state everywhere (nil leaves, a value
writes, an empty list empties); Clear*Fields send null; lookups are named by
what they return (FindTag(id) gives the tag, FindTagIDByName gives an id);
substring filters match the whole phrase; career start and end replace
career_length.

Fixed: batch tagging without createParent, updating every package, a failed
first Supports poisoning the client, studio fields fetched and dropped.

Removed: Studios, Tags, Version, WithCaptions, SceneUpdate.ResumeTime.

Licence: MIT from this release; earlier releases were GPL-3.0-only.

Every request in the unit tests is checked against Stash's schema, and CI
runs the read-only and writing live suites against a real Stash 0.32.1.

## v0.11.0 (2026-12-06) — exact lookups, bulk edits for every entity, files and folders, scrapers

Sixteen commits. The headline is a correction: Stash compares a string with
EQUALS as SQL LIKE, so "_" and "%" in the value are wildcards and case is
ignored. Checked on a live 0.32.0 server, where a tag filter for "%" counts
every tag. FindTag, FindStudio, FindPerformer, FindTagByAlias and
FindPerformerByStashID each trusted the first row that came back, so a lookup
for "fss_import" could return another tag, and the Ensure helpers inherited
it. All five now page through the candidates and return only an entity whose
name, alias or stash id is the one asked for. Names and aliases fold case, as
Stash does for uniqueness; a stash id must match byte for byte. FindFile by an
id that does not exist now reports not found instead of an error.

New surface. LibraryPaths reads the configured library folders. Performers,
studios and tags gain the bulk edits scenes already had: add and remove tags,
aliases, urls and parents on many at once. AddSceneURLs and RemoveSceneURLs do
the same for a scene's urls. FindFiles, FindFolders and FindFolder walk the
library by file rather than by scene. ListScrapers, ReloadScrapers,
ScrapePerformerURL, ScrapeStudios and ScrapeTags cover scraper discovery and
the single-entity scrapers, alongside ScrapeSceneURL and RunPluginOperation.
Scene.TagIDs and Scene.PerformerIDs, AllPerformers, FindSavedFilterByID,
SceneStreams and MetadataCleanGenerated fill the small gaps; the last selects
nothing by default and has a dry run, because it deletes files from the
server's disk. Scene finders take a field selection and a page size, and the
/graphql endpoint is accepted as the server URL.

This release changes behaviour in three places, on purpose.

UpdateScene returns an error for a non-nil empty list field. It used to drop
the field and succeed, so a caller clearing a list was told it had worked.
Leave the slice nil to leave the list alone; use ClearSceneFields, or
SetSceneStashIDs for stash ids, to empty it.

The five lookups above return fewer matches than before: only exact ones. A
caller that leaned on a wildcard matching, or a test stub that answers a
lookup without the name, the aliases or the stash ids, now gets not found.

ClearSceneFields sends null for studio_id and rating100. It sent an empty
string, which Stash rejects for an ID and an Int, so clearing a studio never
worked.

Every new call's shape was checked against the schema of a live Stash 0.32.0,
and the read-only live suite passes there. The stated target is still Stash
0.31.1, schema 85. The bulk mutations and the scrapers were not executed
against a server, only checked against its schema.

A client built against v0.10.0 compiles unchanged. Check any UpdateScene call
that can pass an empty list, and any test double for the lookups.

## v0.10.0 (2026-08-28) — verified backups, tiers, merge union, filename parsing, updated_at

No breaking change; v0.9.0 callers need no edits.

## v0.9.0 (2026-08-24) — server administration, the file and merge surface, and one target: Stash 0.31.1

Seventeen commits, and the library now covers what an operator does as well as
what a cataloguer does. System status and the log ring, the general settings,
API key rotation, the installed and latest versions, every migration, the
anonymised database dump, the ffmpeg download, and the DLNA service with its
temporary IP grants. Files gain calls of their own — find one by id or by
path, move, reassign to another scene, re-fingerprint, pick a scene's primary
— and scenes gain merge, delete, duplicate detection, lookup by hash and by
path regex, and the library statistics. Scraping adds the stash-box batch
taggers and a multi-scene scrape that asks once for many.

Two of the additions are quietly wrong the obvious way. Stash has two
file-removal mutations whose names read backwards from what they do:
DeleteFiles deletes the video from disk and cannot be undone, while
DestroyFiles only drops the database row and leaves the video for the next
scan to find again. Both are wrapped, and both doc comments say which is
which. DeleteScene carries the same trap in miniature, so DeleteOptions
spells out what each flag destroys and what merely regenerates.

This release breaks one thing, narrowly. The library now states a single
supported server — Stash 0.31.1 — instead of hedging about older ones, and
ErrNoPackageManager goes with that hedge: a server too old to have a package
manager is no longer a server this supports. WithCaptions survives as a
deprecated no-op, since captions are now always selected, and SceneFields
widens to carry them along with groups and the play history — play_count,
play_duration, last_played_at and resume_time. Client.Supports remains, but
nothing here calls it any more.

A client built against v0.8.0 needs no edits unless it names
ErrNoPackageManager.

## v0.8.0 (2026-08-23) — performers, studios, tags, the metadata tasks, and stash-box submission

Everything a library needs to edit the entities it already reads: performers,
studios and tags all gain a full record, a partial update, a delete and a
merge. The metadata tasks — generate, identify, clean, auto-tag — join the
scan that was already there, with the jobs they return and a way to stop one.
Scenes can now be submitted to a stash-box as drafts, and their fingerprints
with them.

Nothing breaks: every existing call keeps its signature and its behaviour.
Scene.Studio and Scene.Tags gain fields but are still populated with only an
id and a name by the scene queries, which is what they always carried.

Three of the additions exist because the obvious way is quietly wrong. A
partial update cannot empty a field — omitting is how it leaves things alone —
so ClearSceneFields, ClearPerformerFields, ClearStudioFields and
ClearTagFields send the field with the empty value its type wants. Every
generate flag defaults to off, because a generate across a library is hours of
work nobody asked for. And the three tasks that write data say in their doc
comments what they overwrite, since clean deletes the records of files it
cannot find and an unmounted drive looks exactly like a library whose files
were all deleted.

A client built against v0.7.0 needs no edits.

## v0.7.0 (2026-08-23) — database backup, the package manager, stash-box scraping and saved filters

Fourteen commits' worth of new surface, none of it breaking: every existing
call keeps its signature and its behaviour.

Three of the additions exist because the obvious way is quietly wrong.
Saved filters store their criteria in a different notation from the one
queries use, and Stash accepts the query notation and then shows a filter
that does nothing. SceneUpdate omits empty fields, so it cannot clear a
list — removing a scene's last stash id through it silently does nothing.
And SceneUpdate.TagIDs replaces rather than adds, so AddSceneTags goes
through the bulk update's ADD mode instead.

A client built against v0.6.0 needs no edits.

## v0.6.0 (2026-08-22)

Captions, plugin settings, and the scan/job pair.

Scene.captions arrives behind WithCaptions(), so a client that does not want
it pays no introspection request. Existing callers are unaffected: the
default selection set and its request sequence are unchanged.

## v0.5.0 (2026-08-10) — galleries, HasStashID, exported SceneFields

- add galleries and export the scene selection set

## v0.4.0 (2026-08-10) — carry files and full scene metadata

- Report coverage to Codecov
- Add CI and coverage badges
- watch the shared workflow refs for a major bump
- carry files and full scene metadata in the shared selection set
- add read-only integration tests against a live server

## v0.3.0 (2026-08-07) — session cookie auth

- Support Stash's plugin session cookie

## v0.2.0 (2026-08-07) — structured GraphQL errors

- Grant id-token so the shared workflow can start
- Add a release workflow
- Keep GraphQL error structure and the HTTP response body

## v0.1.0 (2026-08-07) — initial release

- Add GPL-3.0-only license
- Go client for the Stash GraphQL API
