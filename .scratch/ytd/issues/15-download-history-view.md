Status: ready-for-agent
Phase: 3 — UI

History of completed, failed, and cancelled downloads. Each entry shows title, folder, format, timestamp, and status badge. Failed entries show the error reason.

## Acceptance criteria

- [ ] `GET /downloads/history` returns history fragment ordered by `created_at` desc
- [ ] Each row: title, target folder, format, timestamp, DaisyUI status badge (completed/failed/cancelled)
- [ ] Failed rows show `error_message` inline (collapsed by default, expandable)
- [ ] Pagination or a "show more" if history is long (cap initial view at 50 rows)
- [ ] Empty state message when no history

## Comments

Partially implemented already. `GET /downloads/history` and the
`download-history` fragment exist, with an empty state and inline
`error_message`. Still missing against the criteria above: target folder,
format, timestamp, a DaisyUI status badge rather than plain status text,
collapsing the error by default, and the 50-row cap.

**2026-11-22:** Also worth noting: nothing on the page ever loads this
fragment. `GET /downloads/history` works, but `grep history` over
`pages/index.html` and `layout.html` returns nothing, so completed downloads
are invisible in the browser however the handler behaves.

That makes this ticket a partner to 14 rather than a follow-up. Once the active
queue is driven by `status IN ('queued','downloading')`, a finished download
leaves the active list and has nowhere to appear until a history section exists
on the page.
