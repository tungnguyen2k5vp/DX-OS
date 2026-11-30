package notifications

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Worker struct {
	database *pgxpool.Pool
}

func NewWorker(database *pgxpool.Pool) *Worker {
	return &Worker{database: database}
}

func (w *Worker) ProcessBatch(ctx context.Context, batchSize int) (int64, error) {
	if batchSize < 1 || batchSize > 200 {
		batchSize = 50
	}
	tx, err := w.database.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin outbox batch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT id::text FROM outbox_events
		WHERE status = 'PENDING' AND next_attempt_at <= now()
		ORDER BY created_at, id
		FOR UPDATE SKIP LOCKED
		LIMIT $1
	`, batchSize)
	if err != nil {
		return 0, fmt.Errorf("claim outbox batch: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("read claimed outbox events: %w", err)
	}

	var processed int64
	var failed int
	for _, id := range ids {
		// A savepoint isolates delivery failure while retaining the event's claim lock.
		attempt, beginErr := tx.Begin(ctx)
		if beginErr != nil {
			return 0, fmt.Errorf("begin outbox attempt: %w", beginErr)
		}
		_, deliveryErr := attempt.Exec(ctx, `
			INSERT INTO user_notifications (
				outbox_event_id, event_type, resource_type, resource_id,
				organization_id, department_id, recipient_user_id, recipient_role,
				actor_id, title, body, created_at
			)
			SELECT
				id, event_type, resource_type, resource_id,
				organization_id, department_id, recipient_user_id, recipient_role,
				actor_id, title, body, created_at
			FROM outbox_events WHERE id = $1
			ON CONFLICT (outbox_event_id) DO NOTHING
		`, id)
		if deliveryErr != nil {
			if err = attempt.Rollback(ctx); err != nil {
				return 0, fmt.Errorf("rollback outbox attempt: %w", err)
			}
			_, err = tx.Exec(ctx, `
				UPDATE outbox_events
				SET attempts = attempts + 1, last_error = $2,
					status = CASE WHEN attempts + 1 >= 5 THEN 'DEAD' ELSE 'PENDING' END,
					next_attempt_at = now() + power(2, LEAST(attempts + 1, 5)) * interval '1 second'
				WHERE id = $1
			`, id, deliveryErr.Error())
			if err != nil {
				return 0, fmt.Errorf("record outbox failure: %w", err)
			}
			failed++
			continue
		}
		if err = attempt.Commit(ctx); err != nil {
			return 0, fmt.Errorf("release outbox savepoint: %w", err)
		}
		_, err = tx.Exec(ctx, `
			UPDATE outbox_events
			SET status = 'PROCESSED', processed_at = now(), attempts = attempts + 1, last_error = NULL
			WHERE id = $1
		`, id)
		if err != nil {
			return 0, fmt.Errorf("complete outbox event: %w", err)
		}
		processed++
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit outbox batch: %w", err)
	}
	if failed > 0 {
		return processed, fmt.Errorf("%d outbox events failed; retry state was saved", failed)
	}
	return processed, nil
}
