package queue

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"sync"

	"github.com/mcrors/ytd/internal/format"
)

const bufferSize = 100

type Downloader interface {
	Download(ctx context.Context, url, targetDir, newName string, format format.Format, onProgress func(int)) error
	GetTitle(ctx context.Context, url string) (string, error)
}

type DownloadJob struct {
	ID        int64
	URL       string
	TargetDir string // absolute path, already validated by the enqueuing layer
	NewName   string
	Format    format.Format
	Title     string
}

type Queue struct {
	dl       Downloader
	db       *sql.DB
	jobs     chan DownloadJob
	workers  int
	wg       sync.WaitGroup
	mu       sync.Mutex
	inFlight map[int64]context.CancelFunc
}

func New(workers int, db *sql.DB, dl Downloader) *Queue {
	return &Queue{
		dl:       dl,
		db:       db,
		workers:  workers,
		jobs:     make(chan DownloadJob, bufferSize),
		inFlight: make(map[int64]context.CancelFunc),
	}
}

// Cancel stops an in-progress download by cancelling its context.
// If the download is already completed or cancelled, this is a no-op.
func (q *Queue) Cancel(id int64) {
	q.mu.Lock()
	cancel, ok := q.inFlight[id]
	q.mu.Unlock()
	if ok {
		cancel()
	}
}

func (q *Queue) Start() {
	for range q.workers {
		q.wg.Add(1)
		go q.worker()
	}
}

// Shutdown stops accepting new jobs and waits for in-flight downloads to finish.
func (q *Queue) Shutdown() {
	close(q.jobs)
	q.wg.Wait()
}

// Enqueue persists the job to SQLite and submits it to the worker pool.
// Returns the assigned download ID.
func (q *Queue) Enqueue(ctx context.Context, url, targetDir, newName string, format format.Format, title string) (int64, error) {
	res, err := q.db.ExecContext(ctx, `
		INSERT INTO downloads (url, target_dir, format, status, title)
		VALUES (?, ?, ?, 'queued', ?)
	`, url, targetDir, format, title)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	q.jobs <- DownloadJob{ID: id, URL: url, TargetDir: targetDir, NewName: newName, Format: format, Title: title}
	return id, nil
}

func (q *Queue) worker() {
	defer q.wg.Done()
	for job := range q.jobs {
		q.process(job)
	}
}

func (q *Queue) fetchTitle(ctx context.Context, job DownloadJob) {
	title, err := q.dl.GetTitle(ctx, job.URL)
	if err != nil {
		log.Printf("queue: download %d: fetching title: %v", job.ID, err)
		return
	}
	if _, err := q.db.Exec(`
		UPDATE downloads SET title=?, updated_at=CURRENT_TIMESTAMP WHERE id=?
	`, title, job.ID); err != nil {
		log.Printf("queue: download %d: storing title: %v", job.ID, err)
	}
}

func (q *Queue) process(job DownloadJob) {
	ctx, cancel := context.WithCancel(context.Background())
	q.mu.Lock()
	q.inFlight[job.ID] = cancel
	q.mu.Unlock()
	defer func() {
		cancel()
		q.mu.Lock()
		delete(q.inFlight, job.ID)
		q.mu.Unlock()
	}()

	if _, err := q.db.Exec(`
		UPDATE downloads SET status='downloading', updated_at=CURRENT_TIMESTAMP WHERE id=?
	`, job.ID); err != nil {
		log.Printf("queue: failed to update status for download %d: %v", job.ID, err)
	}

	// The enqueued title is a placeholder. A user-chosen name stays as the
	// title. Otherwise fetch the real one here, off the request path; on
	// failure the URL placeholder stays and the download goes ahead.
	if job.NewName == "" {
		q.fetchTitle(ctx, job)
	}

	err := q.dl.Download(ctx, job.URL, job.TargetDir, job.NewName, job.Format, func(pct int) {
		q.db.Exec(`UPDATE downloads SET progress=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, pct, job.ID)
	})
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			log.Printf("queue: download %d cancelled", job.ID)
			CleanPartFiles(job.TargetDir)
			q.db.Exec(`
				UPDATE downloads SET status='cancelled', updated_at=CURRENT_TIMESTAMP WHERE id=?
			`, job.ID)
			return
		}
		log.Printf("queue: download %d failed: %v", job.ID, err)
		q.db.Exec(`
			UPDATE downloads SET status='failed', error_message=?, updated_at=CURRENT_TIMESTAMP WHERE id=?
		`, err.Error(), job.ID)
		return
	}

	log.Printf("queue: download %d completed", job.ID)
	q.db.Exec(`
		UPDATE downloads SET status='completed', updated_at=CURRENT_TIMESTAMP WHERE id=?
	`, job.ID)
}
