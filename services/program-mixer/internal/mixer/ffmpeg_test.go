package mixer

import (
	"strings"
	"testing"
)

func TestBuildFFmpegArgsMixesSelectedAudio(t *testing.T) {
	spec := ProgramSpec{
		StudioID: "sell-01", ProgramStreamID: "program-sell-01", VideoSourceID: "camera-a",
		AudioSources: []AudioSource{{SourceID: "mic-a", Volume: 0.75}, {SourceID: "camera-a", Volume: 1.2}},
	}
	args := strings.Join(BuildFFmpegArgs(spec, "http://antmedia:5080/live/streams", "rtmp://antmedia/live"), " ")
	for _, expected := range []string{"http://antmedia:5080/live/streams/camera-a.m3u8", "http://antmedia:5080/live/streams/mic-a.m3u8", "-re -reconnect 1", "-live_start_index -1", "volume=0.750", "volume=1.200", "amix=inputs=2", "rtmp://antmedia/live/program-sell-01"} {
		if !strings.Contains(args, expected) {
			t.Fatalf("expected args to contain %q: %s", expected, args)
		}
	}
}

func TestBuildFFmpegArgsAddsSilenceWhenNoAudioSelected(t *testing.T) {
	spec := ProgramSpec{StudioID: "default", ProgramStreamID: "program", VideoSourceID: "camera"}
	args := strings.Join(BuildFFmpegArgs(spec, "http://in/live", "rtmp://out/live"), " ")
	if !strings.Contains(args, "anullsrc=channel_layout=stereo:sample_rate=48000") {
		t.Fatalf("expected silent audio input: %s", args)
	}
}

func TestNormalizeRejectsUnsafeIDs(t *testing.T) {
	spec := ProgramSpec{StudioID: "default", ProgramStreamID: "program;rm", VideoSourceID: "camera"}
	if err := spec.Normalize(); err == nil {
		t.Fatal("expected unsafe stream id to be rejected")
	}
}
