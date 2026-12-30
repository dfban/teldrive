//go:build integration

package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/tgdrive/teldrive/v2/internal/jobs"
	testpostgres "github.com/tgdrive/teldrive/v2/internal/testutil/postgres"
)

func TestTrashCleanupWorkerPreservesExpiredTrashedRoots(t *testing.T) {
	db := testpostgres.New(t)
	ctx := context.Background()
	if _, err := db.Pool.Exec(ctx, "INSERT INTO users (user_id) VALUES (1001)"); err != nil {
		t.Fatal(err)
	}

	expiredRootID := uuid.New()
	expiredChildID := uuid.New()
	recentRootID := uuid.New()
	if _, err := db.Pool.Exec(ctx, `
INSERT INTO files (id, user_id, parent_id, name, kind, size, status, mod_time, deleted_at)
VALUES
    ($1, 1001, NULL, 'expired-root', 'folder', NULL, 'trashed', now(), now() - interval '40 days'),
    ($2, 1001, $1, 'expired-child', 'file', 0, 'trashed', now(), now() - interval '40 days'),
    ($3, 1001, NULL, 'recent-root', 'file', 0, 'trashed', now(), now() - interval '2 days')
`, expiredRootID, expiredChildID, recentRootID); err != nil {
		t.Fatal(err)
	}

	service := &recordingPurgeService{after: func(ctx context.Context, userID int64, fileID uuid.UUID) error {
		if _, err := db.Pool.Exec(ctx, "DELETE FROM files WHERE user_id = $1 AND parent_id = $2", userID, fileID); err != nil {
			return err
		}
		_, err := db.Pool.Exec(ctx, "DELETE FROM files WHERE user_id = $1 AND id = $2", userID, fileID)
		return err
	}}
	worker := jobs.NewTrashCleanupWorker(db.Pool, service)
	job := &river.Job[jobs.TrashCleanupSweepArgs]{Args: jobs.TrashCleanupSweepArgs{Retention: "720h"}}
	if err := worker.Work(ctx, job); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	calls := service.callsSnapshot()
	if len(calls) != 0 {
		t.Fatalf("purge calls = %#v", calls)
	}

	if got := (jobs.TrashCleanupSweepArgs{}).Kind(); got != jobs.TrashCleanupSweepKind {
		t.Fatalf("Kind() = %q", got)
	}
	opts := (jobs.TrashCleanupSweepArgs{}).InsertOpts()
	if opts.Queue != jobs.CleanupQueue || opts.MaxAttempts != 3 || opts.Priority != 1 {
		t.Fatalf("InsertOpts() = %#v", opts)
	}
	if got := worker.Timeout(job); got != 2*time.Hour {
		t.Fatalf("Timeout() = %s", got)
	}
}

func TestTrashCleanupWorkerIgnoresRetention(t *testing.T) {
	db := testpostgres.New(t)
	ctx := context.Background()
	worker := jobs.NewTrashCleanupWorker(db.Pool, &recordingPurgeService{})
	job := &river.Job[jobs.TrashCleanupSweepArgs]{Args: jobs.TrashCleanupSweepArgs{Retention: "not-a-duration"}}
	if err := worker.Work(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := jobs.NewTrashCleanupWorker(db.Pool, nil).Work(ctx, job); err != nil {
		t.Fatalf("nil service error = %v", err)
	}
}

func TestTrashCleanupWorkerPreservesMultiplePages(t *testing.T) {
	db := testpostgres.New(t)
	ctx := context.Background()
	if _, err := db.Pool.Exec(ctx, "INSERT INTO users (user_id) VALUES (1001)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `
INSERT INTO files (user_id, name, kind, size, status, mod_time, deleted_at)
SELECT 1001, 'trashed-' || value, 'file', 0, 'trashed', now(), now() - interval '40 days'
FROM generate_series(1, 1001) AS value
`); err != nil {
		t.Fatal(err)
	}

	service := &recordingPurgeService{after: func(ctx context.Context, userID int64, fileID uuid.UUID) error {
		_, err := db.Pool.Exec(ctx, "DELETE FROM files WHERE user_id = $1 AND id = $2", userID, fileID)
		return err
	}}
	worker := jobs.NewTrashCleanupWorker(db.Pool, service)
	job := &river.Job[jobs.TrashCleanupSweepArgs]{Args: jobs.TrashCleanupSweepArgs{Retention: "720h"}}
	if err := worker.Work(ctx, job); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if len(service.callsSnapshot()) != 0 || len(service.batchesSnapshot()) != 0 {
		t.Fatal("automatic purge attempted")
	}
}

func TestRuntimeDoesNotScheduleDeletion(t *testing.T) {
	db := testpostgres.New(t)
	ctx := context.Background()
	runtime, err := jobs.NewRuntime(db.Pool, &cleanupStorage{}, &recordingPurgeService{})
	if err != nil {
		t.Fatalf("NewRuntime() error = %v", err)
	}
	if err := runtime.Start(ctx); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer func() {
		if err := runtime.Stop(ctx); err != nil {
			t.Errorf("Stop() error = %v", err)
		}
	}()

	periodicJobs, err := runtime.ListPeriodicJobs(ctx)
	if err != nil {
		t.Fatalf("ListPeriodicJobs() error = %v", err)
	}
	for _, job := range periodicJobs {
		if job.Kind == jobs.TrashCleanupSweepKind || job.Kind == jobs.PurgeSweepKind {
			t.Fatalf("unexpected deletion schedule: %s", job.Kind)
		}
	}
}
