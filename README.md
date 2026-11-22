# 📼 ytd

[![Go Version](https://img.shields.io/badge/go-1.27-blue)](https://golang.org/dl/)
[![Dockerized](https://img.shields.io/badge/docker-ready-blue)](https://www.docker.com/)

**ytd** is a self-hosted service for downloading YouTube videos into organized
folders on a media server. Single user, browser only, intended to run on a
homelab k3s cluster with the media directory on an NFS share.

---

## 🧱 How it works

A Go binary serves server-rendered HTML. The browser talks to it with HTMX, so
there is no JSON API and no separate frontend build. Downloads run through
`yt-dlp` in a bounded worker pool and their state lives in SQLite.

- **Go stdlib only** for HTTP, using `net/http.ServeMux` pattern routing
- **HTMX 2** plus Tailwind and DaisyUI, all three from a CDN
- **SQLite** via `modernc.org/sqlite`, a pure-Go driver, so no cgo
- **yt-dlp and ffmpeg** pinned by version in the Dockerfile

The only dependencies in `go.mod` are the SQLite driver and `yaml.v3`.

---

## 🏗 Project structure

```
ytd/
├── cmd/ytd/              # main: config, db, queue, server wiring
├── internal/
│   ├── config/           # YAML file + env var config
│   ├── db/               # SQLite open, migrations
│   ├── downloader/       # yt-dlp invocation, progress parsing
│   ├── format/           # the three format presets
│   ├── middleware/       # request logging
│   ├── pathutil/         # SafeJoin: traversal guard, two-level paths
│   ├── queue/            # bounded worker pool, cancellation
│   └── web/              # handlers, templates, static assets
├── e2e/                  # end-to-end suite, real yt-dlp in Docker
├── docs/                 # PRD, ADRs, agent conventions
├── .scratch/ytd/         # issue tracker (see Project status below)
├── Dockerfile            # one file, five stages
└── docker-compose*.yaml  # dev, test, and production compose files
```

---

## 🚀 Features

- Download a YouTube video to a chosen folder under the media root
- Three format presets: best quality, 1080p, and audio only as MP3
- Optional rename on download
- Live progress, polled over HTMX
- Cancel an in-flight download, including cleanup of `.part` files
- Browse and create destination folders from the browser
- Health and readiness endpoints for orchestrator probes

Subscriptions, a library browser, and the k3s manifests are designed but not
built. See Project status.

---

## 🎯 Running it locally

Needs Go, plus `yt-dlp` and `ffmpeg` on your PATH:

```bash
make dev      # YTD_DEV=true, templates and static files reloaded per request
make run      # same thing without the reloading
```

Run `make dev` from the repository root. `YTD_DEV=true` resolves templates
relative to the working directory, so you can edit a template or the stylesheet
and just refresh the page.

Either way the app listens on <http://localhost:8080> and writes to `./data`.

### In Docker

```bash
make dev-up      # dev image: shell, curl, the pinned yt-dlp and ffmpeg
make dev-logs
make dev-down
```

`make dev-up` bind-mounts `internal/web`, so templates still reload on refresh.
Use it when you want the pinned yt-dlp rather than whatever your host has.

```bash
make prod-up     # the distroless image that deploys to k3s
make prod-down
```

---

## ⚙️ Configuration

Config comes from `./config.yaml` if present, then environment variables
override it. A missing config file is not an error. Point
`YTD_CONFIG_PATH` elsewhere to move it.

| Env var | YAML key | Default | Purpose |
|---------|----------|---------|---------|
| `YTD_MEDIA_DIR` | `media_dir` | `./data/media` | Root of all downloads |
| `YTD_DB_PATH` | `db_path` | `./data/ytdlp.db` | SQLite file |
| `YTD_PORT` | `port` | `8080` | Listen port |
| `YTD_MAX_CONCURRENT_DOWNLOADS` | `max_concurrent_downloads` | `2` | Worker pool size |
| `YTD_POLL_INTERVAL` | `poll_interval` | `1h` | Subscription poll interval, unused until the poller lands |
| `YTD_YTDLP_BIN` | `ytdlp_bin` | `yt-dlp` | yt-dlp executable to invoke |
| `YTD_DEV` | — | `false` | Reload templates and static files per request |
| `YTD_CONFIG_PATH` | — | `./config.yaml` | Where to look for the config file |

---

## 🌐 HTTP surface

Every user-facing route returns HTML, either a full page or an HTMX fragment.
See `docs/adr/0001-htmx-only-no-json-api.md` for why there is no JSON API. The
two probe endpoints are the exception and still answer in JSON, since they are
read by an orchestrator rather than by a browser.

| Method | Path | Returns |
|--------|------|---------|
| `GET` | `/` | The downloads page |
| `POST` | `/downloads` | A download row fragment for the newly queued download |
| `GET` | `/downloads/{id}/status` | That download's row fragment |
| `DELETE` | `/downloads/{id}/cancel` | `204 No Content`; the row catches up on its next poll |
| `GET` | `/downloads/history` | The history fragment |
| `GET` | `/folders` | The folder browser fragment |
| `POST` | `/folders` | The folder browser fragment, with the new folder |
| `GET` | `/healthz` | JSON `{"status":"ok"}`, always `200` |
| `GET` | `/readyz` | JSON check detail. `200` when the media dir is writable, SQLite answers a ping, and yt-dlp runs; `503` otherwise |
| `GET` | `/static/` | CSS |

---

## 🧪 Tests

```bash
make unit-test     # go test ./... with -short, verbose, coverage
make e2e-test      # docker compose, real yt-dlp, no network needed
```

The e2e suite drives the real HTTP surface of a containerised server running
the real `yt-dlp`. Determinism comes from the target rather than from a stub:
the test binary serves a committed media fixture over HTTP and the app
downloads from that, so the suite needs Docker but no internet. The fixture
server can throttle the transfer or return a 404, which is what drives the
cancellation and failure cases.

---

## 📋 Project status

Work is tracked as markdown issues under `.scratch/ytd/`:

- `.scratch/ytd/map.md` — project map, phases, and the decisions made so far
- `.scratch/ytd/issues/NN-<slug>.md` — one file per ticket, renamed to
  `NN-<slug>-DONE.md` when complete
- `.scratch/ytd/issues/general-tech-debt.md` — smaller items and open questions

Architecture decisions are in `docs/adr/`. The domain glossary is `CONTEXT.md`.
The tracker conventions are in `docs/agents/issue-tracker.md`.

---

## 📄 License

MIT.
