package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"poc-d2/program-mixer/internal/mixer"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		runWorker(os.Args[2:])
		return
	}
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

func runWorker(args []string) {
	flags := flag.NewFlagSet("worker", flag.ExitOnError)
	studioID := flags.String("studio-id", "", "studio identifier")
	sessionKey := flags.String("session-key", "", "internal session key")
	internalBaseURL := flags.String("internal-base-url", "", "program mixer internal API")
	websocketURL := flags.String("websocket-url", "", "Ant Media WebSocket endpoint")
	audioLatencyMS := flags.Int("audio-latency-ms", 60, "audio mixer target latency in milliseconds")
	_ = flags.Parse(args)
	if *studioID == "" || *sessionKey == "" || *internalBaseURL == "" || *websocketURL == "" {
		fmt.Fprintln(os.Stderr, "native worker requires studio-id, session-key, internal-base-url and websocket-url")
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	if err := mixer.RunNativeWorker(ctx, *studioID, *sessionKey, *internalBaseURL, *websocketURL, time.Duration(*audioLatencyMS)*time.Millisecond); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
