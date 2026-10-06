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

// The yt-dlp check probes YTD_YTDLP_BIN, which the test compose file points at
// the stub. The stub answers --version, so readiness must be green.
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

// The title is fetched synchronously on submit, so it must already be in the
// first fragment the browser receives.
func TestSubmitDownload_ReturnsRowWithTitle(t *testing.T) {
	id := submitDownload(t, urlOK, "best")
	_, body := get(t, "/downloads/"+id+"/status")
	if !strings.Contains(body, stubTitle) {
		t.Errorf("fragment does not contain the fetched title %q\nbody: %s", stubTitle, body)
	}
}

func TestDownload_Completes(t *testing.T) {
	id := submitDownload(t, urlOK, "best")
	body := awaitStatus(t, id, "completed", 30*time.Second)

	// A completed row stops polling and drops the cancel button.
	if strings.Contains(body, "hx-trigger") {
		t.Errorf("completed row still polls\nbody: %s", body)
	}
	if strings.Contains(body, "/cancel") {
		t.Errorf("completed row still offers cancel\nbody: %s", body)
	}
}

func TestDownload_FailureSurfacesErrorMessage(t *testing.T) {
	id := submitDownload(t, urlFail, "best")
	body := awaitStatus(t, id, "failed", 30*time.Second)

	if !strings.Contains(body, "forced failure for testing") {
		t.Errorf("failed row does not show the yt-dlp stderr\nbody: %s", body)
	}
}

func TestDownload_Cancel(t *testing.T) {
	id := submitDownload(t, urlSlow, "best")
	awaitStatus(t, id, "downloading", 30*time.Second)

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

	awaitStatus(t, id, "cancelled", 30*time.Second)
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
