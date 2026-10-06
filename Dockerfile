# Four build targets share two common stages:
#
#   build    Go compile. Shared by every target.
#   media    Fetches yt-dlp + ffmpeg and collects yt-dlp's shared libs.
#
#   dev      debian-slim with a shell, curl, yt-dlp and ffmpeg. For
#            `make dev-up` manual testing. Build with --target dev.
#   e2e      The test runner. Build with --target e2e.
#   runtime  distroless, nonroot. The default target and the deploy artifact.
#
# The dev and runtime targets take yt-dlp and ffmpeg from the same `media`
# stage, so dev and production always run identical binary versions.

# ---- Go build (shared) -------------------------------------------------------
FROM golang:1.27 AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN go build -o /bin/ytd ./cmd/ytd

# ---- Fetch yt-dlp and ffmpeg (shared, multi-arch) ---------------------------
# Dockerfiles have no inline comment syntax, so these ARG values must be bare.
FROM debian:bookworm-slim AS media
ARG YTDLP_VERSION=2026.08.19
ARG FFMPEG_VERSION=7.0.2
ARG TARGETARCH

RUN set -eux; \
  apt-get update; \
  # libc-bin gives us ldd, binutils gives us readelf; both are used below
  apt-get install -y --no-install-recommends ca-certificates curl xz-utils libc-bin binutils; \
  update-ca-certificates; \
  arch="${TARGETARCH:-amd64}"; \
  case "$arch" in \
    amd64)  ytdlp_url="https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}/yt-dlp_linux"; \
            ffmpeg_release_url="https://www.johnvansickle.com/ffmpeg/releases/ffmpeg-release-amd64-static.tar.xz"; \
            ffmpeg_pinned_url="https://www.johnvansickle.com/ffmpeg/releases/ffmpeg-${FFMPEG_VERSION}-amd64-static.tar.xz" ;; \
    arm64)  ytdlp_url="https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}/yt-dlp_linux_aarch64"; \
            ffmpeg_release_url="https://www.johnvansickle.com/ffmpeg/releases/ffmpeg-release-arm64-static.tar.xz"; \
            ffmpeg_pinned_url="https://www.johnvansickle.com/ffmpeg/releases/ffmpeg-${FFMPEG_VERSION}-arm64-static.tar.xz" ;; \
    *) echo "Unsupported TARGETARCH: $arch"; exit 1 ;; \
  esac; \
  # yt-dlp (self-contained PyInstaller binary)
  curl -fL --retry 5 --connect-timeout 15 "$ytdlp_url" -o /usr/local/bin/yt-dlp; \
  chmod +x /usr/local/bin/yt-dlp; \
  \
  # Collect yt-dlp's runtime libs for the distroless target. Only `runtime`
  # consumes these; `dev` has glibc already.
  mkdir -p /opt/ytlibs; \
  ldd /usr/local/bin/yt-dlp | awk '{print $3}' | grep -E '^/' | xargs -r -I{} cp -v --parents {} /opt/ytlibs; \
  # Also copy the ELF interpreter, which ldd does not always list
  interp="$(readelf -l /usr/local/bin/yt-dlp | awk '/Requesting program interpreter/ {print $NF}' | tr -d "]")"; \
  [ -n "$interp" ] && cp -v --parents "$interp" /opt/ytlibs || true; \
  \
  # ffmpeg (static build, includes ffprobe). The mirror keeps only the current
  # release and one prior, so a pin goes stale as a 404. Fall back to the
  # rolling release when that happens rather than failing the build.
  ff_url="$ffmpeg_pinned_url"; \
  if ! curl -fL --retry 5 --connect-timeout 15 "$ff_url" -o /tmp/ffmpeg.tar.xz; then \
    ff_url="$ffmpeg_release_url"; \
    curl -fL --retry 5 --connect-timeout 15 "$ff_url" -o /tmp/ffmpeg.tar.xz; \
  fi; \
  xz -t /tmp/ffmpeg.tar.xz; \
  mkdir -p /opt/ffmpeg; \
  tar -xJf /tmp/ffmpeg.tar.xz -C /opt/ffmpeg --strip-components=1; \
  install -m 0755 /opt/ffmpeg/ffmpeg /usr/local/bin/ffmpeg; \
  install -m 0755 /opt/ffmpeg/ffprobe /usr/local/bin/ffprobe; \
  cp /etc/ssl/certs/ca-certificates.crt /ca-certificates.crt; \
  ls -lh /usr/local/bin/yt-dlp /usr/local/bin/ffmpeg /usr/local/bin/ffprobe /ca-certificates.crt

# ---- Dev target: shell, curl, real yt-dlp -----------------------------------
# YTD_DEV=true makes the server read templates and static files from disk, so
# docker-compose.dev.yaml mounts internal/web over this image's /app.
FROM debian:bookworm-slim AS dev
WORKDIR /app
RUN apt-get update \
  && apt-get install -y --no-install-recommends ca-certificates curl \
  && update-ca-certificates \
  && rm -rf /var/lib/apt/lists/*
COPY --from=media /usr/local/bin/yt-dlp /usr/local/bin/yt-dlp
COPY --from=media /usr/local/bin/ffmpeg /usr/local/bin/ffmpeg
COPY --from=media /usr/local/bin/ffprobe /usr/local/bin/ffprobe
COPY --from=build /bin/ytd /usr/local/bin/ytd
ENTRYPOINT ["/usr/local/bin/ytd"]

# ---- E2E target: the test runner --------------------------------------------
# Reuses the build stage, which already holds the modules and source.
FROM build AS e2e
CMD ["go", "test", "-tags", "e2e", "./e2e/...", "-v", "-count=1"]

# ---- Runtime target: the deploy artifact (default) --------------------------
FROM gcr.io/distroless/cc-debian12:nonroot AS runtime
WORKDIR /app

COPY --from=build /bin/ytd /usr/local/bin/ytd
COPY --from=media /usr/local/bin/yt-dlp /usr/local/bin/yt-dlp
COPY --from=media /usr/local/bin/ffmpeg /usr/local/bin/ffmpeg
COPY --from=media /usr/local/bin/ffprobe /usr/local/bin/ffprobe

# CA bundle plus yt-dlp's required shared libs, which distroless lacks
COPY --from=media /ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=media /opt/ytlibs/ /

ENV SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt \
    PATH=/usr/local/bin:$PATH
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/ytd"]
