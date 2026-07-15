package antmedia

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"poc-d2/source-registry/internal/domain"
)

const (
	pageSize       = 50
	maxPages       = 20
	detailParallel = 8
)

type Client struct {
	restURL   string
	publicURL string
	capacity  int
	token     string
	http      *http.Client
}

type broadcast struct {
	StreamID          string `json:"streamId"`
	Status            string `json:"status"`
	HLSViewerCount    int    `json:"hlsViewerCount"`
	WebRTCViewerCount int    `json:"webRTCViewerCount"`
	RTMPViewerCount   int    `json:"rtmpViewerCount"`
	DASHViewerCount   int    `json:"dashViewerCount"`
}

type streamInfo struct {
	VideoHeight  int    `json:"videoHeight"`
	VideoWidth   int    `json:"videoWidth"`
	VideoBitrate int    `json:"videoBitrate"`
	AudioBitrate int    `json:"audioBitrate"`
	VideoCodec   string `json:"videoCodec"`
}

func NewClient(restURL, publicURL string, capacity int, token string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{
		restURL:   strings.TrimRight(restURL, "/"),
		publicURL: strings.TrimRight(publicURL, "/"),
		capacity:  capacity,
		token:     strings.TrimSpace(token),
		http:      httpClient,
	}
}

func (c *Client) Stats(ctx context.Context) domain.StreamServer {
	server := domain.StreamServer{
		Server:   c.publicURL,
		Capacity: c.capacity,
		Streams:  []domain.LiveStream{},
	}

	broadcasts, err := c.listBroadcasts(ctx)
	if err != nil {
		return server
	}
	server.Connect = true

	for _, item := range broadcasts {
		if item.Status != "broadcasting" {
			continue
		}
		viewers := item.HLSViewerCount + item.WebRTCViewerCount + item.RTMPViewerCount + item.DASHViewerCount
		server.Streams = append(server.Streams, domain.LiveStream{StreamID: item.StreamID, ViewerCount: viewers})
		server.ViewerCount += viewers
	}
	server.Stream = len(server.Streams)
	c.loadStreamInfo(ctx, server.Streams)
	return server
}

func (c *Client) listBroadcasts(ctx context.Context) ([]broadcast, error) {
	items := []broadcast{}
	for page := 0; page < maxPages; page++ {
		path := fmt.Sprintf("/rest/v2/broadcasts/list/%d/%d?sort_by=date&order_by=desc", page*pageSize, pageSize)
		var batch []broadcast
		if err := c.getJSON(ctx, path, &batch); err != nil {
			return nil, err
		}
		items = append(items, batch...)
		if len(batch) < pageSize {
			break
		}
	}
	return items, nil
}

func (c *Client) loadStreamInfo(ctx context.Context, streams []domain.LiveStream) {
	semaphore := make(chan struct{}, detailParallel)
	var wait sync.WaitGroup
	for index := range streams {
		wait.Add(1)
		go func() {
			defer wait.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				return
			}

			var details []streamInfo
			path := "/rest/v2/broadcasts/" + url.PathEscape(streams[index].StreamID) + "/stream-info"
			if err := c.getJSON(ctx, path, &details); err != nil || len(details) == 0 {
				return
			}
			selected := bestStreamInfo(details)
			streams[index].VideoHeight = intPointer(selected.VideoHeight)
			streams[index].VideoWidth = intPointer(selected.VideoWidth)
			streams[index].VideoBitrate = intPointer(selected.VideoBitrate)
			streams[index].AudioBitrate = intPointer(selected.AudioBitrate)
			if selected.VideoCodec != "" {
				codec := selected.VideoCodec
				streams[index].VideoCodec = &codec
			}
		}()
	}
	wait.Wait()
}

func (c *Client) getJSON(ctx context.Context, path string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.restURL+path, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("ant media returned %s", response.Status)
	}
	return json.NewDecoder(response.Body).Decode(target)
}

func bestStreamInfo(items []streamInfo) streamInfo {
	best := items[0]
	for _, item := range items[1:] {
		if item.VideoWidth*item.VideoHeight > best.VideoWidth*best.VideoHeight ||
			(item.VideoWidth*item.VideoHeight == best.VideoWidth*best.VideoHeight && item.VideoBitrate > best.VideoBitrate) {
			best = item
		}
	}
	return best
}

func intPointer(value int) *int { return &value }
