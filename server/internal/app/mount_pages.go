package app

import (
	"context"
	"database/sql"
	"errors"

	"banyan/server/internal/collab"
	"banyan/server/internal/export"
	"banyan/server/internal/pagecomments"
	"banyan/server/internal/pageexport"
	"banyan/server/internal/pagefiles"
	"banyan/server/internal/pages"
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/jobs"
	"banyan/server/internal/platform/timestamp"
)

// Docs pages (D4): the page routes, page files, comments and export, and the projection of co-edited pages.
func init() {
	register(func(m *Mount) error {
		store := pages.NewStore(m.DB)
		pages.Register(m.Router, m.Auth, store)
		// docs.copy_rows copies the rows of a large database in a page duplicate, a batch per transaction.
		if err := m.Job(pages.CopyRowsKind(), func(ctx context.Context, job jobs.JobContext) error {
			if err := store.RunCopyRowsJob(ctx, job.Job.Payload); err != nil {
				return jobs.Retryable("copying database rows failed: " + err.Error())
			}
			return nil
		}); err != nil {
			return err
		}
		files := pagefiles.NewStore(m.DB, m.Uploads)
		pagefiles.Register(m.Router, m.Auth, files)
		pageexport.Register(m.Router, m.Auth, pageexport.NewLoader(m.DB), files, m.Config.HTTP.PublicOrigin,
			export.DefaultLimits)
		pagecomments.Register(m.Router, m.Auth, pagecomments.NewStore(m.DB))
		collab.ProjectPage = projectPage
		return nil
	})
}

func projectPage(ctx context.Context, tx *sql.Tx, pageID, _ id.ID, blocks []any, editor *id.ID, audit bool,
	now timestamp.Millis) (bool, error) {
	changed, err := pages.ProjectCollabContent(ctx, tx, pageID, blocks, editor, audit, "collab-"+pageID.String(), now)
	switch {
	case err == nil:
		return changed, nil
	case errors.Is(err, pages.ErrNotFound):
		return false, collab.ErrNotFound
	case errors.Is(err, pages.ErrCorrupt):
		return false, &collab.CorruptError{Detail: err.Error()}
	}
	return false, err
}
