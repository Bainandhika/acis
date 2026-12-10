package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Bainandhika/acis/backend/internal/events"
	kafkago "github.com/segmentio/kafka-go"
)

// Producer publishes domain events to Apache Kafka partitioned by family_id.
type Producer struct {
	writer *kafkago.Writer
}

func NewProducer(brokers []string, topic string) *Producer {
	if topic == "" {
		topic = events.TopicEvents
	}
	return &Producer{
		writer: &kafkago.Writer{
			Addr:                   kafkago.TCP(brokers...),
			Topic:                  topic,
			Balancer:               &kafkago.Hash{}, // Deterministic partitioning by family_id key
			RequiredAcks:           kafkago.RequireOne,
			AllowAutoTopicCreation: true,
			WriteTimeout:           5 * time.Second,
			BatchTimeout:           10 * time.Millisecond,
		},
	}
}

// PublishDomainEvent serializes ev and writes it to Kafka using ev.FamilyID as partition key.
func (p *Producer) PublishDomainEvent(ctx context.Context, ev events.DomainEvent) error {
	raw, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("failed to marshal domain event: %w", err)
	}

	var headers []kafkago.Header
	if ev.TraceID != "" {
		headers = append(headers, kafkago.Header{Key: "x-transaction-id", Value: []byte(ev.TraceID)})
	}
	headers = append(headers, kafkago.Header{Key: "event-type", Value: []byte(ev.EventType)})

	msg := kafkago.Message{
		Key:     []byte(ev.FamilyID),
		Value:   raw,
		Headers: headers,
		Time:    ev.OccurredAt,
	}

	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("kafka write failed: %w", err)
	}
	return nil
}

// PublishRaw writes a raw key/value message (used by DLQ forwarding).
func (p *Producer) PublishRaw(ctx context.Context, key []byte, value []byte) error {
	return p.writer.WriteMessages(ctx, kafkago.Message{
		Key:   key,
		Value: value,
		Time:  time.Now().UTC(),
	})
}

func (p *Producer) Close() error {
	if p == nil || p.writer == nil {
		return nil
	}
	return p.writer.Close()
}
