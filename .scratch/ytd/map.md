# ytd — Project Map

Self-hosted YouTube homelab downloader. Go + HTMX + SQLite + yt-dlp. Single user, browser-only, deployed on k3s.

## Decisions so far

- **HTMX-only, no JSON API** — internal/api removed entirely. See ADR-0001.
- **In-memory download queue** — channel-based worker pool, not persisted. Cleared on restart; user resubmits if needed.
- **2s HTMX polling for progress** — no SSE. Simple, debuggable, sufficient for a homelab tool.
- **3 curated download format presets** — Best quality, 1080p, Audio only (MP3). No raw yt-dlp format strings exposed.
- **Title fetched by the queue worker** — the submit handler stores a placeholder (the user's `newName`, or the URL) and the worker fetches the real title before downloading. Fetching on submission outlasted the 3s `WriteTimeout`. See issue 35.
- **Cancellation cleans up .part files** — subprocess killed via context; partial files deleted from target dir.
- **Subscriptions: date cutoff + archive file** — `--dateafter <created_at>` prevents historical backfill; `--download-archive` prevents re-download within the window. See ADR-0002.
- **Single global POLL_INTERVAL** — no per-subscription intervals.
- **Poll failures logged, not prominent** — separate poll history view; main subscriptions page stays clean.
- **Library browser is read-only** — no move/rename/delete in v1. Target folder chosen at download time is permanent.
- **One Dockerfile, four targets** — `dev`, `e2e` and `runtime` all share the `build` and `media` stages, so dev and production run identical yt-dlp and ffmpeg versions. `Dockerfile.dev` and `Dockerfile.e2e` are deleted.
- **E2E uses the real yt-dlp, not a stub** — determinism comes from controlling the download *target* instead of faking the binary. The test runner serves a committed media fixture (`e2e/testdata/sample.mp4`) over HTTP and the app downloads from it, so the suite needs no network. The runner sets the transfer rate and can return 404, which drives the cancellation and failure cases. The stub was deleted: it had to stay faithful to a binary it imitated and already failed at that, emitting `\n` where yt-dlp emits `\r`, which let the progress bug survive a green suite. A broken yt-dlp argument now fails the suite, which is the intended signal — a version bump that breaks the contract is something the code has to answer for.
- **Synthetic yt-dlp behaviour lives in unit tests** — odd exit codes and malformed output belong with the `fakeCmd` pattern in `internal/downloader`, which is faster and more precise than a container.
- **Download rows carry `data-status`** — tests key off the status attribute rather than scraping rendered prose or CSS class names.
- **E2E runs against the dev image** — the same image `make dev-up` builds, so a bug found by hand reproduces in a test. The distroless image is untested for now; see tech-debt items 7 and 8.
- **Downloads stay WebM** — the `best` and `1080p` presets select
  `bestvideo+bestaudio` and name no container, so YouTube's VP9 + Opus streams
  merge into WebM rather than MP4. Plex plays it, so no remux or MP4-native
  selector is worth the quality loss or the extra pass. See issue 34, closed
  `wontfix`.
- **Three standalone compose files, no override chaining** — Compose appends rather than replaces volume lists, so an override would silently inherit the base file's `./data:/data` bind into the test harness.

## Phases

1. Foundation cleanup (03–05)
2. Download flow (06–11)
3. UI (12–16)
4. Subscriptions (17–20)
5. Library browser (21–22)
6. Deployment (23)

Outside the phase sequence:

- Hardening: 24 (HTMX error responses, pairs with 16), 25 (structured logging),
  29 (YouTube canary), 30 (orphaned rows on restart), 33 (input validation,
  pairs with 24)
- Parked (`maybe`): 31 (service layer), 32 (channel extraction). Open questions
  Rory has deliberately not thought through. Leave them alone.

`TODO.md` was deleted on 2026-11-22. Its unfinished items either had a ticket
already (logging → 25) or became 31, 32 and 33. README points here now.
