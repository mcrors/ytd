package queue_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/mcrors/ytd/internal/db"
	"github.com/mcrors/ytd/internal/format"
	"github.com/mcrors/ytd/internal/queue"
)

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	// Single connection prevents each goroutine from opening a fresh :memory: db.
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	database.SetMaxOpenConns(1)
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate db: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

// funcDownloader lets tests supply Download and GetTitle implementations inline.
type funcDownloader struct {
	download func(ctx context.Context, url, dir, name string, format format.Format, onProgress func(int)) error
	getTitle func(ctx context.Context, url string) (string, error)
}

func (f *funcDownloader) Download(ctx context.Context, url, dir, name string, format format.Format, onProgress func(int)) error {
	return f.download(ctx, url, dir, name, format, onProgress)
}

func (f *funcDownloader) GetTitle(ctx context.Context, url string) (string, error) {
	if f.getTitle != nil {
		return f.getTitle(ctx, url)
	}
	return "Test Video", nil
}

func okDownloader() *funcDownloader {
	return &funcDownloader{download: func(_ context.Context, _, _, _ string, _ format.Format, _ func(int)) error { return nil }}
}

func errDownloader(msg string) *funcDownloader {
	return &funcDownloader{download: func(_ context.Context, _, _, _ string, _ format.Format, _ func(int)) error {
		return errors.New(msg)
	}}
}

func jobStatus(t *testing.T, database *sql.DB, id int64) (status, errMsg string) {
	t.Helper()
	if err := database.QueryRow(
		`SELECT status, error_message FROM downloads WHERE id=?`, id,
	).Scan(&status, &errMsg); err != nil {
		t.Fatalf("querying status for download %d: %v", id, err)
	}
	return
}

func TestQueue_CompletedJob(t *testing.T) {
	database := newTestDB(t)
	q := queue.New(1, database, okDownloader())
	q.Start()

	id, err := q.Enqueue(context.Background(), "https://example.com/video", "/tmp/media", "", format.FormatBest, "")
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	q.Shutdown()

	status, _ := jobStatus(t, database, id)
	if status != "completed" {
		t.Errorf("status = %q, want completed", status)
	}
}

func TestQueue_FailedJob(t *testing.T) {
	database := newTestDB(t)
	q := queue.New(1, database, errDownloader("yt-dlp exploded"))
	q.Start()

	id, err := q.Enqueue(context.Background(), "https://example.com/video", "/tmp/media", "", format.FormatBest, "")
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	q.Shutdown()

	status, errMsg := jobStatus(t, database, id)
	if status != "failed" {
		t.Errorf("status = %q, want failed", status)
	}
	if errMsg == "" {
		t.Error("want non-empty error_message")
	}
}

func TestQueue_BoundedConcurrency(t *testing.T) {
	const workers = 2
	const jobs = 6

	database := newTestDB(t)

	var mu sync.Mutex
	current, maxSeen := 0, 0

	dl := &funcDownloader{download: func(_ context.Context, _, _, _ string, _ format.Format, _ func(int)) error {
		mu.Lock()
		current++
		if current > maxSeen {
			maxSeen = current
		}
		mu.Unlock()

		time.Sleep(20 * time.Millisecond)

		mu.Lock()
		current--
		mu.Unlock()
		return nil
	}}

	q := queue.New(workers, database, dl)
	q.Start()

	for i := range jobs {
		if _, err := q.Enqueue(context.Background(), fmt.Sprintf("https://example.com/video/%d", i), "/tmp/media", "", format.FormatBest, ""); err != nil {
			t.Fatalf("Enqueue %d: %v", i, err)
		}
	}

	q.Shutdown()

	if maxSeen > workers {
		t.Errorf("max concurrent = %d, want <= %d", maxSeen, workers)
	}
	if maxSeen == 0 {
		t.Error("no jobs ran concurrently — workers may not have started")
	}
}

// The worker owns the title fetch (ticket 35). Enqueue stores a placeholder:
// the user's newName if given, otherwise the URL. The worker replaces the
// placeholder with the real title only when there is no newName, and keeps it
// when the fetch fails.
func TestQueue_WorkerFetchesTitle(t *testing.T) {
	const videoURL = "https://example.com/video"

	tests := []struct {
		name          string
		newName       string
		placeholder   string
		titleErr      error
		wantTitle     string
		wantStatus    string
		wantTitleCall int
	}{
		{
			name:          "no new name fetches the real title",
			placeholder:   videoURL,
			wantTitle:     "Real Title",
			wantStatus:    "completed",
			wantTitleCall: 1,
		},
		{
			name:          "new name skips the fetch",
			newName:       "My Name",
			placeholder:   "My Name",
			wantTitle:     "My Name",
			wantStatus:    "completed",
			wantTitleCall: 0,
		},
		{
			name:          "failed fetch keeps the URL and still downloads",
			placeholder:   videoURL,
			titleErr:      errors.New("yt-dlp exploded"),
			wantTitle:     videoURL,
			wantStatus:    "completed",
			wantTitleCall: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			database := newTestDB(t)

			titleCalls := 0
			dl := okDownloader()
			dl.getTitle = func(_ context.Context, _ string) (string, error) {
				titleCalls++
				if tt.titleErr != nil {
					return "", tt.titleErr
				}
				return "Real Title", nil
			}

			q := queue.New(1, database, dl)
			q.Start()

			id, err := q.Enqueue(context.Background(), videoURL, t.TempDir(), tt.newName, format.FormatBest, tt.placeholder)
			if err != nil {
				t.Fatalf("Enqueue: %v", err)
			}

			// Shutdown waits for the worker, so the job has finished below.
			q.Shutdown()

			var stored string
			if err := database.QueryRow(`SELECT title FROM downloads WHERE id=?`, id).Scan(&stored); err != nil {
				t.Fatalf("querying title: %v", err)
			}
			if stored != tt.wantTitle {
				t.Errorf("title = %q, want %q", stored, tt.wantTitle)
			}
			if titleCalls != tt.wantTitleCall {
				t.Errorf("GetTitle called %d times, want %d", titleCalls, tt.wantTitleCall)
			}
			if status, _ := jobStatus(t, database, id); status != tt.wantStatus {
				t.Errorf("status = %q, want %q", status, tt.wantStatus)
			}
		})
	}
}
