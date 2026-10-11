Status: done
Phase: 4 — Hardening

Replace the e2e yt-dlp stub with the real binary, kept deterministic by
controlling the download target rather than faking the binary.

## Background

The e2e suite ran against `e2e/testdata/yt-dlp-stub`, a shell script standing
in for yt-dlp. That made the suite fast and offline but meant nothing in the
project ever checked that the arguments the code builds are arguments yt-dlp
still accepts, or that the ffmpeg audio path works.

Worse, the stub had to stay faithful to a binary it imitated, and it already
failed at that: it emitted `\n` where yt-dlp emits `\r`, which is why the
progress bug in issue 27 survived a green suite. A second implementation of
yt-dlp's output format is ongoing work whose only product is false
confidence.

yt-dlp is not YouTube-only. Its generic extractor downloads any direct media
URL, so determinism can come from the target instead of the binary.

## Acceptance criteria

- [x] Stub deleted, along with the `YTD_YTDLP_BIN` override in the test compose
- [x] Test runner serves a committed media fixture over HTTP; app downloads from it
- [x] No network access required
- [x] Failure and cancellation driven by the fixture server, not a fake binary
- [x] Real download asserted on disk, in a directory created for the job
- [x] ffmpeg audio path covered
- [x] A broken yt-dlp argument fails the suite

## Design

`e2e/fixtureserver_test.go` runs an HTTP server inside the test container,
started from `TestMain`, serving a committed 42KB h264 + AAC clip
(`e2e/testdata/sample.mp4`, generated with ffmpeg) on three routes:

| Route | Behaviour | Drives |
|---|---|---|
| `/sample.mp4` | full speed | completion, title, audio preset, folder placement |
| `/slow.mp4` | 2KB per 300ms | cancellation, roughly a six second window |
| `/missing.mp4` | 404 | failure, carrying yt-dlp's real error text |

The app reaches it at `http://test:8099` by Compose DNS. The throttled handler
respects `r.Context()`, so a cancelled download stops it rather than leaking a
goroutine.

A concern that turned out not to apply: `GetTitle` runs synchronously inside
the submit handler, which has a 3s write timeout. `--print` implies simulate,
so extraction took 930ms even against the throttled route while the full
download took 20s at that rate.

## Comments

11 tests, roughly 11s, no network. Real yt-dlp costs 627ms per invocation
against 5ms for the stub, and each download makes two invocations, which is
where the time goes.

New coverage the stub could not provide: the ffmpeg mp3 path
(`TestDownload_AudioPresetProducesMP3`), files landing in a folder the user
just created (`TestDownload_LandsInCreatedFolder`), `.part` cleanup actually
being wired into the cancel path, and argument compatibility with the real
binary.

Confirmed the tier tests something real: adding `--no-such-flag` to the
`best` preset left the unit tests green, since `TestFormatArgs` only inspects
`args[0]` and `args[1]`, while e2e failed with
`yt-dlp: error: no such option`. That experiment also exposed a bad failure
loop, 61s per failing test while `awaitStatus` waited out its timeout for a
download that had already died. `awaitStatus` now fails as soon as a download
reaches a terminal state that is not the one awaited, which brought the same
break down to 1.7s with `download 2 settled on "failed", want "completed"`.

That needed a machine-readable status, so the row div gained
`data-status="{{ .Status }}"`. Tests key off that rather than scraping
rendered prose or CSS class names. One line of production template added for
testability.

Synthetic yt-dlp behaviour (odd exit codes, malformed output) now belongs in
unit tests with the `fakeCmd` pattern in `internal/downloader`, which is
faster and more precise than a container.
