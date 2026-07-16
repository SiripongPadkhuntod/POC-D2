package mixer

import (
	"os"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr                string
	WorkerBin               string
	InternalBaseURL         string
	AntMediaWebSocketURL    string
	AudioMixerTargetLatency time.Duration
	ControlLeaseTTL         time.Duration
}

func LoadConfig() Config {
	return Config{
		HTTPAddr:                env("HTTP_ADDR", ":8090"),
		WorkerBin:               env("WORKER_BIN", "program-mixer"),
		InternalBaseURL:         strings.TrimRight(env("INTERNAL_BASE_URL", "http://127.0.0.1:8090"), "/"),
		AntMediaWebSocketURL:    env("ANT_MEDIA_WEBSOCKET_URL", "ws://antmedia:5080/live/websocket"),
		AudioMixerTargetLatency: audioLatencyEnv("AUDIO_MIXER_TARGET_LATENCY", 60*time.Millisecond),
		ControlLeaseTTL:         durationEnv("CONTROL_LEASE_TTL", 20*time.Second),
	}
}

func audioLatencyEnv(key string, fallback time.Duration) time.Duration {
	value := durationEnv(key, fallback)
	if value < 40*time.Millisecond {
		return 40 * time.Millisecond
	}
	if value > 60*time.Millisecond {
		return 60 * time.Millisecond
	}
	return value
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
