package application

import (
	"context"
	"sync"

	"poc-d2/source-registry/internal/domain"
)

type StreamStatsProvider interface {
	Stats(context.Context) domain.StreamServer
}

type StreamStatsService struct {
	providers []StreamStatsProvider
}

func NewStreamStatsService(providers ...StreamStatsProvider) *StreamStatsService {
	return &StreamStatsService{providers: providers}
}

func (s *StreamStatsService) Snapshot(ctx context.Context) domain.StreamStats {
	servers := make([]domain.StreamServer, len(s.providers))
	var wait sync.WaitGroup
	for index, provider := range s.providers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			servers[index] = provider.Stats(ctx)
		}()
	}
	wait.Wait()

	result := domain.StreamStats{Servers: servers}
	for _, server := range servers {
		result.TotalStreams += server.Stream
		result.TotalViewerCount += server.ViewerCount
	}
	return result
}
