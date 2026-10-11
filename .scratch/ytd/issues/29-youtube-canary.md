Status: ready-for-agent
Phase: 4 — Hardening

A test tier that checks YouTube itself still answers us, run on a schedule
rather than in the normal loop.

## Background

Issue 28 made the e2e suite deterministic and offline by downloading from a
local fixture. That deliberately covers download mechanics and not YouTube:
the generic extractor reports no height, uploader or channel for a plain
media URL, so nothing in the suite touches the extraction and metadata layer.

That layer is the one a third party breaks. yt-dlp pinned at 2025.08.11
failed on some videos with "The following content is not available on this
app" until the bump to 2026.08.19 fixed it. Nothing in the project would have
told us.

This tier is the only thing that catches a stale pin. It must never block,
because YouTube controls whether it is green.

## Scope

Also absorbs the test this replaces. `TestGetChannel_Integration` in
`internal/downloader/youtube_test.go` currently calls real yt-dlp on the host
PATH and is gated by `testing.Short()`. That gate is the wrong mechanism:
`testing.Short()` expresses duration, not category, so the default `go test
./...` hits the network and a clean checkout goes red on any machine without
yt-dlp installed. It is also a single boolean, so `make integration-test` runs
all 30 tests to reach the one that matters.

Moving the test here removes the host dependency, since the container already
has yt-dlp.

## Acceptance criteria

- [ ] `make youtube-check` runs the tier in Docker against real YouTube
- [ ] `TestGetChannel_Integration` moved into it, host yt-dlp no longer required
- [ ] `testing.Short()` gate removed from the codebase
- [ ] `make integration-test` removed, since nothing distinguishes it from `make test` once the gate is gone
- [ ] The tier is excluded from `make test` and `make e2e-test`
- [ ] A failure names the likely cause, since a stale pin and a code regression look alike at first glance

## Notes

Rory intends to run this daily to find out whether a yt-dlp bump is needed.

One brittleness to decide on: the existing test asserts a third party's
channel name is `Flo Woelki` for video `c8H0w4yBL10`. That goes red if the
channel is renamed or the video is pulled, with nothing wrong in our code.
Asserting non-empty keeps the network coverage without the brittleness, at
the cost of the parse check, which `TestGetChannel_ParsesOutput` already
covers with a fake.

Worth covering here and nowhere else: the `1080p` preset. `best[height<=1080]`
needs yt-dlp to report a height, which the generic extractor does not do for a
plain mp4, so issue 28's fixture cannot exercise it. Only a real video can.
