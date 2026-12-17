//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestHealthz(t *testing.T) {
	code, body := get(t, "/healthz")
	if code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", code)
	}

	var payload map[string]string
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decoding body %q: %v", body, err)
	}
	if payload["status"] != "ok" {
		t.Errorf("status: got %q, want \"ok\"", payload["status"])
	}
}

// The yt-dlp check shells out to the real binary, so a green readiness probe
// also proves the image actually ships a working one.
func TestReadyz(t *testing.T) {
	code, body := get(t, "/readyz")
	if code != http.StatusOK {
		t.Fatalf("status: got %d, want 200\nbody: %s", code, body)
	}

	var payload struct {
		Status string            `json:"status"`
		Checks map[string]string `json:"checks"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decoding body %q: %v", body, err)
	}
	if payload.Status != "ok" {
		t.Errorf("status: got %q, want \"ok\"", payload.Status)
	}
	for _, check := range []string{"baseDir", "db", "yt-dlp"} {
		if got := payload.Checks[check]; got != "ok" {
			t.Errorf("%s check: got %q, want \"ok\"", check, got)
		}
	}
}

func TestSubmitDownload_RequiresURL(t *testing.T) {
	code, _ := postForm(t, "/downloads", url.Values{"format": {"best"}})
	if code != http.StatusBadRequest {
		t.Fatalf("status: got %d, want 400", code)
	}
}

// The queue worker fetches the title before it starts the download (ticket
// 35), so by the time the row completes it carries the real title in place of
// the URL placeholder. This proves the real binary's title extraction end to
// end. It does not prove the submit stays under the 3s write timeout: the
// fixture server is local, so extraction here is faster than against YouTube.
func TestSubmitDownload_WorkerFillsInTitle(t *testing.T) {
	id := submitDownload(t, fixtureOK, "best", "submit-title", "")
	body := awaitStatus(t, id, "completed", 60*time.Second)
	if !strings.Contains(body, fixtureTitle) {
		t.Errorf("completed row does not contain the fetched title %q\nbody: %s", fixtureTitle, body)
	}
}

// The full path: real yt-dlp invoked with the args the code builds, downloading
// over HTTP into a directory created for the job, with the row settling on
// completed and dropping its polling and cancel affordances.
func TestDownload_Completes(t *testing.T) {
	id := submitDownload(t, fixtureOK, "best", "completes", "clip")
	body := awaitStatus(t, id, "completed", 60*time.Second)

	requireFile(t, "completes/clip.mp4")

	if strings.Contains(body, "hx-trigger") {
		t.Errorf("completed row still polls\nbody: %s", body)
	}
	if strings.Contains(body, "/cancel") {
		t.Errorf("completed row still offers cancel\nbody: %s", body)
	}
}

// The audio preset adds --extract-audio --audio-format mp3, which makes yt-dlp
// hand the file to ffmpeg. Nothing else in the suite exercises ffmpeg.
func TestDownload_AudioPresetProducesMP3(t *testing.T) {
	id := submitDownload(t, fixtureOK, "audio", "audio-preset", "track")
	awaitStatus(t, id, "completed", 60*time.Second)

	requireFile(t, "audio-preset/track.mp3")
}

// A download into a folder the user just created must land inside it. Folder
// creation and download target resolution both go through pathutil.SafeJoin,
// so this covers the two of them meeting.
func TestDownload_LandsInCreatedFolder(t *testing.T) {
	code, body := postForm(t, "/folders", url.Values{"dir": {"created-first"}})
	if code != http.StatusOK {
		t.Fatalf("POST /folders: status %d, want 200\nbody: %s", code, body)
	}

	id := submitDownload(t, fixtureOK, "best", "created-first", "inside")
	awaitStatus(t, id, "completed", 60*time.Second)

	requireFile(t, "created-first/inside.mp4")
}

// A 404 from the fixture server makes real yt-dlp exit non-zero, and its
// stderr has to reach the row so the user can see why. Asserting on yt-dlp's
// own wording is deliberate: that string is what production renders.
func TestDownload_FailureSurfacesErrorMessage(t *testing.T) {
	id := submitDownload(t, fixtureMissing, "best", "failure", "")
	body := awaitStatus(t, id, "failed", 60*time.Second)

	if !strings.Contains(body, "404") {
		t.Errorf("failed row does not show yt-dlp's error\nbody: %s", body)
	}
}

// Cancelling kills the yt-dlp subprocess mid-transfer. The fixture server
// trickles bytes for this route so there is a window to act in.
func TestDownload_Cancel(t *testing.T) {
	id := submitDownload(t, fixtureSlow, "best", "cancel", "partial")
	awaitStatus(t, id, "downloading", 60*time.Second)

	req, err := http.NewRequest(http.MethodDelete, baseURL()+"/downloads/"+id+"/cancel", nil)
	if err != nil {
		t.Fatalf("building cancel request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE cancel: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("cancel status: got %d, want 204", resp.StatusCode)
	}

	awaitStatus(t, id, "cancelled", 60*time.Second)

	// Cancellation must also clean up the partial file yt-dlp left behind.
	// internal/queue has unit tests for the cleanup itself; this checks it is
	// actually wired into the cancel path.
	if leftovers := globPartFiles(t, "cancel"); len(leftovers) > 0 {
		t.Errorf("cancelled download left partial files behind: %v", leftovers)
	}
}

func TestCreateFolder(t *testing.T) {
	code, body := postForm(t, "/folders", url.Values{"dir": {"history"}})
	if code != http.StatusOK {
		t.Fatalf("status: got %d, want 200\nbody: %s", code, body)
	}
	if !strings.Contains(body, "history") {
		t.Errorf("folder list does not include the new folder\nbody: %s", body)
	}
}

func TestCreateFolder_TraversalRejected(t *testing.T) {
	code, _ := postForm(t, "/folders", url.Values{"dir": {"../../etc/passwd"}})
	if code != http.StatusBadRequest {
		t.Fatalf("status: got %d, want 400", code)
	}
}
