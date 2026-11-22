Status: maybe
Phase: unphased — open question

Introduce a service layer between the web handlers and the queue, database, and
filesystem.

## Background

Carried over from `TODO.md` Phase 2, which has been deleted in favour of this
tracker. The item was written before `internal/web` existed and was never
specified.

Current shape: `submitHandler` in `internal/web/handlers.go` does the work
itself. It parses the form, calls `pathutil.SafeJoin`, defaults the Format,
calls `queue.GetTitle`, calls `queue.Enqueue`, then re-reads the row with
`queryDownload` to render it. The queue already acts as a thin seam over the
downloader (`queue.GetTitle` just delegates), and `queryDownload` /
`queryHistory` already isolate SQL.

## Open question for Rory

What problem is this meant to solve? Three readings, which lead to different
work:

1. **Testability** — already largely covered. `handlers_test.go` has 10 tests
   against a fake queue and a temp dir, so the handlers are testable as they
   stand.
2. **Handler weight** — `submitHandler` holds the whole submit policy
   (path validation, format defaulting, title fallback). A service type would
   move that out and leave the handler doing HTTP only.
3. **A second caller** — the subscription poller (issue 18) needs to enqueue
   downloads too, and will want the same path validation and format defaulting
   that currently lives in the handler. This is the strongest argument, and it
   suggests the right time to do this is alongside issue 18 rather than before
   it.

Reading 3 would make this a prerequisite of the subscription phase. Readings 1
and 2 would make it optional cleanup. Needs a decision before it is worth
sizing.
