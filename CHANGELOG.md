# Changelog

All notable changes to **schooltools** are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **Archive liveness tracking (schema v5).** Topics, files, and courses that
  D2L has deleted are now marked `removedAt` and kept on disk instead of
  silently lingering or aborting the pass:
  - `archive update` marks a topic removed when a successful TOC no longer
    lists it, and clears the mark if it reappears. A course missing from
    `manageCourses` on a full pass (or whose TOC returns 404) is marked
    removed and the pass continues with the remaining courses.
  - `archive` (status), `archive list`, and `archive find` show a `state`
    column/field (`active` / `removed`) and report removed counts;
    `archive find --state removed` lists deleted-but-kept topics.
  - The store is append-only: a removed topic's current blob and full
    revision history stay reachable.
- **Per-revision on-disk paths.** `archive show <ref>` now lists every
  metadata and body revision with its absolute path and whether it still
  exists (`[exists]` / `[missing — pruned]`), marking the current one with
  `*`. `--json` returns enriched `versions` / `bodyVersions` (with `path`,
  `exists`, `current`); `--plain` emits one TSV row per revision. Revisions
  are addressed by the id shown (metadata uuid, body sha256) via
  `archive cat` / `archive path`, which now report a clear "pruned" error
  for a revision whose blob is gone.

## [0.4.0] - 2026-11-17

### Added
- **Content progress commands** (write your own per-topic progress record
  — the data behind Content Statistics / Class Progress). Nothing is ever
  written without running one of these:
  - `content progress <topicId> --course <id>` shows the current record
    (read-only).
  - `content done <topicId> --course <id>` marks a topic as done.
    `--date <ISO8601>` backdates the completion timestamp; `--undo`
    clears the completion and its date.
  - `content viewed <topicId> --course <id>` sets visits and/or records
    viewing time. `--set-visits N` sets the count to exactly N — topics
    not at N are changed, including topics above N (reducing);
    `--min-visits N` raises only. `--time 15m` records viewing time,
    which the server clamps to the gap since the record's last visit
    (the effective value is always reported); `--wait` sleeps out the gap
    and re-posts until the full amount is credited.
  All writes send the full userprogress block, echo the server's
  effective record, and attach the `X-Csrf-Token` header the tenant
  eventually requires (re-scraped from `/d2l/home` on a 403 retry).
- **`archive update` progress pass.** Opt-in flags `--mark-unvisited
  visited|completed`, `--min-visits N` and `--set-visits N` write
  content-progress records in bulk across every topic in scope (one write
  per topic, and only for topics that would change). `--mark-unvisited`
  touches only topics you have not visited, `--min-visits` raises topics
  below N to N, and `--set-visits` normalizes every topic to exactly N
  visits. `--dry-run` prints the plan without writing. Plain
  `archive update` (and every other command) never writes progress.
- `archive update` spaces its D2L requests out instead of firing them as
  fast as the network returns them. Each gap is a randomized duration in
  `[N, 2N)` rather than a fixed `N`, so consecutive requests don't land in
  an evenly-spaced pattern. Tunable with `--request-interval`; the default
  is 50ms and `--request-interval 0` disables pacing entirely. Because the
  gap is measured from the previous request's start, a slow response
  already satisfies the floor and costs no extra wall-clock.
- `archive update` now retries throttled and temporarily-failing requests
  (HTTP 429 and 5xx) for up to 3 attempts with exponential backoff, jitter,
  and `Retry-After` support in both delta-seconds and HTTP-date form.
  A `Retry-After` hint is capped at 60s so a hostile or broken value cannot
  stall a pass. Permanent failures (404, 400) and expired sessions are
  still not retried.
- **PowerSchool MyCBE support (`sis` command tree).** The CBE parent/student
  portal (https://sis.cbe.ab.ca) is now a first-class surface:
  - `sis login` / `sis logout` — session-cookie auth against MyCBE
  - `sis whoami` — student profile and section count
  - `sis years` — academic-year picker
  - `sis grades` — enrolled classes for the active year
  - `sis grades --marks` — current T1/S1 course marks from the guardian
    "Assignments & Grades" page
  - `sis standards` — rubric outcomes per section
  - `sis standard-grades` — outcome grades with proficiency codes and
    calculated percentages
  - `sis assignments` — posted assignments with due dates, categories,
    scores and flags; bounded per-cell fan-out
  - `sis scale` — the CBE High School Proficiency Scale
  - `sis school` — per-school config
  The `.env` file is optional for read-only commands; only login and the
  401/403 re-auth path need credentials. Every `sis --json` payload is a
  `count` envelope with snake_case keys.

### Changed
- **Output overhaul across every command.** Human-readable output is now a
  rendered report instead of raw JSON dumps and tab-separated rows. A new
  `internal/render` package provides the shared language: `Title` (bold
  heading + rule), `Section`, aligned `KV` key/value panels, width-aware
  `Wrap`, `Bullets`, `Empty`, `Hint` (`→ …`) and `Note`. Lists become real
  `internal/table` tables; detail views become key/value panels.
  Colour is applied only on a TTY and honours `NO_COLOR`; all wrapping is
  terminal-width aware.
- **Times are human and local.** Dates render as `Mon, Jan 2 2006, 3:04 PM`
  with a relative suffix (`2 days ago`, `in 3 days`), and datetimes are
  converted to the local timezone. Date-only values such as `2026-10-02`
  are *not* shifted, so an award issued on Oct 2 still reads Oct 2.
  Availability windows render as `Jan 2 → Feb 3  ·  closes in 3 days`.
- **`get` commands are proactive.** `assignment get`, `quiz get` and
  `course get` fetch their related records and render one report:
  - `assignment get <folderId>` shows the folder, its availability window,
    instructions and attachments, the **full rubric** (criterion names,
    levels, per-criterion max), your submissions with their files and the
    exact `download` command for each, and the released feedback with the
    rubric mapped onto criterion names — e.g. `13 / 14 points → Level 4`.
  - `quiz get <quizId>` shows the quiz plus your attempts, attempts used
    against the allowance, best score, time limit and grade-calculation
    method.
  - `course get <orgUnitId>` shows the term, dates, access, what needs
    your attention (`updates/myUpdates` counts), at-a-glance counts for
    assignments / quizzes / grades / news, and the latest announcements.
  Related lookups run concurrently (bounded worker pool) and degrade
  quietly when D2L refuses. Pass `--no-related` on `assignment get`,
  `quiz get`, `quiz list`, `course get` and `course list` to fetch only
  the primary record.
- **`--json` emits envelopes.** Every list-shaped `--json` output is now
  `{"count": N, "items": [...]}` rather than a bare top-level array, per
  `AGENTS.md`. This closes known-issues #9 and #11. Aggregated `get`
  output is a single object with named sub-objects (`folder`,
  `submissions`, `feedback`, `quiz`, `attempts`, `news`, `related`).
  **This is a breaking change for scripts that read a bare array.**
- **Module path renamed** `github.com/aarav/schooltools` →
  `github.com/IamCoder18/schooltools`, matching where the repository is
  actually hosted. The old path never resolved (it 404s on GitHub), so
  `go install github.com/aarav/schooltools@latest` could not work — the
  README's `go install .` was the only way in. Import paths in every file
  follow the module path, so this is a large but purely mechanical diff.
  It also repairs the repository's own doc links (`SECURITY.md`, the
  release-compare URLs), which pointed at the same dead path.
  **Breaking:** anything importing the old path must update.
- `course list` gained an `Activity` column summarising what needs you per
  course (quizzes to try, feedback to read, unread posts) from a single
  `updates/myUpdates` call.
- `whoami` reads `/d2l/api/lp/<lp>/users/whoami` instead of scraping
  display-name HTML out of `/d2l/home`, and reports identifier, unique
  name, user id and profile id.
- `news` lists show posted date, relative age and pinned/draft status in a
  table; `news get` renders the announcement body as wrapped prose plus
  attachment download commands, instead of dumping the raw JSON record.
- `grade`, `discussion`, `calendar`, `due`, `overdue`, `update`, `feed`
  and `award` all render tables or panels with real column headers.
  `calendar` groups events by day with a `Mon, Oct 26  ·  in 5 days`
  heading per group and handles both all-day and timed events.
- `quiz list` shows status, due, attempts allowed, time limit and best
  score per quiz.
- Empty states are a dim sentence (`No feedback released yet.`) rather
  than a bare `0 items` count line, and reports end with a `→ schooltools
  …` hint for the most likely next command.

### Fixed
- `assignment`, `quiz` and `course` decoded D2L responses with structs
  that did not match the Valence contract, so most fields silently read as
  zero values. The folder record's `Description`/`StartDate`/`EndDate`
  were renamed to `CustomInstructions` and `Availability.{Start,End}Date`,
  the entire `Assessment.Rubrics` block was missing, and the quiz record's
  `TimeLimit`/`AttemptsAllowed` did not match `SubmissionTimeLimit` and
  `AttemptsAllowed.{IsUnlimited,NumberOfAttemptsAllowed}`. Quiz attempts
  used `Id`/`StartDate`/`EndDate`/`MaxScore`, none of which exist on
  `Quiz.QuizAttemptData` (`AttemptId`/`Started`/`Completed`, no max).
  All three now decode the real envelopes.
- `assignment submissions` decoded `mysubmissions/` as a flat submission
  array; the route actually returns `EntityDropbox` records carrying the
  submission **files** (`FileId`, `FileName`, `Size`), the submission
  comment, and any published feedback together. Submissions now list their
  files with the exact `assignment submission … download …` command for
  each.
- `assignment feedback` rendered rubric criteria as bare numeric ids
  (`criterion 1141663: 1`) even though the folder record carries the full
  rubric. It now resolves criterion names, level names and per-criterion
  maximums, and computes the overall score out of the real total.
- `assignment get` returned the raw folder JSON whether or not `--json`
  was passed. `course get`, `quiz get`, `quiz attempt`, `content get`,
  `news get`, `grade get` and `award get` had the same problem — `--json`
  was a no-op for output shape. All now render a report by default and
  only emit JSON under `--json`.
- HTML-to-text conversion left non-breaking spaces (`&#160;` / `&nbsp;`)
  in the rendered body, which broke word wrapping in announcement bodies
  and rubric feedback.
- `quiz attempts` reported a bare `403` as a hard error; the message now
  explains that students cannot read a quiz's attempts and points at
  `grade` instead. `quiz get` likewise suggests `grade` when the attempts
  lookup is refused, rather than hinting at a command that will also fail.
- `course get` failed outright for students because CBE returns 403 for
  `/courses/<id>`; it now falls back to the enrollment record and says so.
- `assignment feedback` crashed with
  `cannot unmarshal object into ... Feedback.Feedback of type string` on
  any actually-graded folder: D2L returns `Feedback` as a `{Text, Html}`
  object, names the grade symbol `GradedSymbol` (not `GradeSymbol`), and
  additionally carries `IsGraded`, `RubricAssessments`, `Files`, and
  `Links`, none of which the struct had. The command now decodes the
  real envelope and renders score / grade symbol / status / comment /
  per-rubric overall and per-criterion scores (with note text) in the
  default view; `--json` emits the full envelope.
- `assignment feedback <folderId> me` put `me` in D2L's entityType
  URL slot, built `feedback/me/me`, got a 404, and reported "No
  feedback for this folder (no submission to grade yet)" — a false
  negative on a graded folder. `me` is now recognized in the entityType
  slot and resolves to the caller's own id, like the bare
  `assignment feedback <folderId>` invocation.
- `assignment submissions` and `assignment feedback` mapped any HTTP 403
  to "you have not submitted yet" / "no submission to grade yet". On a
  folder whose availability window has closed (its `EndDate` passed),
  D2L refuses the submissions reads with 403 while the work is fully
  recorded — the messages were unprovable false negatives. Both now
  report the refusal and point at the availability window instead; 404
  on the feedback route alone still means "nothing graded yet", since
  feedback on a live folder reads 200 even inside the wall.
- `assignment feedback <folderId> <entityId> download <fileId>` ignored
  the `<entityId>` positional and always downloaded the caller's own
  attachment (it unconditionally resolved whoami). The positional is now
  honored, `me` defaults are optional, and the 4-arg form validates the
  `download` slot; the command takes 3 args ("mine") or 4.
- The `assignment` package doc showed `--course` before the subcommand
  (`assignment --course <id> list`), which cobra rejects; examples now
  use `assignment list --course <id>` etc.
- `archive update` leaked a connection per TOC fetch and per course-list
  page: the response body was decoded but never closed. Retries made those
  leaks multiply, so they are closed now.

### Security
- Test fixtures are synthetic. They assert the field mapping D2L → CLI,
  not any particular string, so they carry no real student names, user
  ids, assignment titles or teacher feedback. Keep it that way when
  adding new fixtures.
- `token --json` printed the raw OAuth **access token** to stdout. That
  violates `SECURITY.md` ("the Bearer token … never goes to stdout"), and
  made the command unsafe to use in a pipeline, a script log, or a shared
  terminal scrollback. `token --json` now emits `"[redacted]"` for both
  `access_token` and `refresh_token` and keeps every other field. The
  human-readable `token` output was already redacted and is unchanged. If
  you need the raw token for tooling, read `~/.config/schooltools/token.json`
  directly rather than parsing command output.

## [0.3.0] - 2026-10-15

### Added
- `archive` (bare) prints a one-shot status: schema version, last update
  freshness warning, courses/topics/file-topics counts, `N of M file
  topics have bodies`, on-disk blob bytes, lock state, and 2–3 `try:`
  hints. Empty state prints *"No archive yet — run `schooltools archive
  update`."* This replaces the previous behaviour where the bare command
  silently started a mutating pass.
- `archive update [courseId...]` is the new name for the fetch pass
  (`schooltools archive 12345`). Scope can be set positionally or via
  repeated `--course`. `update` converges: it fills in any File topic
  whose body is missing on disk even when its metadata is unchanged
  (was a permanent hole for 8 of 284 file topics in the live store).
- `archive update --dry-run` is the new preview — writes nothing (no
  index, no directory, no metadata fetch), shows the same plan table
  as the old `--diff`. `--no-bodies` opts out of body downloads
  (metadata only).
- `archive find [query...]` walks the archive index once (single load)
  and matches topics whose title, URL, or type contains all
  whitespace-separated tokens (AND, case-insensitive). Filters:
  `--ext <pdf|docx|…>`, `--type File|Link`, `--with-bodies`,
  `--missing-bodies`. Replaces the previous `archive files` enumeration
  and provides a `--plain` TSV stream for `fzf | xargs archive cat`.
- `archive show <ref>` prints one topic record + current blob pointers
  + version history. `<ref>` is auto-detected from a numeric topicId,
  a 32-hex metadata UUID, or a 64-hex body SHA-256.
- `archive cat <ref>` writes a topic's bytes (File topics) or pretty
  JSON (everything else) to stdout — merges `archive read` and
  `archive body`.
- `archive path <ref>` (unchanged behaviour) with the new ref grammar.
- `archive export [ref...] --out DIR [--flat] [--dry-run]` copies file
  bodies out as `<CourseCode>/<Sanitized Title>.<ext>`, with
  collision-safe ` (2)` suffixes. Pass refs to copy just one.
- `archive prune [--delete] [--wait]` is now under the `archive` group.
  Plan-only by default — `--delete` applies. After pruning, every
  per-course index record points at a blob that exists on disk, so
  `archive show` can never print a dead uuid (fixes the dangling-pointer
  bug in the old top-level `prune`).
- `archive verify [--deep]` checks pointer resolution, dangling
  version records, missing body blobs, per-course index parse, missing
  course directories, schema-version compatibility, and orphan blobs.
  `--deep` re-hashes body contents. Exits 0 / 1; JSON envelope.
- Persistent flags on the `archive` group: `--dir`, `--json`,
  `--plain`, `--quiet`/`-q`, `--no-spinner`, `-v`/`--verbose`, and
  `--course` (repeatable). The short `-e` flag for `--env-file` is
  removed.
- JSON envelopes everywhere: collections are `{count, items, ...}`,
  records are objects, summaries are flat objects. `--plain` TSV is
  available on `list`, `find`, `show`, `export --dry-run` for
  pipelines (`fzf`, `cut`, `xargs`).
- `internal/archive.Store` loads the global index plus every per-course
  index exactly once and serves O(1) topic / metadata-uuid / body-sha
  lookups. `archive find`, `archive show`, `archive cat`, `archive path`,
  `archive verify`, and `archive export` all use it, so repeated queries
  never re-read the per-course indexes.
- `internal/archive.Verify`, `internal/archive.Export`,
  `internal/archive.PrunePlan`, `internal/archive.Prune`,
  `internal/archive.OpenStore`, `internal/archive.LoadStatus` are the
  new public API in `internal/archive/`.
- `internal/archive.WaitLock` blocks on the archive lock for `--wait`.
- `news list` subcommand (alias for the root `news` command) for
  discoverability, and `news --until <iso>` to complement `--since`.
- `news --body-format text|html|both` to flatten the `{Html,Text}` body
  shape into a single string for `--json` consumers.
- `archive files [--ext <ext>] [--course <id>] [--with-bodies] [--json]`
  has been removed; use `archive find --type File [--ext ...]` instead
  (KNOWN_ISSUES #18).
- `archive path --kind metadata|body` to force a specific blob kind when
  auto-detection is ambiguous (KNOWN_ISSUES #20).
- `archive cat <ref>` now defaults to the archived file body for
  File topics, falling back to the metadata blob when no body is archived
  or `--meta` is passed (KNOWN_ISSUES #5).
- `archive show <ref>` accepts the topicId alone and performs a global
  reverse lookup; `--course` is now an optional hint, not a hard
  requirement (KNOWN_ISSUES #6).
- `archive path <ref>` resolves to the body path for File topics with
  an archived body, otherwise the metadata path (KNOWN_ISSUES #5).
- `token --refresh` mints a fresh Brightspace OAuth token using the saved
  session cookies — no full SAML re-login required (KNOWN_ISSUES #14).
- `content --timeout <duration>` aborts the live TOC fetch after a
  deadline (default 60s) and prints a hint pointing at `--archive` when
  the limit is hit (KNOWN_ISSUES #15).
- `internal/archive.FindTopicID` exposes the global `topicId → courseId`
  reverse lookup as a reusable helper.
- `internal/archive.FileTopics` enumerates File-type topics across the
  archive with optional extension / body filters.

### Changed
- `archive list` table now reflects real per-course topic counts and
  TOC-fetched timestamps after a real update pass. The `--diff` /
  `update --dry-run` preview no longer writes the index — TOC timestamps
  land only after a real update pass (KNOWN_ISSUES #1).
- `archive` body-tracking math no longer conflates "absent" with
  "unchanged" — first-ever File topics now count as `BodiesFetched`,
  not `BodiesReused` (KNOWN_ISSUES #3).
- `archive update` body downloads now converge: any File topic whose
  body is missing on disk (or whose `CurrentBody` is empty) is
  re-fetched even when the metadata is unchanged (previously a
  permanent hole).
- `prune` (moved under `archive prune`) is plan-only by default and
  requires `--delete` to apply. After pruning, the per-course indexes
  no longer carry version records that point at deleted blobs.
- SchemaVersion bumped 3 → 4 because prune now trims version/bodyVersion
  records in the same pass.
- `archive` body summary line is suppressed when no bodies were
  attempted this pass, so cron output no longer says
  "0 new, 0 unchanged" before any download has happened
  (KNOWN_ISSUES #17).
- `news --json` now wraps items in an envelope `{news, count, since,
  until, courseCount, courses, perCourse}`; `Body` is flattened to a
  string field per `--body-format` (KNOWN_ISSUES #9, #10).
- `news get <id>` (and `news attachment`) auto-discover the owning
  course across all enrolled courses when `--course` is omitted
  (KNOWN_ISSUES #7).
- `content --json` wraps items in `{courseId, count, items, source}`
  for both the live and archive-backed paths (KNOWN_ISSUES #11).
- `content --tree` renders File-type topics as `[File.pdf]` /
  `[File.docx]` etc. using the URL extension (KNOWN_ISSUES #12).
- `doctor` reports SAML and Brightspace token expiry alongside
  `hasValidSession()`, and emits actionable warnings ("re-login
  required" or "try `schooltools token --refresh`") when they are out
  of date — no more false-positive valid session when the bearer has
  expired (KNOWN_ISSUES #13).
- `internal/tree.Options` gained `TopicLabelHook` so callers can attach
  extra context (file extensions, etc.) to the type bracket without
  coupling the renderer to URL parsing.
- `internal/login.MintTokenFromSavedSession` is the new public entry
  point for token refresh, exposed through the `token --refresh`
  command.
- The systemd timer unit now executes `archive update --no-auto-refresh`
  (previously the mutating bare `archive`); the "no silent reauth"
  guarantee from the old unit template is preserved via `--no-auto-refresh`.

### Fixed
- **P0:** `archive prune` (was top-level `prune --dry-run`) was
  documented as a no-op preview but actually deleted blobs. `PrunePlan`
  is now the read-only planner; `Prune` requires `--delete` and is the
  only thing that removes files.
- **P0:** `prune` previously deleted every `.bin` body blob, including
  the live `CurrentBody` of every File topic — the `live` set only
  contained metadata UUIDs and the body-blob extension was never
  matched. `Prune` now keeps every blob (metadata and body) that is
  referenced by any current pointer.
- **P1:** `prune` left `Versions` / `BodyVersions` records pointing at
  deleted blobs (dangling pointers). `Prune` now rewrites per-course
  indexes in the same pass, so `archive show` can never print a dead
  uuid. After pruning, the global index is bumped to SchemaVersion 4
  so the new shape is detected on next read.
- **P1:** Bodies that failed to download (or were skipped because the
  metadata was unchanged) stayed missing forever. `archive update`
  now retries every File topic whose body is absent on disk, even when
  the metadata hasn't moved.
- **P1:** `archive update --dry-run` no longer takes the archive lock,
  so concurrent dry-runs (or a dry-run against an in-flight real run)
  return the planned plan instead of `ErrAlreadyRunning`. The preview
  also honours `--no-bodies` so body counts match a real update pass.
- **P1:** `archive verify` reported existing v3 stores as invalid
  indefinitely because the SchemaVersion field was only read, never
  written. `Run` and `Prune` now stamp `idx.Version = SchemaVersion`
  on every successful save, so the index converges to v4 the first
  time either runs.
- **P1:** `archive cat --meta` on a File topic pointed at the body SHA,
  not the topic's metadata UUID, so the wrong blob was loaded.
  `--meta` now requires a topic reference and uses its `Current`
  metadata pointer.
- **P1:** Bare `archive` (and `archive verify`) used to create
  `archive.lock` and its parent directory just to read its state.
  Status now inspects the lock file read-only without side effects.
- **P2:** `news list --course` was rejected because `news` subcommands
  wired shared flags with cobra `AddFlagSet`, which doesn't rebind
  package variables. Subcommands now register shared flags directly
  via `registerNewsFlags`.
- **P2:** `CourseOrgIDsCSV` (used as the default scope for cross-course
  news, grade finals, etc.) only fetched the first page of
  `manageCourses`, so older enrollments were invisible. It now follows
  every page (pageSize 200) and stops on a `PagingInfo.HasMoreItems`
  envelope when present.
- **P2:** `--plain` TSV output was emitted through `tabwriter`, which
  was both a lint violation (unchecked write error) and brittle when
  titles contained embedded tabs or newlines. Output now goes through
  a `tsvWriteLine` helper that sanitises every field.
- **P2:** `archive export` silently dropped refs that failed to
  resolve instead of returning an error. It now returns the first
  failure with the offending ref. Missing body blobs are recorded as
  `skipped-missing-body` in dry-run output too. `copyFile` now reports
  close-time write errors.
- **P2:** `archive find --missing-bodies` counted non-File topics with
  an empty `CurrentBody`. The filter now requires `Type == "" ||
  Type == "File"` before counting a topic as missing.
- **P2:** `token --refresh --json` ignored `--json`. Now emits the
  token record as JSON and skips the human-readable line.
- **P2:** `doctor` conflated "SAML expired" and "Brightspace token
  expired" advice, and told users to `token --refresh` even when the
  saved session was already gone. The two warnings are now
  independent and `token --refresh` is only suggested when both the
  session is valid and a `RefreshToken` is recorded.
- **P2:** `content --tree --depth N` rendered `depth=N+1` levels
  because `printTree` was passed the original module list. Modules
  are now pruned before rendering and `tree.Options.MaxDepth` caps
  both modules and topics. Topic-label extension parsing now uses
  `url.Parse(...).Path` so query strings and fragments don't leak
  into the `[File.<ext>]` bracket.
- **P2:** Cross-course `news list` returned a successful empty list
  even when every per-course fetch failed. It now returns an error
  unless at least one course's fetch succeeded.
- **P2:** `Execute()` printed the error twice when a JSON-mode
  command emitted its own `{"error": …}` envelope and the wrapped
  sentinel `*jsonError` was still matched by `errors.As`. We also
  suppress on `errors.Is(err, errJSONShown)`.
- **P2:** `token --refresh` minted a token from an empty jar when the
  `session.json` was missing. It now treats an empty jar the same as
  a missing one and asks the user to run `schooltools login`.
- **P2:** `systemd status` did not flag a unit file whose `ExecStart`
  pre-dates the `archive update` redesign. Such installs run the
  legacy bare `archive` command, which silently stops being a valid
  operation. `Query()` now appends the migration warning to
  `Status.Warnings` (a dedicated field) so the unit path stays a real
  filesystem location.
- Errors now print exactly once: cobra's default `Error:` echo is
  silenced (`SilenceErrors = true`) and `Execute()` prints the message
  once to stderr. JSON-mode commands emit `{"error": …}` to stdout
  instead.
- `archive export`'s suffix search used `os.Stat`, so a dangling symlink
  at the chosen filename was treated as a free slot and the subsequent
  `O_CREATE|O_EXCL` open then aborted the export. `uniqueDest` now
  uses `os.Lstat`, matching what `copyFile` sees, so dangling symlinks
  bump the suffix like any other occupied destination.
- **P2:** `archive lock` checked the PID written in `archive.lock`
  *after* `flock` already succeeded. A successful flock is itself proof
  that no other process holds the lock, so the PID check only mattered
  when PID reuse caused the recorded PID to look alive. We now truncate
  the PID file on `Release()` (before `LOCK_UN`) and drop the
  post-flock alive check, fixing the spurious `ErrAlreadyRunning` that
  `--wait` saw immediately after the previous holder released.
- **P2:** `TestRepro_Issue20_BodyAndMetaPathDistinct` saved fixtures
  but had no assertions, so it passed regardless of how `archive path`
  resolved. It now actually opens the store and asserts that
  `Resolve("42", "")` returns the body kind/SHA while
  `Resolve("42", "metadata")` returns the metadata UUID.
- **P2:** `TestRepro_Issue4` masked a body-download regression with
  `t.Skip` when `BodiesFetched == 0`. The skip is now `t.Fatalf`, so
  any future regression fails the test instead of being silenced.
- **P2:** `content --depth` silently ignored negative values. It now
  returns an explicit error so a typo (e.g. `--depth -1`) doesn't
  quietly fall through to "no limit".
- **P2:** `news list` filtered `--until` results with a raw
  ISO-8601 string compare, which breaks for timestamps with a
  fractional-second component or non-Z timezone. The check now parses
  the dates with `time.RFC3339Nano` / `time.RFC3339` and falls back to
  string compare only on unparseable values.
- **P2:** `news list` defaulted an HTML-only body to returning raw
  HTML as the text body. The text field is now empty when the news
  item has no `Text` companion; users can pass `--body-format html`
  or `--body-format both` to see the HTML.
- **P2:** `token --refresh` looked for session cookies at
  `ua.D2LBase` and `ua.LoginEndpoint`, but those URLs don't actually
  receive the cookies that `mintBrightspaceToken` depends on. The
  probe now checks `/d2l/home` and the OAuth token endpoint, so the
  empty-jar detection matches the cookie domains the request really
  uses.
- **P2:** `archive prune` silently swallowed a failed `LoadIndex`
  after the apply pass, so the global index never converged to v4
  when the read failed. The load error is now returned with context,
  and the missing-blobs-dir branch also bumps `idx.Version` so the
  schema converges even on stores that never created `blobs/`.
- **P2:** `archive export` overwrote existing destination files
  (`O_CREATE|O_TRUNC`) and only deduplicated names that the in-memory
  `used` map had already seen. Existing files on disk were treated as
  fresh writes. `uniqueDest` now seeds from `os.Stat`, and `copyFile`
  opens with `O_EXCL` so any remaining name collision fails loudly
  instead of silently overwriting user data.
- **P2:** `systemd status` advertised the LEGACY warning by
  appending `[LEGACY — ...]` to `Status.UnitPath`, which leaked the
  warning into code that consumed the path as a real filesystem
  location. The warning now lives in `Status.Warnings []string`,
  rendered as a separate "Warnings:" block by `printSystemdStatus`
  (and surfaced in its JSON envelope), and `legacyExecStart` parses
  `ExecStart=` lines explicitly so a mention of "archive update" in
  a `Description=` line cannot suppress the warning.
- **P2:** `news list` with an HTML-only body silently dropped the
  content in the default text format. `flattenBody` now runs a
  conservative HTML→text conversion (strip tags, collapse whitespace,
  decode the common entities) so the user gets a readable body
  without losing information.
- **P2:** `news list` accepted malformed `--since` / `--until`
  values, then either skipped filtering or fell back to a raw string
  compare. `runNewsList` now validates both bounds up front and
  returns an error when the value cannot be parsed.
- **P2:** `archive export` `uniqueDest` only checked the in-memory
  `used` map; if the suffixed candidate had already been returned
  earlier in the same run (e.g., a dry run picked `report (2).pdf`
  and then a topic titled `Report (2)` asked for the same path),
  the second call returned a duplicate. `uniqueDest` now keeps a
  separate `reserved` set of every destination it has handed out
  (including suffixed candidates) and refuses to repeat any of them.
  Unexpected `os.Stat` errors (anything other than NotExist) are
  returned to the caller so a transient permission problem can't
  silently loop the suffix counter.
- **P2:** `CourseOrgIDsCSV` walked bookmark pagination by reading
  the bookmark off the previous URL, but the manageCourses widget
  doesn't echo it there — the loop requested the first page 25 times
  and then gave up. The walker now uses the `PagingInfo.Bookmark`
  returned by each response, rejects an unchanged bookmark so a
  loop is caught immediately, and rejects an empty bookmark when
  `HasMoreItems` is still true so a malformed pagination response
  can't silently truncate the result set.
- **P2:** `news list` HTML-only bodies now also run through
  `html.UnescapeString`, so the default text body decodes common
  named and numeric entities (`&`, `<`, `'`, `'`, …)
  rather than leaving them as raw HTML escape sequences.
- **P1:** `archive update` aborted the entire pass on the first topic
  whose metadata fetch failed. D2L keeps stale "broken" TOC entries
  (`IsBroken: true`, 404 on the topics API) — one dead 2022 dropbox
  link in a single course blocked every course queued after it from
  archiving. Topics D2L flags broken are now skipped without an API
  call and topic-level fetch failures are counted and retried on the
  next pass; a 401/403 (or a login-page redirect) stops the run
  directly with `session expired; run 'schooltools login'`. A burst of
  consecutive transport failures (network down, DNS dead) now aborts
  the pass too instead of sending one doomed request per topic and
  reporting success — HTTP failures such as a 404 on a deleted topic
  keep the continue behavior. Course-level fetch and storage errors
  still stop the run. The update summary and `--json` envelope gain
  `topicsFailed` / `topicsSkipped` counters, and `--dry-run` reports
  broken topics so the plan matches what a real pass does.
- **P1:** `archive` status and `archive find` trusted the index's
  `currentBody` pointer instead of the filesystem, so a store with
  186 dangling pointers (from the `prune` entry under
  Unreleased) reported "Bodies: 326 present, 8 missing" while
  186 blobs were actually gone. `LoadStatus` now stats each blob
  (a stat error other than "not exist" no longer counts as
  missing); `find --with-bodies` gained
  the `WithBodiesOnDisk` filter and `find --missing-bodies` also
  matches topics whose pointer exists but whose blob does not.
  `HasBody` on search hits and `FileTopic` reflects on-disk state.
  `archive export` keeps the old pointer semantics so its
  "skipped-missing-body" reporting is unchanged.
- **P2:** D2L file-body URLs that contain unescaped path characters —
  literal spaces, a bare `%` (`Acetic Acid, 5% (Vinegar).pdf`), `#` in
  filenames (`Quiz #3 …`), a literal `?` — either failed `url.Parse`
  with `invalid URL escape` or were truncated at the `#` into a URL
  fragment and 404'd. The new `internal/urlutil` re-encodes the path
  portion of a reference (preserving already-valid `%XX` sequences;
  D2L file URLs never carry a query string, so `?` is a path
  character) and applies the same cleaning to absolute URLs; both
  `archive update`'s body downloads and `download` route through it.
- **P2:** A course pass that hit a fatal error (expired session, or the
  network going away mid-pass) returned before writing the per-course
  index, so blobs fetched earlier in that pass were left on disk with
  nothing pointing at them and the index updates were dropped. The
  accumulated index is now persisted on the abort paths. A topic whose
  metadata advanced but whose body could not be fetched now clears its
  stale `currentBody` pointer (the blob itself is never removed), so the
  next pass still sees it as needing a body instead of treating the old
  bytes as current.
- **P2:** `archive verify` treated any stat failure other than "not
  exist" as proof a blob was present (a side effect of making the
  status/search "is this body missing?" check tolerant of permission
  errors). It now reports a present-but-unstattable blob as
  `unreadable-*-blob` and no longer reports `ok` for it.
- **P2:** `systemd status` dropped `systemctl list-timers` data rows
  whose LAST column was a placeholder (a timer that never fired), so
  fresh installs printed no next-run time at all, and mis-reported
  UNIT/ACTIVATES when PASSED was a placeholder. The parser now
  anchors on the trailing unit columns and treats placeholders
  explicitly — both `-` and systemd 249's `n/a` — keeps the whole
  multi-token LEFT field (`29min left`), and renders no next-run line
  at all when the timer has no future elapse. `Uninstall` also
  reports removal errors instead of silently claiming success, and is
  a no-op again when nothing was installed.
- **P2:** `systemd install` printed the volatile-binary-path warning
  straight to stderr instead of routing it through `Status.Warnings`
  (invisible to `--json`); `Uninstall` built a `removed` slice it
  never read; a service unit with no `ExecStart=` line at all is now
  flagged by the legacy-ExecStart warning.

### Security

- **P1:** The login/auto-refresh HTTP debug dump (`<< Set-Cookie: …`
  values, request URLs) was printed **unconditionally** on every form
  POST — `fetchPost` didn't take `Options`, and every auto-refresh
  path hard-codes `Verbose: false`. Any `archive update` or `login`
  run against an expired session therefore leaked the ADFS
  `SAMLRequest` URL and raw `d2lSessionVal` / `d2lSecureSessionVal`
  cookie values to stderr (and into journald under the systemd
  unit), violating the threat model in `SECURITY.md`. `fetchPost` now
  dumps only behind `--verbose`; every verbose URL print (request URL,
  Referer, Location, redirect targets, POST form actions, GET
  failures) redacts `SAMLRequest` / `SAMLResponse` / `RelayState` to
  a length marker, and cookie values are redacted entirely rather
  than truncated.
- **P1:** An expired session during an archive run was reported as
  generic failures: the my-courses listing 401'd as a course-list
  error, a topic request that redirected to the D2L login page
  (HTTP 200 + `text/html`) archived the login HTML as the topic's
  metadata blob via the non-JSON fallback, a redirected file-body
  download that ended at the login page hashed that HTML as the
  topic's body, and a 401 on a body download was counted as an
  ordinary body error so the run "succeeded" with missing bodies.
  All of these paths now map to `errSessionExpired` and stop the run
  with `session expired; run 'schooltools login'`.

## [0.2.0] - 2026-09-05

### Added
- Full D2L Valence feature-parity redesign. See
  `D2L_API_RESEARCH.md` and the original design notes in
  `.kilo/plans/cli-feature-parity-redesign.md`.
- New top-level commands: `course`, `content`, `download`, `archive`,
  `assignment` / `dropbox`, `quiz`.
- `archive list`, `archive path`, `archive read`, `archive topic` for
  inspecting the on-disk content-addressed archive store.
- `prune` to reclaim old versions after `archive` runs.
- `systemd` subcommand with a `schooltools-archive.timer` template for
  nightly archival.
- `auth log` and `--no-auth-log` opt-out for the JSONL auth event log.

### Changed
- **Breaking:** CLI flag convention switched to singular nouns with
  scope-via-flag (`--course <id>`, `--org CSV`). See `README.md` for the
  full old → new table.
- HTTP client moved to a single `internal/httpclient` package with a
  Bearer-token auto-refresh path on 401.
- Session storage moved to `~/.config/schooltools/session.json` with the
  JSON cookie schema documented in the README.

### Deprecated
- Legacy positional forms of `content` and `download` still work but emit
  a one-line deprecation notice. They are hidden from `--help` and will
  be removed in a future release.

## [0.1.0] - 2026-08-15

### Added
- Go port of the previous TypeScript CLI: cobra, goquery, and
  `net/http/cookiejar` replaced commander, cheerio, and tough-cookie.

## [0.0.x] - 2026-07 and earlier

### Added
- Original TypeScript CLI prototype.

[Unreleased]: https://github.com/IamCoder18/schooltools/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/IamCoder18/schooltools/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/IamCoder18/schooltools/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/IamCoder18/schooltools/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/IamCoder18/schooltools/releases/tag/v0.1.0
