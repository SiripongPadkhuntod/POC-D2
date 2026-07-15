package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"poc-d2/program-mixer/internal/mixer"
)

func main() {
	config := mixer.LoadConfig()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	manager := mixer.NewManager(config, logger)
	server := &http.Server{Addr: config.HTTPAddr, Handler: mixer.NewHTTPHandler(manager, logger), ReadHeaderTimeout: 5 * time.Second}

	go func() {
		logger.Info("program mixer listening", "addr", config.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server stopped", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	manager.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}
