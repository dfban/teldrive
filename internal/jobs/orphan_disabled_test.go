package jobs

import (
	"context"
	"testing"

	"github.com/riverqueue/river"
)

func TestQueuedOrphanCleanupIsInert(t *testing.T) {
	// No DB or storage dependencies: a stale job must not access either.
	worker := new(OrphanedTelegramPartsCleanupWorker)
	if err := worker.Work(context.Background(), &river.Job[OrphanCleanupArgs]{}); err != nil {
		t.Fatal(err)
	}
}

func TestQueuedDeletionJobsAreInert(t *testing.T) {
	ctx := context.Background()
	if err := new(TrashCleanupWorker).Work(ctx, &river.Job[TrashCleanupSweepArgs]{}); err != nil {
		t.Fatal(err)
	}
	if err := new(PendingFilePurgeWorker).Work(ctx, &river.Job[PurgeSweepArgs]{}); err != nil {
		t.Fatal(err)
	}
}
