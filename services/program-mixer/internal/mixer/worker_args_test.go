package mixer

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestBuildNativeWorkerArgsCarriesLatencyTarget(t *testing.T) {
	config := Config{
		InternalBaseURL:         "http://127.0.0.1:8090",
		AntMediaWebSocketURL:    "ws://antmedia:5080/live/websocket",
		AudioMixerTargetLatency: 50 * time.Millisecond,
	}
	args := strings.Join(BuildNativeWorkerArgs(config, "sell-01", "secret"), " ")
	for _, expected := range []string{"worker", "--studio-id sell-01", "--session-key secret", "--audio-latency-ms 50"} {
		if !strings.Contains(args, expected) {
			t.Fatalf("expected args to contain %q: %s", expected, args)
		}
	}
}

func TestAudioMixerLatencyIsClampedToTargetWindow(t *testing.T) {
	t.Setenv("AUDIO_MIXER_TARGET_LATENCY", "10ms")
	if got := LoadConfig().AudioMixerTargetLatency; got != 40*time.Millisecond {
		t.Fatalf("lower bound: got %s", got)
	}
	if err := os.Setenv("AUDIO_MIXER_TARGET_LATENCY", "90ms"); err != nil {
		t.Fatal(err)
	}
	if got := LoadConfig().AudioMixerTargetLatency; got != 60*time.Millisecond {
		t.Fatalf("upper bound: got %s", got)
	}
}

func TestNormalizeRejectsUnsafeIDs(t *testing.T) {
	spec := ProgramSpec{StudioID: "default", ProgramStreamID: "program;rm", VideoSourceID: "camera"}
	if err := spec.Normalize(); err == nil {
		t.Fatal("expected unsafe stream id to be rejected")
	}
}
