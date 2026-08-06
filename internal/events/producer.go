package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"

	"github.com/xm-companies/company-service/internal/domain"
)

const (
	EventCreated = "company.created"
	EventUpdated = "company.updated"
	EventDeleted = "company.deleted"
)

type Event struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Timestamp time.Time       `json:"timestamp"`
	Payload   json.RawMessage `json:"payload"`
}

type Producer interface {
	Publish(ctx context.Context, eventType string, company *domain.Company) error
	Close() error
}

type KafkaProducer struct {
	writer *kafka.Writer
	logger *slog.Logger
}

func NewKafkaProducer(brokers []string, topic string, logger *slog.Logger) *KafkaProducer {
	return &KafkaProducer{
		writer: &kafka.Writer{
			Addr:                   kafka.TCP(brokers...),
			Topic:                  topic,
			Balancer:               &kafka.LeastBytes{},
			RequiredAcks:           kafka.RequireOne,
			Async:                  false,
			AllowAutoTopicCreation: true,
		},
		logger: logger,
	}
}

func (p *KafkaProducer) Publish(ctx context.Context, eventType string, company *domain.Company) error {
	payload, err := json.Marshal(company)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	event := Event{
		ID:        uuid.NewString(),
		Type:      eventType,
		Timestamp: time.Now().UTC(),
		Payload:   payload,
	}

	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	msg := kafka.Message{
		Key:   []byte(company.ID.String()),
		Value: body,
		Time:  event.Timestamp,
		Headers: []kafka.Header{
			{Key: "event_type", Value: []byte(eventType)},
		},
	}

	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("write kafka message: %w", err)
	}

	p.logger.Info("event published", "type", eventType, "company_id", company.ID)
	return nil
}

func (p *KafkaProducer) Close() error {
	return p.writer.Close()
}

type NoopProducer struct{}

func (NoopProducer) Publish(context.Context, string, *domain.Company) error { return nil }
func (NoopProducer) Close() error                                           { return nil }
