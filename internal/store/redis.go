package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/redis/go-redis/v9"
)

const (
	maxMessages    = 300
	keyBranches    = "logservice:branches"
	keyInitialized = "logservice:initialized"
	keyMsgPrefix   = "logservice:branch:"
	keyMsgSuffix   = ":messages"
)

type Message struct {
	ID       string   `json:"id"`
	Time     int64    `json:"time"`
	Topic    string   `json:"topic"`
	Message  string   `json:"message"`
	Title    string   `json:"title,omitempty"`
	Click    string   `json:"click,omitempty"`
	Attach   string   `json:"attach,omitempty"`
	Priority int64    `json:"priority"`
	Tags     []string `json:"tags,omitempty"`
	Markdown bool     `json:"markdown,omitempty"`
}

type Store struct {
	rdb *redis.Client
}

func New(addr, password string, db int64) *Store {
	return &Store{
		rdb: redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
			DB:       int(db),
		}),
	}
}

func (s *Store) Ping(ctx context.Context) error {
	if err := s.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis ping: %w", err)
	}
	return nil
}

func (s *Store) Close() error {
	return s.rdb.Close()
}

func messagesKey(topic string) string {
	return keyMsgPrefix + topic + keyMsgSuffix
}

func (s *Store) Save(ctx context.Context, msg Message) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}

	key := messagesKey(msg.Topic)
	pipe := s.rdb.TxPipeline()
	pipe.SAdd(ctx, keyBranches, msg.Topic)
	pipe.LPush(ctx, key, payload)
	pipe.LTrim(ctx, key, 0, maxMessages-1)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("save message: %w", err)
	}
	return nil
}

func (s *Store) Init(ctx context.Context, topic string) error {
	pipe := s.rdb.TxPipeline()
	pipe.SAdd(ctx, keyInitialized, topic)
	pipe.SAdd(ctx, keyBranches, topic)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("init topic: %w", err)
	}
	return nil
}

func (s *Store) IsInitialized(ctx context.Context, topic string) (bool, error) {
	ok, err := s.rdb.SIsMember(ctx, keyInitialized, topic).Result()
	if err != nil {
		return false, fmt.Errorf("is topic initialized: %w", err)
	}
	return ok, nil
}

func (s *Store) List(ctx context.Context, topic string) ([]Message, error) {
	raw, err := s.rdb.LRange(ctx, messagesKey(topic), 0, -1).Result()
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}

	msgs := make([]Message, 0, len(raw))
	for _, item := range raw {
		var msg Message
		if err := json.Unmarshal([]byte(item), &msg); err != nil {
			return nil, fmt.Errorf("unmarshal message: %w", err)
		}
		msgs = append(msgs, msg)
	}
	return msgs, nil
}
