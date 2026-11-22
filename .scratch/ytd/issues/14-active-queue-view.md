Status: ready-for-agent
Phase: 3 — UI

Live view of in-progress downloads. Each row shows title, target folder, format, progress bar, and a cancel button. Refreshes every 2s via HTMX polling.

## Acceptance criteria

- [ ] `GET /fragments/queue` returns the active queue fragment (status = `queued` or `downloading`)
- [ ] Each row: title, folder, format badge, DaisyUI progress bar (driven by `downloads.progress`), cancel button
- [ ] Fragment polls itself every 2s via `hx-trigger="every 2s"` while any active downloads exist
- [ ] Polling stops automatically when queue is empty (swap out the trigger)
- [ ] Cancel button posts to `/downloads/{id}/cancel`; row updates in place
- [ ] Empty state shown when queue is clear

## Comments

**2026-11-22:** Confirmed by hand. Rory submitted a download, the row did not
appear under Active Downloads, and he read that as the progress bar not being
implemented. The download itself worked: row 4 in SQLite went to `completed`
with `progress=100` over 19 seconds, and the only writer of that column is the
`onProgress` callback at `internal/queue/queue.go:123`.

So the gap is exactly this ticket. `index.html` ships
`<div id="active-queue" class="space-y-2"></div>` empty, and nothing fetches
the active downloads on page load. A row only exists in the DOM if you were on
the page when the POST returned. Reload, open a second tab, or come back later
and an in-flight download is invisible.

Two things to settle while implementing, beyond the criteria above:

1. **Per-row polling or whole-list polling.** `download-row.html` already
   self-polls `/downloads/{id}/status` every 2s and drops the trigger when it
   reaches a terminal status. Adding a container that also polls doubles the
   requests and lets a row and its parent fight over the same swap. Picking one
   is part of this ticket.
2. **Completed rows linger.** A row that finishes stays in `#active-queue`
   showing `completed`, because nothing removes it. A whole-list poll driven by
   `status IN ('queued','downloading')` fixes that for free; per-row polling
   does not.

Coupling to watch: `submitDownload` in `e2e/helpers_test.go:144` pulls the id
out of the POST response with `rowIDRe`, taking the first match. Returning the
whole active list instead of the single new row keeps that working only while
the list is ordered newest first.

**2026-11-22, Rory:** Option A chosen, whole-list polling. The container owns
the 2s trigger and carries it only while rows exist, so an empty queue stops
polling and `POST /downloads` returning the container restarts it. Rows become
presentational and lose their own `hx-get`. Implement alongside ticket 15, so a
finished download has somewhere to appear once it leaves the active list.

**Note while implementing A:** the criterion above says the cancel button
"posts to `/downloads/{id}/cancel`; row updates in place". It does not today.
`cancelHandler` returns `204 No Content`, and HTMX does not swap on a 204, so
the row only changes on its next poll. `TestDownload_Cancel` asserts the 204
deliberately, so changing the response means changing that test.

Under option A the container poll picks the change up within 2s either way, so
leaving the 204 alone is defensible. Decide whether "in place" means
immediately or on the next tick, and say so in the ticket rather than leaving
the criterion ambiguous.
