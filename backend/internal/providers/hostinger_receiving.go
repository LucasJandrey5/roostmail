package providers

import (
	"context"
	"time"
)

func (s *Service) initReceivingRanges(ctx context.Context, j hostingerJob, c *hostingerScan) error {
	old := map[string]int64{}
	rows, err := s.db.Query(ctx, `SELECT folder,head_uid FROM hostinger_receiving_boundaries WHERE source_id=$1::uuid AND generation=$2 AND source_generation=$3`, j.SID, j.Generation, j.SourceGeneration)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var folder string
		var head int64
		if err = rows.Scan(&folder, &head); err != nil {
			return err
		}
		old[folder] = head
	}
	if err = rows.Err(); err != nil {
		return err
	}
	c.RangeHeads = make([]int64, len(c.Folders))
	c.RangeAfter = make([]int64, len(c.Folders))
	for i, f := range c.Folders {
		c.RangeAfter[i] = old[f.Path]
	}
	c.ProbedAt = time.Now()
	return nil
}

func (s *Service) receivingBoundary(ctx context.Context, j hostingerJob, folder string, head int64) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = s.captureFence(ctx, tx, j); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO hostinger_receiving_boundaries(source_id,folder,generation,source_generation,head_uid) VALUES($1::uuid,$2,$3,$4,$5) ON CONFLICT(source_id,folder) DO UPDATE SET generation=EXCLUDED.generation,source_generation=EXCLUDED.source_generation,head_uid=EXCLUDED.head_uid,completed_at=now()`, j.SID, folder, j.Generation, j.SourceGeneration, head)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Freshness describes the completed recent all-folder probe. Its independent
// catch-up cursor can still contain older unseen arrivals and remains visible.
func (s *Service) receivingFresh(ctx context.Context, j hostingerJob, failures int64) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = s.captureFence(ctx, tx, j); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE hostinger_mailboxes SET last_reconciled_at=now() WHERE source_id=$1::uuid`, j.SID); err != nil {
		return err
	}
	code := ""
	if failures > 0 {
		code = "hostinger_content_invalid"
	}
	if _, err = tx.Exec(ctx, `UPDATE mail_sources SET receiving_status='ready',receiving_error_code=$2,receiving_updated_at=now() WHERE id=$1::uuid`, j.SID, code); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
