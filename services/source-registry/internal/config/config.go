package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPAddr          string
	RedisAddr         string
	AntMediaRESTURL   string
	AntMediaPublicURL string
	AntMediaCapacity  int
	AntMediaRESTToken string
}

func Load() Config {
	return Config{
		HTTPAddr:          env("HTTP_ADDR", ":8080"),
		RedisAddr:         env("REDIS_ADDR", "redis:6379"),
		AntMediaRESTURL:   env("ANT_MEDIA_REST_URL", "http://antmedia:5080/live"),
		AntMediaPublicURL: env("ANT_MEDIA_PUBLIC_URL", "http://localhost:5081"),
		AntMediaCapacity:  envInt("ANT_MEDIA_CAPACITY", 200),
		AntMediaRESTToken: strings.TrimSpace(os.Getenv("ANT_MEDIA_REST_TOKEN")),
	}
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || value < 0 {
		return fallback
	}
	return value
}
