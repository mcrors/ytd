Status: wontfix
Phase: 3 — UI

The `best` and `1080p` presets produce `.webm`, not `.mp4`. Decide whether that
is acceptable, and if not, which of the four fixes to take.

## What happens now

`FormatArgs` returns `-f bestvideo+bestaudio/best` for `best`, and
`bestvideo[height<=1080]+bestaudio/best[height<=1080]` for `1080p`. Neither
names a container, and `Download` passes no `--merge-output-format`,
`--remux-video` or `--recode-video`. So yt-dlp picks the container from the
streams it selected.

On YouTube the best video stream is VP9 or AV1 in a WebM container and the best
audio is Opus, also WebM. Merging WebM into WebM gives WebM. Confirmed on the
two files in `data/media/youtube/`: both are VP9 1080p + Opus, 31 MB.

The `audio` preset is unaffected, because `--audio-format mp3` forces the
container.

## Options

1. **Constrain the selector to MP4-native streams** —
   `bestvideo[ext=mp4]+bestaudio[ext=m4a]/best[ext=mp4]/best`. No re-encode, no
   extra pass. Costs quality: it forces H.264 + AAC, so VP9 and AV1 are off the
   table, and on YouTube that usually caps you at 1080p and a larger file for
   the same picture.
2. **`--merge-output-format mp4`** — keeps the best streams and asks for an MP4
   container. VP9 in MP4 is legal, Opus in MP4 is poorly supported, so yt-dlp
   will warn and may re-encode the audio.
3. **`--remux-video mp4`** — download the best streams, then remux. No video
   re-encode. Audio is re-encoded only when the container will not take it,
   which for Opus it generally will not. Adds a post-download pass.
4. **Leave it as WebM.** Jellyfin and Plex both play VP9 + Opus. The cost is
   client-side transcoding on hardware that cannot decode VP9, and anything
   that assumes `.mp4`.

Option 1 trades quality for compatibility and is the only one with no extra
processing. Option 3 keeps quality and pays a remux. Option 4 is free.

This is a question about what plays on the devices you actually watch on, so it
needs your answer rather than a default.

## Acceptance criteria

- [ ] Decision recorded, as an ADR if it constrains the format presets
- [ ] `FormatArgs` and/or `Download` updated to match
- [ ] `TestFormatArgs` updated
- [ ] If the container is now fixed, the e2e suite asserts the extension for
      `best` as well as for `audio`
- [ ] `CONTEXT.md` Format entry updated if the presets change meaning

## Comments

**2026-11-22, Rory:** WebM plays on Plex, so this is not a problem. Closing as
`wontfix`. The presets stay as they are and downloads stay VP9 + Opus in WebM.

Reopen if the Plex dashboard starts reporting transcoding on these files. The
decision rests on the files direct playing, and that depends on the client
rather than on Plex Media Server: a browser or an Nvidia Shield decodes VP9
natively, while Apple TV and older Roku models are the ones likely to make the
server transcode instead. A transcode is a server CPU cost, not a playback
failure, so the symptom to watch for is stutter or a hot box during playback,
not a file that will not open.
