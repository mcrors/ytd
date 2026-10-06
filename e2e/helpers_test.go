//go:build e2e

// Helpers for the e2e suite.
//
// The suite drives the real HTTP surface of a containerised server, so every
// assertion is on a status code or on the HTML fragment HTMX would receive.
// yt-dlp is replaced by e2e/testdata/yt-dlp-stub, whose behaviour is selected
// by the submitted URL. See docker-compose.test.yaml.
package e2e

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Stub-triggering URLs. The stub matches on substrings of the URL, so these
// are the handles the tests use to choose a download outcome.
const (
	urlOK     = "https://youtu.be/stub-ok"
	urlFail   = "https://youtu.be/stub-fail"
	urlSlow   = "https://youtu.be/stub-slow"
	stubTitle = "Stub Video Title"
)

func baseURL() string {
	if u := os.Getenv("YTD_BASE_URL"); u != "" {
		return u
	}
	return "http://localhost:8080"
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
// wrapper carries id="download-<id>".
var rowIDRe = regexp.MustCompile(`id="download-(\d+)"`)

// submitDownload posts to /downloads and returns the new download's id.
func submitDownload(t *testing.T, videoURL, preset string) string {
	t.Helper()
	code, body := postForm(t, "/downloads", url.Values{
		"url":    {videoURL},
		"format": {preset},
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
// returns that fragment. The status text sits in the row as plain text, so a
// substring match is enough.
//
// Statuses set by the queue: queued, downloading, completed, failed, cancelled.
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
		if strings.Contains(body, want) {
			return body
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("download %s never reached %q within %s\nlast fragment: %s", id, want, timeout, last)
	return ""
}
