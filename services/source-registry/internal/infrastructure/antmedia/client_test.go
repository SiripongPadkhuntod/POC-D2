package antmedia_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"poc-d2/source-registry/internal/infrastructure/antmedia"
)

func TestStatsReturnsOnlyLiveBroadcastsAndCombinesViewers(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Fatalf("authorization=%q", r.Header.Get("Authorization"))
		}
		body := ""
		switch r.URL.Path {
		case "/live/rest/v2/broadcasts/list/0/50":
			body = `[
				{"streamId":"live-1","status":"broadcasting","webRTCViewerCount":4,"hlsViewerCount":2,"rtmpViewerCount":1,"dashViewerCount":3},
				{"streamId":"old-1","status":"finished","webRTCViewerCount":99}
			]`
		case "/live/rest/v2/broadcasts/live-1/stream-info":
			body = `[
				{"videoHeight":360,"videoWidth":640,"videoBitrate":500000,"audioBitrate":96000,"videoCodec":"H264"},
				{"videoHeight":720,"videoWidth":1280,"videoBitrate":1500000,"audioBitrate":128000,"videoCodec":"H264"}
			]`
		default:
			return response(http.StatusNotFound, `{}`), nil
		}
		return response(http.StatusOK, body), nil
	})}

	client := antmedia.NewClient("http://antmedia.test/live", "https://media.example.test", 200, "secret", httpClient)
	stats := client.Stats(context.Background())
	if !stats.Connect || stats.Stream != 1 || stats.ViewerCount != 10 || len(stats.Streams) != 1 {
		t.Fatalf("stats=%+v", stats)
	}
	stream := stats.Streams[0]
	if stream.StreamID != "live-1" || stream.ViewerCount != 10 {
		t.Fatalf("stream=%+v", stream)
	}
	if stream.VideoWidth == nil || *stream.VideoWidth != 1280 || stream.VideoHeight == nil || *stream.VideoHeight != 720 {
		t.Fatalf("stream info=%+v", stream)
	}
	if stream.VideoCodec == nil || *stream.VideoCodec != "H264" {
		t.Fatalf("codec=%+v", stream.VideoCodec)
	}
}

func TestStatsMarksDisconnectedServer(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return response(http.StatusServiceUnavailable, `{"error":"unavailable"}`), nil
	})}

	client := antmedia.NewClient("http://antmedia.test/live", "https://media.example.test", 200, "", httpClient)
	stats := client.Stats(context.Background())
	if stats.Connect || stats.Stream != 0 || stats.ViewerCount != 0 || stats.Streams == nil {
		t.Fatalf("stats=%+v", stats)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func response(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
