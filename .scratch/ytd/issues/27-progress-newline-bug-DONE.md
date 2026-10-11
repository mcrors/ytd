Status: done
Phase: 4 — Hardening

Progress never updated during a real download. yt-dlp separates progress
updates with a carriage return, which `bufio.Scanner` does not split on.

## Background

`internal/downloader/youtube.go` reads yt-dlp's stdout with
`bufio.NewScanner`, which splits on `\n`. Real yt-dlp separates progress
updates with `\r` so each overwrites the last in a terminal, and switches to
newlines only when `--newline` is passed.

Measured on yt-dlp 2026.08.19, one download emits six carriage returns and
five newlines, and every one of those newlines belongs to a non-progress
line. So the whole progress run reached the scanner as a single token, and
not until the download had already finished. `ParseProgress` uses
`FindStringSubmatch`, which returns the first match, so exactly one callback
fired carrying the earliest percentage in the blob.

On a long download the bar sat still and then jumped to complete. A secondary
risk: `bufio.Scanner` caps tokens at 64KB, so a long enough run could have
ended the read loop with `ErrTooLong` and no error surfaced.

The e2e stub hid this. It emitted `\n` per line, so an eight-test green suite
reported progress working correctly while the real binary was broken.

## Acceptance criteria

- [x] `--newline` passed in the download args
- [x] A unit test fails if the flag is dropped
- [x] Verified against the real binary, not only the fake

## Comments

Fixed in 5e2f998.

`TestDownload_ReportsIncrementalProgress` is the guard. The fake process
emits `\r`-separated progress unless `--newline` is in its args, mirroring
the real binary, so the test reproduces the bug rather than assuming it. It
reported `[0]` before the fix and `[0 12 37 68 94 100]` after.

The e2e stub was taught the same `\r` behaviour at the time. It has since
been deleted entirely — see issue 28.

Verified beyond the fake: a download submitted through the dev container
completed with `progress=100` persisted, confirming yt-dlp accepts the flag
in that position. A fake process would accept any flag.
