Status: needs-triage
Phase: 3 — UI

Server-side validation of the download form. The server currently trusts the
browser for everything except the URL being non-empty and the target directory
being inside the media root.

## Background

Carried over from `TODO.md` Phase 5 ("Frontend and backend validation"), which
was an empty heading in a file now deleted in favour of this tracker.

What already holds:

- `index.html:17` sets `type="url" required`, so the browser blocks an empty or
  malformed URL on normal submission.
- `index.html:24` makes format a `<select>`, so a browser only ever sends a
  known value.
- `submitHandler` rejects an empty `url` and runs `targetDir` through
  `pathutil.SafeJoin`, which is the traversal guard.
- `youtube.go:65` runs `newName` through `filepath.Base`, so a name containing
  path separators cannot escape the target directory.

What a direct POST can still do:

- Send any URL. `type="url"` is client-side only, and nothing server-side
  checks the URL is plausibly a video. Note the e2e suite deliberately
  downloads a plain HTTP media URL, so this must not become a YouTube-only
  allowlist without a test seam.
- Send an unknown format string. `submitHandler` only defaults when the value
  is empty, so `format=garbage` is enqueued as-is. `FormatArgs` does reject it,
  but not until the worker runs, so the user gets a `failed` row reading
  "unknown format" instead of a 400 at submit time. The validation exists; it
  fires in the wrong place.
- Send a `newName` of `.` or `..`, or whitespace. Contained by
  `filepath.Base`, but produces a strange filename.

This is the input half. Issue 24 covers how a rejection reaches the user,
since `respondError` still writes JSON. The two should land together.

## Decisions needed

- Is `newName` mandatory in the form? This repeats open question 3 in
  `general-tech-debt.md`. If it stays optional, decide whether an
  all-whitespace value is an error or is treated as empty.
- Should an unrecognised format be a 400, or keep defaulting to `best`?
  Rejecting is stricter and catches a stale template; defaulting is more
  forgiving of a client bug.

## Acceptance criteria

- [ ] Format is validated against the known presets, per the decision above
- [ ] `newName` is validated and normalised, per the decision above
- [ ] URL validation is decided and documented, including whether the e2e
      fixture URL must keep passing
- [ ] Table-driven handler test covering each rejection, posting directly
      rather than through the form
