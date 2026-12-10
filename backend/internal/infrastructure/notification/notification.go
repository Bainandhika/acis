package notification

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/metrics"
)

type DBExecutor interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
}

// NotificationJob represents a pending or processed outbox notification job.
type NotificationJob struct {
	ID         string          `db:"id" json:"id"`
	Channel    string          `db:"channel" json:"channel"`
	Recipient  string          `db:"recipient" json:"recipient"`
	Payload    json.RawMessage `db:"payload" json:"payload"`
	Status     string          `db:"status" json:"status"`
	RetryCount int             `db:"retry_count" json:"retry_count"`
	MaxRetries int             `db:"max_retries" json:"max_retries"`
	LastError  *string         `db:"last_error" json:"last_error"`
	CreatedAt  time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt  time.Time       `db:"updated_at" json:"updated_at"`
}

type OutboxRepository interface {
	EnqueueTx(ctx context.Context, exec DBExecutor, channel, recipient string, payload interface{}) error
	FetchAndLockPending(ctx context.Context, limit int) ([]NotificationJob, error)
	MarkSent(ctx context.Context, id string) error
	MarkFailed(ctx context.Context, id string, errMsg string) error
	CleanupSentOlderThan(ctx context.Context, age time.Duration) (int64, error)
}

type outboxRepository struct {
	db *database.AppDB
}

func NewOutboxRepository(db *database.AppDB) OutboxRepository {
	return &outboxRepository{db: db}
}

func (r *outboxRepository) EnqueueTx(ctx context.Context, exec DBExecutor, channel, recipient string, payload interface{}) error {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal outbox payload: %w", err)
	}

	query := `
		INSERT INTO pending_notifications (channel, recipient, payload, status)
		VALUES ($1, $2, $3, 'pending')
	`
	if _, err := exec.ExecContext(ctx, query, channel, recipient, string(payloadBytes)); err != nil {
		return fmt.Errorf("failed to enqueue notification: %w", err)
	}

	return nil
}

func (r *outboxRepository) FetchAndLockPending(ctx context.Context, limit int) ([]NotificationJob, error) {
	query := `
		UPDATE pending_notifications
		SET status = 'processing', updated_at = NOW()
		WHERE id IN (
			SELECT id FROM pending_notifications
			WHERE status = 'pending'
			   OR (status = 'failed' AND retry_count < max_retries AND updated_at < NOW() - INTERVAL '30 seconds')
			ORDER BY created_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING id, channel, recipient, payload, status, retry_count, max_retries, last_error, created_at, updated_at
	`

	var jobs []NotificationJob
	if err := r.db.AdminDB().SelectContext(ctx, &jobs, query, limit); err != nil {
		return nil, fmt.Errorf("failed to fetch and lock pending notifications: %w", err)
	}

	return jobs, nil
}

func (r *outboxRepository) MarkSent(ctx context.Context, id string) error {
	query := `
		UPDATE pending_notifications
		SET status = 'sent', updated_at = NOW()
		WHERE id = $1
	`
	if _, err := r.db.AdminDB().ExecContext(ctx, query, id); err != nil {
		return fmt.Errorf("failed to mark notification as sent: %w", err)
	}
	return nil
}

func (r *outboxRepository) MarkFailed(ctx context.Context, id string, errMsg string) error {
	query := `
		UPDATE pending_notifications
		SET retry_count = retry_count + 1,
		    last_error = $2,
		    status = CASE WHEN retry_count + 1 >= max_retries THEN 'dead' ELSE 'failed' END,
		    updated_at = NOW()
		WHERE id = $1
	`
	if _, err := r.db.AdminDB().ExecContext(ctx, query, id, errMsg); err != nil {
		return fmt.Errorf("failed to mark notification as failed: %w", err)
	}
	return nil
}

// CleanupSentOlderThan deletes sent outbox rows older than age to keep table size bounded.
func (r *outboxRepository) CleanupSentOlderThan(ctx context.Context, age time.Duration) (int64, error) {
	seconds := int64(age.Seconds())
	if seconds <= 0 {
		seconds = int64((7 * 24 * time.Hour).Seconds())
	}
	query := `
		DELETE FROM pending_notifications
		WHERE status = 'sent'
		  AND updated_at < NOW() - ($1 * INTERVAL '1 second')
	`
	res, err := r.db.AdminDB().ExecContext(ctx, query, seconds)
	if err != nil {
		return 0, fmt.Errorf("failed to cleanup old outbox notifications: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected > 0 {
		metrics.OutboxCleanedTotal.Add(float64(affected))
	}
	return affected, nil
}
