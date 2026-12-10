package notificationcenter

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/redis/go-redis/v9"
)

type Notification struct {
	ID        string    `db:"id" json:"id"`
	EventID   string    `db:"event_id" json:"event_id"`
	FamilyID  string    `db:"family_id" json:"family_id"`
	ActorID   *string   `db:"actor_id" json:"actor_id,omitempty"`
	EventType string    `db:"event_type" json:"event_type"`
	Title     string    `db:"title" json:"title"`
	Message   string    `db:"message" json:"message"`
	IsRead    bool      `db:"is_read" json:"is_read"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

// Store defines the worker-owned notification persistence & unread counter contract.
type Store interface {
	SaveFromEvent(ctx context.Context, n Notification) (inserted bool, err error)
	ListByFamily(ctx context.Context, familyID string, limit int) (items []Notification, unreadCount int64, err error)
	MarkAllRead(ctx context.Context, familyID string) (marked int64, err error)
}

type postgresStore struct {
	db    *database.AppDB
	redis redis.Cmdable
}

func NewStore(db *database.AppDB, redisClient redis.Cmdable) Store {
	return &postgresStore{
		db:    db,
		redis: redisClient,
	}
}

func unreadCounterKey(familyID string) string {
	return fmt.Sprintf("notif:unread:%s", familyID)
}

// SaveFromEvent inserts a notification idempotently (ON CONFLICT event_id DO NOTHING)
// and atomically increments the Redis unread counter only on new inserts.
func (s *postgresStore) SaveFromEvent(ctx context.Context, n Notification) (bool, error) {
	query := `
		INSERT INTO in_app_notifications (event_id, family_id, actor_id, event_type, title, message, created_at)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6, $7)
		ON CONFLICT (event_id) DO NOTHING
		RETURNING id
	`
	actor := ""
	if n.ActorID != nil {
		actor = *n.ActorID
	}
	createdAt := n.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	var insertedID string
	err := s.db.AdminDB().QueryRowContext(ctx, query,
		n.EventID, n.FamilyID, actor, n.EventType, n.Title, n.Message, createdAt,
	).Scan(&insertedID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if s.redis != nil {
		rCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		pipe := s.redis.TxPipeline()
		pipe.Incr(rCtx, unreadCounterKey(n.FamilyID))
		pipe.Expire(rCtx, unreadCounterKey(n.FamilyID), 24*time.Hour)
		if _, rErr := pipe.Exec(rCtx); rErr != nil {
			slog.Warn("Failed to increment Redis unread counter (non-fatal)", slog.Any("error", rErr))
		}
	}

	return true, nil
}

func (s *postgresStore) ListByFamily(ctx context.Context, familyID string, limit int) ([]Notification, int64, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	var items []Notification
	query := `
		SELECT id, event_id, family_id, actor_id, event_type, title, message, is_read, created_at
		FROM in_app_notifications
		WHERE family_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`
	if err := s.db.AdminDB().SelectContext(ctx, &items, query, familyID, limit); err != nil {
		return nil, 0, err
	}

	// Prefer Redis atomic unread counter; fall back to PostgreSQL COUNT on miss/outage.
	if s.redis != nil {
		rCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		val, rErr := s.redis.Get(rCtx, unreadCounterKey(familyID)).Result()
		cancel()
		if rErr == nil {
			if count, convErr := strconv.ParseInt(val, 10, 64); convErr == nil {
				return items, count, nil
			}
		}
	}

	var unread int64
	countQuery := `SELECT COUNT(*) FROM in_app_notifications WHERE family_id = $1 AND is_read = FALSE`
	if err := s.db.AdminDB().GetContext(ctx, &unread, countQuery, familyID); err != nil {
		return items, 0, nil
	}

	if s.redis != nil {
		rCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		_ = s.redis.Set(rCtx, unreadCounterKey(familyID), unread, 15*time.Minute).Err()
		cancel()
	}

	return items, unread, nil
}

func (s *postgresStore) MarkAllRead(ctx context.Context, familyID string) (int64, error) {
	query := `
		UPDATE in_app_notifications
		SET is_read = TRUE
		WHERE family_id = $1 AND is_read = FALSE
	`
	res, err := s.db.AdminDB().ExecContext(ctx, query, familyID)
	if err != nil {
		return 0, err
	}
	affected, _ := res.RowsAffected()

	if s.redis != nil {
		rCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		_ = s.redis.Del(rCtx, unreadCounterKey(familyID)).Err()
		cancel()
	}

	return affected, nil
}
