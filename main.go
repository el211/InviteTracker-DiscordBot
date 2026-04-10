package main

import (
	"context"
	"errors"
	"log"
	"os"
)

var errEnvMissing = errors.New("DISCORD_TOKEN and APP_ID must be set")

func main() {
	logger := log.New(os.Stdout, "[invite-tracker] ", log.LstdFlags|log.LUTC|log.Lshortfile)

	cfg, err := LoadConfig("config.yml")
	if err != nil {
		logger.Fatalf("load config: %v", err)
	}

	storage, err := NewSQLiteStorage(cfg.DatabasePath)
	if err != nil {
		logger.Fatalf("open storage: %v", err)
	}
	defer storage.Close()

	if err := storage.Init(context.Background()); err != nil {
		logger.Fatalf("init storage: %v", err)
	}

	bot, err := NewBot(cfg, storage, logger)
	if err != nil {
		logger.Fatalf("create bot: %v", err)
	}

	if err := bot.Start(context.Background()); err != nil {
		logger.Fatalf("run bot: %v", err)
	}
}
