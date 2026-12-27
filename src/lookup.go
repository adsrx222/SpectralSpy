package SpectralSpy

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/adsrx222/SpectralSpy/matching"
)

// Stay below SQLite's traditional 999-variable limit. Batching changes neither
// the schema nor the lookup/weight semantics and also works with larger limits.
const lookupBatchSize = 900

type lookupTiming struct{ query, stream time.Duration }

type occurrenceQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func lookupOccurrences(ctx context.Context, db *sql.DB, hashes []uint64) (map[uint64][]matching.Occurrence, lookupTiming, error) {
	occurrences := make(map[uint64][]matching.Occurrence)
	var timing lookupTiming
	var source occurrenceQuerier = db
	var tx *sql.Tx
	if len(hashes) > lookupBatchSize {
		var err error
		tx, err = db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, timing, fmt.Errorf("begin lookup snapshot: %w", err)
		}
		defer tx.Rollback()
		source = tx
	}
	for start := 0; start < len(hashes); start += lookupBatchSize {
		batch := hashes[start:min(start+lookupBatchSize, len(hashes))]
		t, err := lookupBatch(ctx, source, batch, occurrences)
		if err != nil {
			return nil, timing, err
		}
		timing.query += t.query
		timing.stream += t.stream
	}
	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, timing, fmt.Errorf("finish lookup snapshot: %w", err)
		}
	}
	return occurrences, timing, nil
}

func lookupBatch(ctx context.Context, db occurrenceQuerier, hashes []uint64, dest map[uint64][]matching.Occurrence) (lookupTiming, error) {
	var timing lookupTiming
	args := make([]any, len(hashes))
	for i, hash := range hashes {
		args[i] = int64(hash)
	}
	query := `SELECT ah.hash, ah.song_id, ah.anchor_time, COALESCE(hw.weight, 1.0)
 FROM audio_hashes ah
 LEFT JOIN hash_weight hw ON ah.hash = hw.hash
 WHERE ah.hash IN (` + strings.TrimSuffix(strings.Repeat("?,", len(args)), ",") + `)`
	t := time.Now()
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return timing, fmt.Errorf("database query failed: %w", err)
	}
	defer rows.Close()
	timing.query = time.Since(t)
	t = time.Now()
	for rows.Next() {
		var signedHash int64
		var occurrence matching.Occurrence
		if err := rows.Scan(&signedHash, &occurrence.SongID, &occurrence.AnchorTime, &occurrence.Weight); err != nil {
			return timing, fmt.Errorf("database row scan failed: %w", err)
		}
		occurrence.Hash = uint64(signedHash)
		dest[occurrence.Hash] = append(dest[occurrence.Hash], occurrence)
	}
	if err := rows.Err(); err != nil {
		return timing, fmt.Errorf("database read error: %w", err)
	}
	timing.stream = time.Since(t)
	return timing, nil
}
