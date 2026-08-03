package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pgmod/logservice/internal/config"
	"github.com/pgmod/logservice/internal/handler"
	"github.com/pgmod/logservice/internal/store"
	"github.com/pgmod/logservice/internal/telegram"
	"github.com/pgmod/logservice/web"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.ReadConfig()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	st := store.New(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer st.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := st.Ping(ctx); err != nil {
		return err
	}

	tg, err := telegram.New(cfg.TGBotToken, cfg.TGChatIDs)
	if err != nil {
		return err
	}

	srv := handler.New(st, tg, web.IndexHTML)
	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on %s", cfg.HTTPAddr)
		errCh <- httpServer.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			return fmt.Errorf("http: %w", err)
		}
	case sig := <-sigCh:
		log.Printf("signal %v, shutting down", sig)
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
	}

	return nil
}
