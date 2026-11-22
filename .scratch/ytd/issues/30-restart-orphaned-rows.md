Status: ready-for-agent
Phase: 4 — Hardening

On startup, mark download rows left in `queued` or `downloading` as `failed`.
Do not re-queue them.

## Background

The queue is in-memory by design (see `map.md`), so a restart loses every
in-flight worker. The SQLite rows survive. A row left in `downloading` is
therefore stuck in a state no worker will ever advance: the active queue view
will show it forever, and nothing will ever write a terminal status to it.

`cmd/ytd/main.go` runs migrations and starts the queue with no such pass.

Re-queueing on startup was considered and rejected. A restart is not consent
to re-download, the original request may no longer be wanted, and silently
resuming work the user cannot see is worse than showing them a failure they
can resubmit.

## Acceptance criteria

- [ ] On startup, before the queue accepts work, rows with status `queued` or
      `downloading` are set to `failed`
- [ ] `error_message` explains the cause, e.g. "interrupted by restart", so the
      history view distinguishes this from a yt-dlp failure
- [ ] `updated_at` is bumped
- [ ] Rows already in a terminal status are untouched
- [ ] Any `.part` files are left alone; `CleanPartFiles` is per-download-dir and
      is not driven from here
- [ ] Unit test with in-memory SQLite: seeded rows in all five statuses, only
      the two non-terminal ones change
