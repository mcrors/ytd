//go:build e2e

package e2e

import (
	"embed"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"
)

// sampleFixture holds the media file the app downloads during these tests.
// It is a 3-second h264 + AAC clip generated with ffmpeg and committed as-is,
// so the bytes never change between runs.
//
//go:embed testdata/sample.mp4
var sampleFS embed.FS

// Routes the fixture server exposes. Tests submit these to the app, which
// hands them to the real yt-dlp binary.
const (
	// fixtureOK serves the clip at full speed.
	fixtureOK = "/sample.mp4"
	// fixtureSlow serves the same bytes in small chunks with a pause between
	// each, giving a cancellation test time to act mid-download.
	fixtureSlow = "/slow.mp4"
	// fixtureMissing returns 404, which yt-dlp reports as a failed download.
	fixtureMissing = "/missing.mp4"
)

// Trickle rate for fixtureSlow. The clip is roughly 42KB, so 2KB every 300ms
// stretches the download over about six seconds. yt-dlp's title extraction is
// unaffected: --print implies simulate, so it probes rather than downloads,
// and returns in under a second even against this route.
const (
	slowChunk = 2048
	slowPause = 300 * time.Millisecond
)

// startFixtureServer listens on addr and serves the fixture routes. It binds
// all interfaces so the app container can reach it by compose service name.
func startFixtureServer(addr string) (*http.Server, error) {
	clip, err := sampleFS.ReadFile("testdata/sample.mp4")
	if err != nil {
		return nil, fmt.Errorf("reading embedded fixture: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+fixtureOK, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", strconv.Itoa(len(clip)))
		w.Write(clip)
	})
	mux.HandleFunc("GET "+fixtureSlow, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", strconv.Itoa(len(clip)))
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for i := 0; i < len(clip); i += slowChunk {
			if _, err := w.Write(clip[i:min(i+slowChunk, len(clip))]); err != nil {
				return // the download was cancelled and yt-dlp hung up
			}
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(slowPause):
			}
		}
	})
	mux.HandleFunc("GET "+fixtureMissing, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listening on %s: %w", addr, err)
	}
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	return srv, nil
}
