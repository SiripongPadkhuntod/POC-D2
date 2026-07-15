package mixer

import (
	"os"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr               string
	BrowserBin             string
	InternalBaseURL        string
	AntMediaWebSocketURL   string
	WebRTCAdaptorScriptURL string
	ControlLeaseTTL        time.Duration
}

func LoadConfig() Config {
	return Config{
		HTTPAddr:               env("HTTP_ADDR", ":8090"),
		BrowserBin:             env("BROWSER_BIN", "chromium-browser"),
		InternalBaseURL:        strings.TrimRight(env("INTERNAL_BASE_URL", "http://127.0.0.1:8090"), "/"),
		AntMediaWebSocketURL:   env("ANT_MEDIA_WEBSOCKET_URL", "ws://antmedia:5080/live/websocket"),
		WebRTCAdaptorScriptURL: env("WEBRTC_ADAPTOR_SCRIPT_URL", "http://frontend:3000/webrtc_adaptor.js"),
		ControlLeaseTTL:        durationEnv("CONTROL_LEASE_TTL", 20*time.Second),
	}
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
