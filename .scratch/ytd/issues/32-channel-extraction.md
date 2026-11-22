Status: maybe
Phase: unphased — open question

`GetChannel` is implemented and called by nothing. Decide what it is for, or
delete it.

## Background

Carried over from `TODO.md` Phase 2 ("extract channel from url"), which has
been deleted in favour of this tracker.

Half of it shipped. `internal/downloader/youtube.go:133` implements
`GetChannel(ctx, url)`, and `TestGetChannel_ParsesOutput` covers the parse with
a fake. But `GetChannel` is not on the `Downloader` interface that
`internal/queue/queue.go:16` declares, and no production code calls it. Only
the tests do, including `TestGetChannel_Integration`, which issue 29 is moving
into the YouTube canary tier.

So the project currently pays to maintain and network-test a method it does not
use.

## Open question for Rory

What was this for? The likely intent is auto-deriving the target folder from
the channel name, so a download lands in `genre/channel` without the user
picking a folder by hand. That would interact with decisions already made:

- The folder browser (issue 13, done) and the hidden `targetDir` field assume
  the user chooses the folder. Auto-derivation either replaces that or
  pre-fills it.
- `pathutil.SafeJoin` enforces two levels and slugifies, so a derived channel
  name would need the genre level supplied from somewhere.
- It adds a second yt-dlp network call on submit, alongside `--get-title`.
  Worth folding into one call if both are wanted.

If there is no intended use, the cheaper answer is to delete `GetChannel` and
its two tests, which also removes the only reason issue 29's canary needs to
assert on a third party's channel name.
