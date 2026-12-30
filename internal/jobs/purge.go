package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
)

const (
	PurgeSweepKind = "teldrive_purge_pending_files"
	PurgeQueue     = CleanupQueue
)

var ErrPurgeNotConfigured = errors.New("pending-file purge worker is not configured")

type PurgeService interface {
	Purge(context.Context, int64, uuid.UUID) error
	PurgeMany(context.Context, int64, []uuid.UUID) error
}

type PurgeSweepArgs struct{}

func (PurgeSweepArgs) Kind() string { return PurgeSweepKind }

func (PurgeSweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: PurgeQueue, MaxAttempts: 3, Priority: 1}
}

type PendingFilePurgeWorker struct {
	river.WorkerDefaults[PurgeSweepArgs]
	pool    *pgxpool.Pool
	queries *sqlcgen.Queries
	service PurgeService
}

func NewPendingFilePurgeWorker(pool *pgxpool.Pool, service PurgeService) *PendingFilePurgeWorker {
	return &PendingFilePurgeWorker{pool: pool, queries: sqlcgen.New(pool), service: service}
}

func (w *PendingFilePurgeWorker) Timeout(*river.Job[PurgeSweepArgs]) time.Duration {
	return 2 * time.Hour
}

// Existing databases may still enqueue this job. Only explicit API requests can purge files.
func (w *PendingFilePurgeWorker) Work(context.Context, *river.Job[PurgeSweepArgs]) error {
	return nil
}
