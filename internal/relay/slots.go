package relay

import (
	"context"
	"database/sql"
	"errors"
)

// The Hub only dispatches to an idle Runner under h.mu. Each Runner owns a
// single exclusive execution slot. A newer grant fences every previous worker.
// The deadline includes the Runner timeout and time to deliver the final poll.
func (s *recordStore) reserveSlot(ctx context.Context, machine, project string, change *recordChange) error {
	err := s.db.QueryRowContext(ctx, `INSERT INTO cude_slots(organization,machine,generation,project,task,expires_at)
 VALUES($1,$2,1,$3,$4,clock_timestamp()+interval '15 minutes')
 ON CONFLICT(organization,machine) DO UPDATE SET
 generation=cude_slots.generation+1, project=excluded.project, task=excluded.task,
 started_at=clock_timestamp(),expires_at=excluded.expires_at,finished_at=NULL
 RETURNING generation, started_at`, s.org, machine, project, change.TaskID).Scan(&change.Generation, &change.StartedAt)
	if err != nil {
		return recordUnavailable
	}
	return nil
}

// Consume the lease in the revision transaction. A lost response can retry
// the same board by checksum, but a second payload cannot reuse this grant.
func (s *recordStore) finishSlot(ctx context.Context, tx *sql.Tx, machine, project string, change *recordChange) error {
	if change.Generation < 1 {
		return recordConflict
	}
	err := tx.QueryRowContext(ctx, `UPDATE cude_slots SET finished_at=clock_timestamp()
 WHERE organization=$1 AND machine=$2 AND project=$3 AND task=$4 AND generation=$5
 AND finished_at IS NULL AND expires_at>clock_timestamp()
 RETURNING started_at,finished_at`, s.org, machine, project, change.TaskID, change.Generation).Scan(&change.StartedAt, &change.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return recordConflict
	}
	if err != nil {
		return recordUnavailable
	}
	return nil
}
