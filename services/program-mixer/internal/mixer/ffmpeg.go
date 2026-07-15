package mixer

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func BuildFFmpegArgs(spec ProgramSpec, inputBase, outputBase string) []string {
	args := []string{"-hide_banner", "-loglevel", "warning", "-nostdin"}
	args = appendInput(args, sourceURL(inputBase, spec.VideoSourceID, spec.PlayToken))
	for _, audio := range spec.AudioSources {
		args = appendInput(args, sourceURL(inputBase, audio.SourceID, spec.PlayToken))
	}

	videoFilter := "[0:v]scale=1280:720:force_original_aspect_ratio=decrease," +
		"pad=1280:720:(ow-iw)/2:(oh-ih)/2,fps=30,format=yuv420p[vout]"
	filterParts := []string{videoFilter}
	if len(spec.AudioSources) == 0 {
		args = append(args, "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=48000")
		filterParts = append(filterParts, "[1:a]aresample=48000,asetpts=N/SR/TB[aout]")
	} else {
		inputs := make([]string, 0, len(spec.AudioSources))
		for index, audio := range spec.AudioSources {
			label := fmt.Sprintf("a%d", index)
			filterParts = append(filterParts, fmt.Sprintf("[%d:a]aresample=async=1:first_pts=0,volume=%s[%s]", index+1, formatVolume(audio.Volume), label))
			inputs = append(inputs, "["+label+"]")
		}
		filterParts = append(filterParts, strings.Join(inputs, "")+fmt.Sprintf("amix=inputs=%d:duration=longest:dropout_transition=2,aresample=48000[aout]", len(inputs)))
	}

	args = append(args,
		"-filter_complex", strings.Join(filterParts, ";"),
		"-map", "[vout]", "-map", "[aout]",
		"-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency",
		"-g", "60", "-keyint_min", "60", "-sc_threshold", "0",
		"-b:v", "2500k", "-maxrate", "2500k", "-bufsize", "5000k",
		"-c:a", "aac", "-b:a", "128k", "-ar", "48000", "-ac", "2",
		"-flvflags", "no_duration_filesize", "-f", "flv",
		streamURL(outputBase, spec.ProgramStreamID, spec.PublishToken),
	)
	return args
}

func appendInput(args []string, source string) []string {
	args = append(args, "-thread_queue_size", "512", "-rw_timeout", "5000000")
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		args = append(args,
			"-re",
			"-reconnect", "1",
			"-reconnect_streamed", "1",
			"-reconnect_at_eof", "1",
			"-reconnect_delay_max", "2",
			"-live_start_index", "-1",
		)
	}
	return append(args, "-i", source)
}

func formatVolume(value float64) string {
	return strconv.FormatFloat(value, 'f', 3, 64)
}

func streamURL(base, streamID, token string) string {
	result := strings.TrimRight(base, "/") + "/" + streamID
	if token == "" {
		return result
	}
	return result + "?token=" + url.QueryEscape(token)
}

func sourceURL(base, streamID, token string) string {
	return streamURL(base, streamID+".m3u8", token)
}
