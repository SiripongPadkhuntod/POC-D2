package mixer

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

type AudioSource struct {
	SourceID string  `json:"sourceId"`
	Volume   float64 `json:"volume"`
}

type ProgramSpec struct {
	StudioID         string        `json:"studioId"`
	ProgramStreamID  string        `json:"programStreamId"`
	VideoSourceID    string        `json:"videoSourceId"`
	PreloadSourceIDs []string      `json:"preloadSourceIds,omitempty"`
	AudioSources     []AudioSource `json:"audioSources"`
	PlayToken        string        `json:"-"`
	PublishToken     string        `json:"-"`
}

func (s *ProgramSpec) Normalize() error {
	s.StudioID = strings.TrimSpace(s.StudioID)
	s.ProgramStreamID = strings.TrimSpace(s.ProgramStreamID)
	s.VideoSourceID = strings.TrimSpace(s.VideoSourceID)
	s.PlayToken = strings.TrimSpace(s.PlayToken)
	s.PublishToken = strings.TrimSpace(s.PublishToken)
	if !safeID.MatchString(s.StudioID) || !safeID.MatchString(s.ProgramStreamID) || !safeID.MatchString(s.VideoSourceID) {
		return errors.New("studioId, programStreamId and videoSourceId must contain only letters, numbers, _ or -")
	}
	if len(s.PlayToken) > 2048 || len(s.PublishToken) > 2048 {
		return errors.New("token is too long")
	}
	seen := map[string]bool{}
	preloaded := make([]string, 0, len(s.PreloadSourceIDs)+1)
	for _, sourceID := range append([]string{s.VideoSourceID}, s.PreloadSourceIDs...) {
		sourceID = strings.TrimSpace(sourceID)
		if !safeID.MatchString(sourceID) {
			return fmt.Errorf("invalid preload source id %q", sourceID)
		}
		if !seen[sourceID] {
			seen[sourceID] = true
			preloaded = append(preloaded, sourceID)
		}
	}
	s.PreloadSourceIDs = preloaded
	seen = map[string]bool{}
	for index := range s.AudioSources {
		audio := &s.AudioSources[index]
		audio.SourceID = strings.TrimSpace(audio.SourceID)
		if !safeID.MatchString(audio.SourceID) {
			return fmt.Errorf("invalid audio source id %q", audio.SourceID)
		}
		if seen[audio.SourceID] {
			return fmt.Errorf("duplicate audio source id %q", audio.SourceID)
		}
		if audio.Volume < 0 || audio.Volume > 1.5 {
			return fmt.Errorf("audio volume for %q must be between 0 and 1.5", audio.SourceID)
		}
		seen[audio.SourceID] = true
	}
	return nil
}
