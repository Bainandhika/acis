package kafka_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Bainandhika/acis/backend/internal/domain/notificationcenter"
	"github.com/Bainandhika/acis/backend/internal/events"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/kafka"
	"github.com/redis/go-redis/v9"
	kafkago "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubDedupRedis struct {
	redis.Cmdable
	seen map[string]bool
}

func (s *stubDedupRedis) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.BoolCmd {
	cmd := redis.NewBoolCmd(ctx)
	if s.seen[key] {
		cmd.SetVal(false)
		return cmd
	}
	s.seen[key] = true
	cmd.SetVal(true)
	return cmd
}

type stubNotifStore struct {
	saved []notificationcenter.Notification
	err   error
}

func (s *stubNotifStore) SaveFromEvent(ctx context.Context, n notificationcenter.Notification) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	s.saved = append(s.saved, n)
	return true, nil
}

func (s *stubNotifStore) ListByFamily(ctx context.Context, familyID string, limit int) ([]notificationcenter.Notification, int64, error) {
	return s.saved, int64(len(s.saved)), nil
}

func (s *stubNotifStore) MarkAllRead(ctx context.Context, familyID string) (int64, error) {
	return 0, nil
}

type stubDLQ struct {
	messages [][]byte
}

func (d *stubDLQ) PublishRaw(ctx context.Context, key []byte, value []byte) error {
	d.messages = append(d.messages, value)
	return nil
}

func TestConsumer_DeduplicationAndDLQ(t *testing.T) {
	ctx := context.Background()

	t.Run("Processes valid event once and skips duplicate via Redis SETNX", func(t *testing.T) {
		store := &stubNotifStore{}
		rds := &stubDedupRedis{seen: make(map[string]bool)}
		dlq := &stubDLQ{}
		c := kafka.NewTestConsumer(store, rds, dlq)

		payload, _ := json.Marshal(events.LowBalancePayload{
			WalletID:       "w1",
			WalletName:     "Belanja",
			CurrentBalance: 200000,
			MinimumLimit:   500000,
		})
		evBytes, _ := json.Marshal(events.DomainEvent{
			EventID:    "evt-1",
			EventType:  events.EventWalletLowBalance,
			FamilyID:   "fam-1",
			OccurredAt: time.Now().UTC(),
			Payload:    payload,
		})

		msg := kafkago.Message{Key: []byte("fam-1"), Value: evBytes}
		c.ProcessMessage(ctx, msg)
		c.ProcessMessage(ctx, msg) // Redelivered after rebalance

		require.Len(t, store.saved, 1)
		assert.Equal(t, "Peringatan Saldo Dompet Rendah", store.saved[0].Title)
		assert.Empty(t, dlq.messages)
	})

	t.Run("Routes malformed JSON poison pill directly to DLQ", func(t *testing.T) {
		store := &stubNotifStore{}
		dlq := &stubDLQ{}
		c := kafka.NewTestConsumer(store, nil, dlq)

		c.ProcessMessage(ctx, kafkago.Message{Key: []byte("fam-1"), Value: []byte("{corrupt-json")})
		assert.Empty(t, store.saved)
		require.Len(t, dlq.messages, 1)

		var env events.DLQEnvelope
		require.NoError(t, json.Unmarshal(dlq.messages[0], &env))
		assert.Contains(t, env.FailureReason, "invalid JSON")
	})

	t.Run("Retries store failure then forwards to DLQ", func(t *testing.T) {
		store := &stubNotifStore{err: errors.New("db unavailable")}
		dlq := &stubDLQ{}
		c := kafka.NewTestConsumer(store, nil, dlq)

		payload, _ := json.Marshal(events.ProposalEventPayload{
			ProposalID: "p1",
			Title:      "Beli Beras",
			Amount:     150000,
		})
		evBytes, _ := json.Marshal(events.DomainEvent{
			EventID:    "evt-2",
			EventType:  events.EventProposalCreated,
			FamilyID:   "fam-1",
			OccurredAt: time.Now().UTC(),
			Payload:    payload,
		})

		c.ProcessMessage(ctx, kafkago.Message{Key: []byte("fam-1"), Value: evBytes})
		require.Len(t, dlq.messages, 1)

		var env events.DLQEnvelope
		require.NoError(t, json.Unmarshal(dlq.messages[0], &env))
		assert.Equal(t, 3, env.RetryCount)
		assert.Contains(t, env.FailureReason, "db unavailable")
	})
}
