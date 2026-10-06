Status: done
Phase: 4 — Hardening

Install yt-dlp in `Dockerfile.dev` so the dev environment can actually run downloads end-to-end without yt-dlp missing from PATH.

## Background

`Dockerfile.dev` is based on `debian:bookworm-slim` and only installs `curl`. yt-dlp is not present, so all downloads fail immediately with "yt-dlp not found in PATH". The app handles this gracefully but the dev environment is not useful for manual testing of the download flow.

## Acceptance criteria

- [x] yt-dlp is installed in the dev image
- [x] `make dev-up` produces a container where a real YouTube download completes successfully

## Comments

Resolved by consolidating the three Dockerfiles into one with build targets,
rather than installing yt-dlp separately in `Dockerfile.dev`.

`Dockerfile.dev` and `Dockerfile.e2e` are deleted. `Dockerfile` now has:

- `build` — Go compile, shared by every target
- `media` — fetches yt-dlp and ffmpeg, collects yt-dlp's shared libs
- `dev` — debian-slim with a shell, curl, and yt-dlp/ffmpeg from `media`
- `e2e` — the test runner, `FROM build`
- `runtime` — distroless, the default target and the deploy artifact

Taking yt-dlp from the shared `media` stage means dev and production always run
identical versions, and the arch-detection logic exists in one place.

Two latent bugs fixed on the way:

- The `ARG YTDLP_VERSION=2025.08.11     # or whatever you're pinning` line had an
  inline comment. Dockerfiles have no inline comment syntax, so the comment text
  was part of the ARG value and would have corrupted the download URL. It was
  masked because `docker-compose.yaml` overrode the ARG.
- `docker-compose.yaml` pinned yt-dlp `2024.08.06` while the Dockerfile defaulted
  to `2025.08.11`. The compose override is removed; the Dockerfile ARG is now the
  single source of truth.
