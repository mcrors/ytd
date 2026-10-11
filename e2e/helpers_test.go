//go:build e2e

// Helpers for the e2e suite.
//
// The suite drives the real HTTP surface of a containerised server running the
// real yt-dlp binary. There is no stub: downloads are made deterministic by
// pointing yt-dlp at a fixture server this test binary runs itself, so the
// suite needs Docker but no network access. See docker-compose.test.yaml.
//
// Every assertion is on a status code, on the HTML fragment HTMX would
// receive, or on a file the app wrote to the shared data volume.
package e2e

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Port the fixture server binds inside the test container.
const fixturePort = "8099"

// fixtureBase is the URL the APP uses to reach the fixture server, so it is
// resolved in the app container's network namespace, not this one. Compose
// sets it to the test service's name.
func fixtureBase() string {
	if v := os.Getenv("YTD_FIXTURE_BASE"); v != "" {
		return v
	}
	return "http://localhost:" + fixturePort
}

// fixtureURL builds a URL to submit to the app for one of the fixture routes.
func fixtureURL(route string) string {
	return fixtureBase() + route
}

// yt-dlp derives a title from the filename when a URL carries no metadata, so
// the fixture's title is its stem. The generic extractor reports no height,
// uploader or channel for a plain media URL.
const fixtureTitle = "sample"

func baseURL() string {
	if u := os.Getenv("YTD_BASE_URL"); u != "" {
		return u
	}
	return "http://localhost:8080"
}

// mediaDir is where the app writes downloads, as seen from this container.
// docker-compose.test.yaml mounts the app's data volume here read-only.
func mediaDir() string {
	if v := os.Getenv("YTD_TEST_MEDIA_DIR"); v != "" {
		return v
	}
	return "/data/media"
}

func TestMain(m *testing.M) {
	srv, err := startFixtureServer(":" + fixturePort)
	if err != nil {
		fmt.Fprintf(os.Stderr, "starting fixture server: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	srv.Close()
	os.Exit(code)
}

// get issues a GET and returns the status code and body.
func get(t *testing.T, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(baseURL() + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("GET %s: reading body: %v", path, err)
	}
	return resp.StatusCode, string(body)
}

// postForm issues a form POST and returns the status code and body.
func postForm(t *testing.T, path string, form url.Values) (int, string) {
	t.Helper()
	resp, err := http.PostForm(baseURL()+path, form)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("POST %s: reading body: %v", path, err)
	}
	return resp.StatusCode, string(body)
}

// The submit and status handlers both return the download-row fragment, whose
// wrapper carries id="download-<id>" and data-status="<status>".
var (
	rowIDRe     = regexp.MustCompile(`id="download-(\d+)"`)
	rowStatusRe = regexp.MustCompile(`data-status="(\w+)"`)
)

// terminalStatuses are the states a download does not leave.
var terminalStatuses = map[string]bool{
	"completed": true,
	"failed":    true,
	"cancelled": true,
}

// rowStatus reads the status out of a download-row fragment.
func rowStatus(body string) (string, bool) {
	m := rowStatusRe.FindStringSubmatch(body)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// submitDownload posts to /downloads and returns the new download's id.
// targetDir is relative to the media root and is created if absent, so each
// test can claim its own directory and avoid filename collisions with others.
func submitDownload(t *testing.T, route, preset, targetDir, newName string) string {
	t.Helper()
	code, body := postForm(t, "/downloads", url.Values{
		"url":       {fixtureURL(route)},
		"format":    {preset},
		"targetDir": {targetDir},
		"newName":   {newName},
	})
	if code != http.StatusOK {
		t.Fatalf("POST /downloads: status %d, want 200\nbody: %s", code, body)
	}
	m := rowIDRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("POST /downloads: no download id in response\nbody: %s", body)
	}
	return m[1]
}

// awaitStatus polls a download's status fragment until it reports want, then
// returns that fragment.
//
// Statuses set by the queue: queued, downloading, completed, failed, cancelled.
// Reaching a terminal state other than want fails immediately rather than
// waiting out the timeout, so a broken download reports in seconds and the
// fragment carrying yt-dlp's error lands in the failure message.
func awaitStatus(t *testing.T, id, want string, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last string
	for time.Now().Before(deadline) {
		code, body := get(t, "/downloads/"+id+"/status")
		if code != http.StatusOK {
			t.Fatalf("GET status for download %s: status %d, want 200", id, code)
		}
		last = body

		got, ok := rowStatus(body)
		if !ok {
			t.Fatalf("no data-status in fragment for download %s:\n%s", id, body)
		}
		if got == want {
			return body
		}
		if terminalStatuses[got] {
			t.Fatalf("download %s settled on %q, want %q\nfragment: %s", id, got, want, body)
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("download %s never reached %q within %s\nlast fragment: %s", id, want, timeout, last)
	return ""
}

// requireFile asserts that the app wrote a non-empty file at the given path
// relative to the media root.
func requireFile(t *testing.T, relPath string) os.FileInfo {
	t.Helper()
	full := filepath.Join(mediaDir(), relPath)
	info, err := os.Stat(full)
	if err != nil {
		t.Fatalf("expected a downloaded file at %s: %v\n%s", full, err, listDir(filepath.Dir(full)))
	}
	if info.Size() == 0 {
		t.Errorf("file at %s is empty", full)
	}
	return info
}

// globPartFiles returns any yt-dlp partial files left in a directory relative
// to the media root. An empty result is what a clean cancellation looks like.
func globPartFiles(t *testing.T, relDir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(mediaDir(), relDir, "*.part"))
	if err != nil {
		t.Fatalf("globbing for .part files: %v", err)
	}
	return matches
}

// listDir renders a directory's contents for failure messages.
func listDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Sprintf("(cannot list %s: %v)", dir, err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "contents of %s:\n", dir)
	for _, e := range entries {
		fmt.Fprintf(&b, "  %s\n", e.Name())
	}
	return b.String()
}
