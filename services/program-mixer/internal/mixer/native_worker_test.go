//go:build libopus

package mixer

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

func TestCandidateSignalMessageKeepsZeroLabelRequiredByAntMedia(t *testing.T) {
	label := uint16(0)
	message := candidateSignalMessage("camera-a", webrtc.ICECandidateInit{
		Candidate:     "candidate:1 1 udp 1 127.0.0.1 5000 typ host",
		SDPMLineIndex: &label,
	})
	encoded, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	jsonText := string(encoded)
	for _, expected := range []string{`"label":0`, `"id":"0"`} {
		if !strings.Contains(jsonText, expected) {
			t.Fatalf("expected candidate JSON to contain %s: %s", expected, jsonText)
		}
	}
}

func TestAudioPacketBufferDropsBacklogToLatencyTarget(t *testing.T) {
	buffer := newAudioPacketBuffer(60 * time.Millisecond)
	for value := byte(0); value < 5; value++ {
		buffer.Push([]byte{value})
	}
	packet := buffer.Pop(40 * time.Millisecond)
	if len(packet) != 1 || packet[0] != 3 {
		t.Fatalf("expected oldest packet inside the last 40ms window, got %v", packet)
	}
}

func TestNativeWorkerRejectsLatencyOutsideTargetWindow(t *testing.T) {
	err := RunNativeWorker(context.Background(), "studio", "key", "http://internal", "ws://antmedia", 80*time.Millisecond)
	if err == nil {
		t.Fatal("expected latency outside 40-60ms to be rejected")
	}
}
