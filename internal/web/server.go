package web

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/mcrors/ytd/internal/format"
)

//go:embed templates static
var embeddedFiles embed.FS

type Queue interface {
	GetTitle(ctx context.Context, url string) (string, error)
	Enqueue(ctx context.Context, url, targetDir, newName string, format format.Format, title string) (int64, error)
	Cancel(id int64)
}

type server struct {
	queue     Queue
	baseDir   string
	db        *sql.DB
	tmpls     map[string]*template.Template
	fragTmpls map[string]*template.Template
	dev       bool

	ytDlpBin string

	// assetFS holds templates/ and static/. It is the embedded FS normally,
	// and the on-disk source tree in dev mode so edits need no rebuild.
	assetFS fs.FS
}

// Options carries the server's configuration. It is built from config.Config
// in main, which keeps the web package free of a dependency on config.
type Options struct {
	// BaseDir is the media root. Downloads and the folder browser are
	// confined to it.
	BaseDir string
	// Dev reloads templates and static files from disk on every request.
	Dev bool
	// YtDlpBin is the yt-dlp executable the readiness check probes.
	YtDlpBin string
}

func RegisterRoutes(mux *http.ServeMux, queue Queue, db *sql.DB, opts Options) error {
	// In dev mode templates and static files are read from disk per request.
	// os.DirFS resolves relative to the process CWD, so the server must run
	// from the repo root. See the `dev` and `dev-up` Makefile targets.
	assetFS := fs.FS(embeddedFiles)
	if opts.Dev {
		assetFS = os.DirFS("internal/web")
	}

	s := &server{
		queue:    queue,
		baseDir:  opts.BaseDir,
		db:       db,
		dev:      opts.Dev,
		ytDlpBin: opts.YtDlpBin,
		assetFS:  assetFS,
	}

	if !opts.Dev {
		tmpls, err := loadTemplates(embeddedFiles)
		if err != nil {
			return fmt.Errorf("loading templates: %w", err)
		}
		s.tmpls = tmpls

		frags, err := loadFragments(embeddedFiles)
		if err != nil {
			return fmt.Errorf("loading fragments: %w", err)
		}
		s.fragTmpls = frags
	}

	staticFS, err := fs.Sub(s.assetFS, "static")
	if err != nil {
		return fmt.Errorf("static sub-fs: %w", err)
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(staticFS)))

	mux.HandleFunc("GET /", s.indexHandler)
	mux.HandleFunc("GET /healthz", s.healthzHandler)
	mux.HandleFunc("GET /readyz", s.readyzHandler)
	mux.HandleFunc("POST /downloads", s.submitHandler)
	mux.HandleFunc("GET /downloads/{id}/status", s.statusHandler)
	mux.HandleFunc("DELETE /downloads/{id}/cancel", s.cancelHandler)
	mux.HandleFunc("GET /downloads/history", s.historyHandler)
	mux.HandleFunc("GET /folders", s.foldersHandler)
	mux.HandleFunc("POST /folders", s.createFolderHandler)

	return nil
}

func loadHTMLFiles(fsys fs.FS, glob string, extras ...string) (map[string]*template.Template, error) {
	files, err := fs.Glob(fsys, glob)
	if err != nil {
		return nil, err
	}
	prefix := glob[:strings.LastIndex(glob, "/")+1]
	tmpls := make(map[string]*template.Template, len(files))
	for _, f := range files {
		parseFiles := append(extras, f)
		t, err := template.New("").ParseFS(fsys, parseFiles...)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", f, err)
		}
		tmpls[f[len(prefix):]] = t
	}
	return tmpls, nil
}

func loadTemplates(fsys fs.FS) (map[string]*template.Template, error) {
	return loadHTMLFiles(fsys, "templates/pages/*.html", "templates/layout.html")
}

func loadFragments(fsys fs.FS) (map[string]*template.Template, error) {
	return loadHTMLFiles(fsys, "templates/fragments/*.html")
}
