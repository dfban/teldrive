package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
)

const TrashCleanupSweepKind = "teldrive_cleanup_trash"

var ErrTrashCleanupNotConfigured = errors.New("trash cleanup worker is not configured")

type TrashCleanupSweepArgs struct {
	Retention string `json:"retention,omitempty"`
}

func (TrashCleanupSweepArgs) Kind() string { return TrashCleanupSweepKind }

func (TrashCleanupSweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: CleanupQueue, MaxAttempts: 3, Priority: 1}
}

type TrashCleanupWorker struct {
	river.WorkerDefaults[TrashCleanupSweepArgs]
	pool    *pgxpool.Pool
	queries *sqlcgen.Queries
	service PurgeService
	now     func() time.Time
}

func NewTrashCleanupWorker(pool *pgxpool.Pool, service PurgeService) *TrashCleanupWorker {
	return &TrashCleanupWorker{pool: pool, queries: sqlcgen.New(pool), service: service, now: time.Now}
}

func (w *TrashCleanupWorker) Timeout(*river.Job[TrashCleanupSweepArgs]) time.Duration {
	return 2 * time.Hour
}

// Existing databases may still enqueue this job. Only explicit API requests can purge files.
func (w *TrashCleanupWorker) Work(context.Context, *river.Job[TrashCleanupSweepArgs]) error {
	return nil
}
