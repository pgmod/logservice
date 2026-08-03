package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/pgmod/envconfig"
)

type Config struct {
	HTTPAddr      string  `env:"HTTP_ADDR" default:":8080"`
	RedisAddr     string  `env:"REDIS_ADDR" default:"redis:6379"`
	RedisPassword string  `env:"REDIS_PASSWORD" default:""`
	RedisDB       int64   `env:"REDIS_DB" default:"0"`
	TGBotToken    string  `env:"TG_BOT_TOKEN"`
	TGChatIDs     []int64 `env:"TG_CHAT_ID"`
}

func ReadConfig() (*Config, error) {
	if err := envconfig.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load env: %w", err)
	}

	var cfg Config
	if err := envconfig.LoadStruct(&cfg); err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	if cfg.TGBotToken == "" {
		return nil, fmt.Errorf("TG_BOT_TOKEN is required")
	}

	ids := make([]int64, 0, len(cfg.TGChatIDs))
	for _, id := range cfg.TGChatIDs {
		if id != 0 {
			ids = append(ids, id)
		}
	}
	cfg.TGChatIDs = ids
	if len(cfg.TGChatIDs) == 0 {
		return nil, fmt.Errorf("TG_CHAT_ID is required")
	}

	return &cfg, nil
}
