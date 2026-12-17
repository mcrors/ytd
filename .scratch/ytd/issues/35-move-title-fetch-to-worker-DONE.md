Status: done
Phase: 4 — Hardening

`POST /downloads` fails in the browser with `net::ERR_EMPTY_RESPONSE`, so a
new download never appears under Active Downloads. Move the title fetch out of
the request and into the queue worker.

## Background

Found on 2026-12-17 while debugging ticket 14.

`submitHandler` in `internal/web/handlers.go` calls `s.queue.GetTitle` before
it enqueues. That call starts yt-dlp, and the request took 3.8s. The
`http.Server` in `cmd/ytd/main.go` sets `WriteTimeout: 3 * time.Second`, so Go
closes the connection before the handler writes the row fragment. The browser
receives nothing, and HTMX has nothing to swap in.

The server log still reports `200 602B`. The logging middleware records what
the handler wrote, and it cannot see that the connection was already closed.

The download itself succeeds, because enqueuing happens before the write.

## Approach

Enqueue immediately with the URL as a placeholder title. The queue worker
fetches the real title when it starts the job and updates the row. Once ticket
14's polling is in place, the active list shows the real title within a few
seconds.

## Open questions

All resolved on 2026-12-17. See the comments below.

- Does the worker fetch the title as a separate yt-dlp call before the
  download, or read it from the download's own output?
- What happens when the title fetch fails? Today the handler falls back to the
  URL. Ticket 08 said a failed fetch should reject the submission, so the code
  and that ticket already disagree.
- Does the fetch still run when the user enters a `newName`?
- Should `WriteTimeout` stay at 3s once the request does no slow work?

## Acceptance criteria

- [x] `POST /downloads` does not call yt-dlp
- [x] The worker sets `downloads.title` from yt-dlp
- [x] A failed title fetch leaves the URL as the title and the download proceeds
- [x] A job with a `newName` keeps that name as its title and makes no title fetch
- [x] A submitted download appears under Active Downloads in the browser

## Comments

**2026-12-17, Rory:** A failed title fetch keeps the current code behaviour:
log it, use the URL as the title, and download anyway. Ticket 08 is a frozen
record of the original spec, so the code is the source of truth here. Ticket
08 does not need editing, which drops the last acceptance criterion.

**2026-12-17:** Tested reading the title from the download's own output
against yt-dlp 2026.12.12. `--print before_dl:title` works, but `--print`
implies `--quiet`, which suppresses the progress lines. Adding `--progress`
restores them, and stdout then carries the title line followed by the usual
`[download] NN%` lines.

**2026-12-17, Rory:** Use a separate `GetTitle` call in the worker anyway.
It reuses tested code, keeps the download command unchanged, and needs no new
output parsing. The cost is one extra yt-dlp start, about 3s, per job, off the
request path.

**2026-12-17, Rory:** When the user enters a `newName`, show that name as the
title and skip the fetch. The handler stores `newName` as the title at enqueue
time, or the URL when `newName` is empty. The `DownloadJob` already carries
`NewName`, so the worker fetches the title only when it is empty.

**2026-12-17, Rory:** Keep `WriteTimeout` at 3s. Nothing left in the submit
handler should take that long, so a request that hits the limit points to a
new bug.

**2026-12-17:** Done. Unit tests cover the handler placeholder and the worker
fetch, including the `newName` and failed-fetch cases. Removing `GetTitle` from
the `web.Queue` interface means a handler can no longer call it. The e2e test
`TestSubmitDownload_ReturnsRowWithTitle` assumed a synchronous fetch, so it
became `TestSubmitDownload_WorkerFillsInTitle`; all 11 e2e tests pass against
the real binary. Rory confirmed in the browser that a download appears under
Active Downloads both with and without a `newName`, and that the real title
replaces the URL.
