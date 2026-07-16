package mixer

import "strconv"

func BuildNativeWorkerArgs(config Config, studioID, secret string) []string {
	return []string{
		"worker",
		"--studio-id", studioID,
		"--session-key", secret,
		"--internal-base-url", config.InternalBaseURL,
		"--websocket-url", config.AntMediaWebSocketURL,
		"--audio-latency-ms", strconv.FormatInt(config.AudioMixerTargetLatency.Milliseconds(), 10),
	}
}
