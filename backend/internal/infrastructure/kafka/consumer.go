package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Bainandhika/acis/backend/internal/domain/notificationcenter"
	"github.com/Bainandhika/acis/backend/internal/events"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/metrics"
	"github.com/redis/go-redis/v9"
	kafkago "github.com/segmentio/kafka-go"
)

const (
	dedupTTL        = 24 * time.Hour
	maxEventRetries = 3
)

type DLQPublisher interface {
	PublishRaw(ctx context.Context, key []byte, value []byte) error
}

type Consumer struct {
	reader       *kafkago.Reader
	store        notificationcenter.Store
	redis        redis.Cmdable
	dlq          DLQPublisher
	retryBackoff time.Duration
}

func NewConsumer(brokers []string, groupID string, store notificationcenter.Store, redisClient redis.Cmdable, dlq DLQPublisher) *Consumer {
	if groupID == "" {
		groupID = "acis-event-worker"
	}
	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:        brokers,
		GroupID:        groupID,
		Topic:          events.TopicEvents,
		MinBytes:       1,
		MaxBytes:       10e6,
		MaxWait:        500 * time.Millisecond,
		CommitInterval: 0, // Explicit manual commit after store/DLQ handling
	})
	return &Consumer{
		reader:       reader,
		store:        store,
		redis:        redisClient,
		dlq:          dlq,
		retryBackoff: 150 * time.Millisecond,
	}
}

// NewTestConsumer creates a Consumer without a live Kafka reader for deterministic unit tests.
func NewTestConsumer(store notificationcenter.Store, redisClient redis.Cmdable, dlq DLQPublisher) *Consumer {
	return &Consumer{
		store:        store,
		redis:        redisClient,
		dlq:          dlq,
		retryBackoff: 5 * time.Millisecond,
	}
}

func (c *Consumer) Run(ctx context.Context) error {
	slog.Info("Kafka consumer started", slog.String("topic", events.TopicEvents))
	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				return nil
			}
			slog.Warn("Kafka fetch error", slog.Any("error", err))
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(1 * time.Second):
				continue
			}
		}

		c.ProcessMessage(ctx, msg)

		if err := c.reader.CommitMessages(ctx, msg); err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("Failed to commit Kafka message offset", slog.Any("error", err))
		}
	}
}

// ProcessMessage handles distributed deduplication, persistence with bounded retries,
// and DLQ routing for malformed or permanently failing poison-pill events.
func (c *Consumer) ProcessMessage(ctx context.Context, msg kafkago.Message) {
	var ev events.DomainEvent
	if err := json.Unmarshal(msg.Value, &ev); err != nil {
		slog.Error("Poison pill: invalid DomainEvent JSON, routing to DLQ", slog.Any("error", err))
		metrics.KafkaDLQTotal.WithLabelValues("invalid_json").Inc()
		c.sendToDLQ(ctx, msg.Key, "", msg.Value, fmt.Sprintf("invalid JSON: %v", err), 0)
		return
	}

	if ev.EventID == "" || ev.FamilyID == "" || ev.EventType == "" {
		metrics.KafkaDLQTotal.WithLabelValues("missing_required_fields").Inc()
		c.sendToDLQ(ctx, msg.Key, ev.EventID, msg.Value, "missing required event_id, family_id, or event_type", 0)
		return
	}

	if c.isDuplicate(ctx, ev.EventID) {
		metrics.KafkaDedupSkippedTotal.Inc()
		slog.Debug("Skipped duplicate Kafka event via Redis SETNX", slog.String("event_id", ev.EventID))
		return
	}

	notif, err := buildNotification(ev)
	if err != nil {
		metrics.KafkaDLQTotal.WithLabelValues("invalid_payload").Inc()
		c.sendToDLQ(ctx, msg.Key, ev.EventID, msg.Value, err.Error(), 0)
		return
	}

	var lastErr error
	for attempt := 1; attempt <= maxEventRetries; attempt++ {
		if _, err := c.store.SaveFromEvent(ctx, notif); err != nil {
			lastErr = err
			slog.Warn("Failed to persist Kafka notification, retrying",
				slog.String("event_id", ev.EventID),
				slog.Int("attempt", attempt),
				slog.Any("error", err),
			)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(attempt) * c.retryBackoff):
			}
			continue
		}
		metrics.KafkaConsumedTotal.WithLabelValues(ev.EventType, "ok").Inc()
		return
	}

	metrics.KafkaConsumedTotal.WithLabelValues(ev.EventType, "failed").Inc()
	metrics.KafkaDLQTotal.WithLabelValues("persistence_exhausted").Inc()
	c.sendToDLQ(ctx, msg.Key, ev.EventID, msg.Value, lastErr.Error(), maxEventRetries)
}

func (c *Consumer) isDuplicate(ctx context.Context, eventID string) bool {
	if c.redis == nil {
		return false
	}
	rCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()

	key := fmt.Sprintf("notif:dedup:%s", eventID)
	acquired, err := c.redis.SetNX(rCtx, key, "1", dedupTTL).Result()
	if err != nil {
		// Fail-open: Postgres UNIQUE(event_id) provides secondary idempotency
		slog.Warn("Redis SETNX dedup check failed (falling back to DB constraint)", slog.Any("error", err))
		return false
	}
	return !acquired
}

func (c *Consumer) sendToDLQ(ctx context.Context, key []byte, eventID string, raw []byte, reason string, retries int) {
	if c.dlq == nil {
		return
	}
	env := events.DLQEnvelope{
		EventID:       eventID,
		RawPayload:    string(raw),
		FailureReason: reason,
		RetryCount:    retries,
		FailedAt:      time.Now().UTC(),
	}
	b, err := json.Marshal(env)
	if err != nil {
		return
	}
	if err := c.dlq.PublishRaw(ctx, key, b); err != nil {
		slog.Error("Failed to publish poison-pill event to DLQ", slog.Any("error", err), slog.String("event_id", eventID))
	}
}

func buildNotification(ev events.DomainEvent) (notificationcenter.Notification, error) {
	var actorPtr *string
	if ev.ActorID != "" {
		actor := ev.ActorID
		actorPtr = &actor
	}

	n := notificationcenter.Notification{
		EventID:   ev.EventID,
		FamilyID:  ev.FamilyID,
		ActorID:   actorPtr,
		EventType: ev.EventType,
		CreatedAt: ev.OccurredAt,
	}

	switch ev.EventType {
	case events.EventWalletLowBalance:
		var p events.LowBalancePayload
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return n, fmt.Errorf("invalid low_balance payload: %w", err)
		}
		n.Title = "Peringatan Saldo Dompet Rendah"
		n.Message = fmt.Sprintf("Saldo dompet %s turun ke Rp %.0f (batas minimum Rp %.0f).", p.WalletName, p.CurrentBalance, p.MinimumLimit)

	case events.EventProposalCreated:
		var p events.ProposalEventPayload
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return n, fmt.Errorf("invalid proposal_created payload: %w", err)
		}
		n.Title = "Proposal Pengeluaran Baru"
		n.Message = fmt.Sprintf("Proposal \"%s\" sebesar Rp %.0f menunggu persetujuan admin.", p.Title, p.Amount)

	case events.EventProposalApproved:
		var p events.ProposalEventPayload
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return n, fmt.Errorf("invalid proposal_approved payload: %w", err)
		}
		n.Title = "Proposal Disetujui"
		n.Message = fmt.Sprintf("Proposal \"%s\" sebesar Rp %.0f telah disetujui dan dicatat.", p.Title, p.Amount)

	case events.EventProposalRejected:
		var p events.ProposalEventPayload
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return n, fmt.Errorf("invalid proposal_rejected payload: %w", err)
		}
		n.Title = "Proposal Ditolak"
		n.Message = fmt.Sprintf("Proposal \"%s\" sebesar Rp %.0f ditolak oleh admin.", p.Title, p.Amount)

	default:
		return n, fmt.Errorf("unsupported event_type: %s", ev.EventType)
	}

	return n, nil
}

func (c *Consumer) Close() error {
	if c == nil || c.reader == nil {
		return nil
	}
	return c.reader.Close()
}
