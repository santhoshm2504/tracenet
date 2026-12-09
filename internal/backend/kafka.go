package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/santhosh/tracenet/pkg/contracts"
)

const dlqBatchTimeout = 10 * time.Millisecond

type KafkaSource struct {
	reader *kafka.Reader
}

func NewKafkaSource(brokers []string, topic, groupID string) *KafkaSource {
	return &KafkaSource{reader: kafka.NewReader(kafka.ReaderConfig{
		Brokers: brokers,
		Topic:   topic,
		GroupID: groupID,
	})}
}

func (k *KafkaSource) Fetch(ctx context.Context) (Message, error) {
	m, err := k.reader.FetchMessage(ctx)
	if err != nil {
		return Message{}, fmt.Errorf("fetch from kafka: %w", err)
	}
	return Message{Topic: m.Topic, Partition: m.Partition, Offset: m.Offset, Key: m.Key, Value: m.Value}, nil
}

func (k *KafkaSource) Commit(ctx context.Context, msg Message) error {
	err := k.reader.CommitMessages(ctx, kafka.Message{Topic: msg.Topic, Partition: msg.Partition, Offset: msg.Offset})
	if err != nil {
		return fmt.Errorf("commit to kafka: %w", err)
	}
	return nil
}

func (k *KafkaSource) Close() error {
	if err := k.reader.Close(); err != nil {
		return fmt.Errorf("close kafka reader: %w", err)
	}
	return nil
}

type KafkaDeadLetterPublisher struct {
	writer *kafka.Writer
}

func NewKafkaDeadLetterPublisher(brokers []string, topic string) *KafkaDeadLetterPublisher {
	return &KafkaDeadLetterPublisher{writer: &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: dlqBatchTimeout,
	}}
}

func (k *KafkaDeadLetterPublisher) Publish(ctx context.Context, msg contracts.DeadLetterMessage) error {
	value, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal dead letter: %w", err)
	}
	if err := k.writer.WriteMessages(ctx, kafka.Message{Key: []byte(msg.Key), Value: value}); err != nil {
		return fmt.Errorf("write dead letter to kafka: %w", err)
	}
	return nil
}

func (k *KafkaDeadLetterPublisher) Close() error {
	if err := k.writer.Close(); err != nil {
		return fmt.Errorf("close dead letter writer: %w", err)
	}
	return nil
}
