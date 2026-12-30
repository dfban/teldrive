package jobs

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
	"github.com/tgdrive/teldrive/v2/internal/dbtypes"
	"github.com/tgdrive/teldrive/v2/internal/telegramstore"
)

const OrphanCleanupKind = "teldrive_cleanup_orphaned_telegram_parts"

// maxOrphanOutputBytes bounds the recorded job output well below River's
// 32MB limit, so a badly damaged channel degrades to counters instead of
// failing the sweep.
const maxOrphanOutputBytes = 16 << 20

type OrphanCleanupArgs struct{}

func (OrphanCleanupArgs) Kind() string { return OrphanCleanupKind }
func (OrphanCleanupArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: CleanupQueue, MaxAttempts: 3, Priority: 3}
}

// OrphanCleanupOutput is recorded as the River job output when the sweep
// completes, so operators can inspect per-run counters without log access.
type OrphanCleanupOutput struct {
	Channels    int       `json:"channels"`
	Scanned     int       `json:"scanned"`
	Deleted     int       `json:"deleted"`
	Cutoff      time.Time `json:"cutoff"`
	CompletedAt time.Time `json:"completedAt"`
	// BrokenFiles lists active files with DB-referenced messages missing from
	// Telegram, so owners know what to re-upload. The list is uncapped;
	// limitBrokenFilesSize degrades to counters when it would exceed the
	// job-output size budget.
	BrokenFiles     []BrokenFile `json:"brokenFiles"`
	BrokenTotal     int          `json:"brokenTotal"`
	BrokenTruncated bool         `json:"brokenTruncated"`
}

// BrokenFile is one active file with at least one referenced part message
// absent from its Telegram channel.
type BrokenFile struct {
	FileID            string  `json:"fileId"`
	Name              string  `json:"name"`
	Size              int64   `json:"size"`
	ChannelID         int64   `json:"channelId"`
	MissingMessageIDs []int64 `json:"missingMessageIds"`
}

// findBrokenFiles returns files with referenced messages absent from the
// Telegram listing, grouped by file and sorted by name.
func findBrokenFiles(seen map[int64]struct{}, rows []*sqlcgen.ListChannelReferencedPartsRow, channelID int64) []BrokenFile {
	type pending struct {
		name string
		size int64
		ids  []int64
	}
	byFile := make(map[string]*pending)
	order := make([]string, 0)
	for _, row := range rows {
		if _, ok := seen[row.MessageID]; ok {
			continue
		}
		fileID, ok := dbtypes.GoogleUUID(row.FileID)
		if !ok {
			continue
		}
		key := fileID.String()
		entry, ok := byFile[key]
		if !ok {
			entry = &pending{name: row.FileName, size: row.FileSize.Int64}
			byFile[key] = entry
			order = append(order, key)
		}
		entry.ids = append(entry.ids, row.MessageID)
	}
	files := make([]BrokenFile, 0, len(order))
	for _, key := range order {
		entry := byFile[key]
		slices.Sort(entry.ids)
		files = append(files, BrokenFile{FileID: key, Name: entry.name, Size: entry.size, ChannelID: channelID, MissingMessageIDs: entry.ids})
	}
	slices.SortFunc(files, func(a, b BrokenFile) int {
		if result := strings.Compare(a.Name, b.Name); result != 0 {
			return result
		}
		return strings.Compare(a.FileID, b.FileID)
	})
	return files
}

// limitBrokenFilesSize drops the broken-file list, keeping counters, when
// the marshaled output would exceed maxBytes. The sweep still completes
// with full totals instead of failing on oversized job output.
func limitBrokenFilesSize(output OrphanCleanupOutput, maxBytes int) OrphanCleanupOutput {
	if len(output.BrokenFiles) == 0 {
		return output
	}
	raw, err := json.Marshal(output)
	if err != nil || len(raw) <= maxBytes {
		return output
	}
	output.BrokenFiles = []BrokenFile{}
	output.BrokenTruncated = true
	return output
}

type OrphanedTelegramPartsCleanupWorker struct {
	river.WorkerDefaults[OrphanCleanupArgs]
	queries    *sqlcgen.Queries
	lister     telegramstore.DocumentMessageLister
	storage    telegramstore.Storage
	minimumAge time.Duration
}

func NewOrphanedTelegramPartsCleanupWorker(pool *pgxpool.Pool, storage telegramstore.Storage, lister telegramstore.DocumentMessageLister, minimumAge time.Duration) *OrphanedTelegramPartsCleanupWorker {
	return &OrphanedTelegramPartsCleanupWorker{queries: sqlcgen.New(pool), storage: storage, lister: lister, minimumAge: minimumAge}
}

func (w *OrphanedTelegramPartsCleanupWorker) Timeout(*river.Job[OrphanCleanupArgs]) time.Duration {
	return 4 * time.Hour
}

// Consume jobs left in existing databases without touching Telegram or the catalog.
func (w *OrphanedTelegramPartsCleanupWorker) Work(ctx context.Context, _ *river.Job[OrphanCleanupArgs]) error {
	slog.InfoContext(ctx, "orphaned Telegram part cleanup disabled; skipping job")
	return nil
}
