//go:build libopus

package mixer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"gopkg.in/hraban/opus.v2"
)

const (
	audioSampleRate = 48000
	audioChannels   = 2
	audioFrame      = 20 * time.Millisecond
	audioFrameSize  = audioSampleRate / 50
)

type workerConfig struct {
	StudioID         string        `json:"studioId"`
	ProgramStreamID  string        `json:"programStreamId"`
	VideoSourceID    string        `json:"videoSourceId"`
	PreloadSourceIDs []string      `json:"preloadSourceIds"`
	AudioSources     []AudioSource `json:"audioSources"`
	PlayToken        string        `json:"playToken"`
	PublishToken     string        `json:"publishToken"`
}

type nativeWorker struct {
	ctx          context.Context
	studioID     string
	sessionKey   string
	internalBase string
	websocketURL string
	latency      time.Duration
	httpClient   *http.Client

	mu        sync.RWMutex
	config    workerConfig
	sources   map[string]*nativeSource
	publisher *nativePublisher
	mixer     *opusMixer
}

func RunNativeWorker(ctx context.Context, studioID, sessionKey, internalBaseURL, websocketURL string, latency time.Duration) error {
	if latency < 40*time.Millisecond || latency > 60*time.Millisecond {
		return fmt.Errorf("audio mixer target latency must be between 40ms and 60ms: %s", latency)
	}
	worker := &nativeWorker{
		ctx: ctx, studioID: studioID, sessionKey: sessionKey,
		internalBase: strings.TrimRight(internalBaseURL, "/"), websocketURL: websocketURL,
		latency: latency, httpClient: &http.Client{Timeout: 3 * time.Second}, sources: map[string]*nativeSource{},
	}
	return worker.run()
}

func (w *nativeWorker) run() error {
	config, err := w.fetchConfig()
	if err != nil {
		return fmt.Errorf("fetch initial mixer config: %w", err)
	}
	if err := w.applyConfig(config); err != nil {
		w.reportError(err)
		return err
	}

	poll := time.NewTicker(100 * time.Millisecond)
	defer poll.Stop()
	defer w.close()
	for {
		select {
		case <-w.ctx.Done():
			return nil
		case err := <-w.publisher.Errors():
			if err != nil {
				w.reportError(err)
				return err
			}
		case <-poll.C:
			next, fetchErr := w.fetchConfig()
			if fetchErr != nil {
				continue
			}
			if !workerConfigEqual(next, w.currentConfig()) {
				if applyErr := w.applyConfig(next); applyErr != nil {
					w.reportError(applyErr)
				}
			}
		}
	}
}

func (w *nativeWorker) applyConfig(config workerConfig) error {
	needed := make(map[string]bool)
	needed[config.VideoSourceID] = true
	for _, id := range config.PreloadSourceIDs {
		needed[id] = true
	}
	for _, audio := range config.AudioSources {
		needed[audio.SourceID] = true
	}
	for id := range needed {
		if err := w.ensureSource(id, config.PlayToken); err != nil {
			return err
		}
	}

	w.mu.RLock()
	publisher := w.publisher
	w.mu.RUnlock()

	selected := w.source(config.VideoSourceID)
	codec, err := selected.waitVideoCodec(w.ctx, 8*time.Second)
	if err != nil {
		return fmt.Errorf("video source %s: %w", config.VideoSourceID, err)
	}
	if publisher == nil {
		publisher, err = newNativePublisher(w.ctx, w.websocketURL, config.ProgramStreamID, config.PublishToken, codec, w.latency, w.reportReady)
		if err != nil {
			return fmt.Errorf("start native WebRTC publisher: %w", err)
		}
		mixer, mixerErr := newOpusMixer(w.ctx, publisher.audio, w.latency, w.audioInputs)
		if mixerErr != nil {
			publisher.Close()
			return fmt.Errorf("start native Opus mixer: %w", mixerErr)
		}
		w.mu.Lock()
		w.publisher = publisher
		w.mixer = mixer
		w.mu.Unlock()
	} else if !sameCodec(publisher.video.codec, codec) {
		return fmt.Errorf("video codec switch from %s to %s requires a new program session", publisher.video.codec.MimeType, codec.MimeType)
	}
	publisher.video.Select(config.VideoSourceID)
	selected.requestKeyframe()
	w.mu.Lock()
	w.config = config
	w.mu.Unlock()
	return nil
}

func sameCodec(a, b webrtc.RTPCodecCapability) bool {
	return strings.EqualFold(a.MimeType, b.MimeType) && a.ClockRate == b.ClockRate && a.SDPFmtpLine == b.SDPFmtpLine
}

func (w *nativeWorker) ensureSource(id, token string) error {
	w.mu.RLock()
	existing := w.sources[id]
	w.mu.RUnlock()
	if existing != nil {
		return nil
	}
	source, err := newNativeSource(w.ctx, w.websocketURL, id, token, func(sourceID string, packet *rtp.Packet) {
		w.mu.RLock()
		publisher := w.publisher
		w.mu.RUnlock()
		if publisher != nil {
			publisher.video.Write(sourceID, packet)
		}
	})
	if err != nil {
		return fmt.Errorf("play source %s: %w", id, err)
	}
	w.mu.Lock()
	if duplicate := w.sources[id]; duplicate != nil {
		w.mu.Unlock()
		source.Close()
		return nil
	}
	w.sources[id] = source
	w.mu.Unlock()
	return nil
}

func (w *nativeWorker) source(id string) *nativeSource {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.sources[id]
}

func (w *nativeWorker) audioInputs() []mixerInput {
	w.mu.RLock()
	defer w.mu.RUnlock()
	inputs := make([]mixerInput, 0, len(w.config.AudioSources))
	for _, setting := range w.config.AudioSources {
		if source := w.sources[setting.SourceID]; source != nil && source.audio != nil {
			inputs = append(inputs, mixerInput{buffer: source.audio, volume: setting.Volume})
		}
	}
	return inputs
}

func (w *nativeWorker) currentConfig() workerConfig {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.config
}

func (w *nativeWorker) fetchConfig() (workerConfig, error) {
	endpoint := fmt.Sprintf("%s/internal/programs/%s?key=%s", w.internalBase, url.PathEscape(w.studioID), url.QueryEscape(w.sessionKey))
	request, _ := http.NewRequestWithContext(w.ctx, http.MethodGet, endpoint, nil)
	response, err := w.httpClient.Do(request)
	if err != nil {
		return workerConfig{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return workerConfig{}, fmt.Errorf("config HTTP %d", response.StatusCode)
	}
	var config workerConfig
	if err := json.NewDecoder(io.LimitReader(response.Body, 128<<10)).Decode(&config); err != nil {
		return workerConfig{}, err
	}
	return config, nil
}

func (w *nativeWorker) reportReady() { w.report("ready", nil) }
func (w *nativeWorker) reportError(err error) {
	w.report("error", map[string]string{"error": err.Error()})
}
func (w *nativeWorker) report(kind string, body any) {
	endpoint := fmt.Sprintf("%s/internal/%s/%s?key=%s", w.internalBase, kind, url.PathEscape(w.studioID), url.QueryEscape(w.sessionKey))
	encoded, _ := json.Marshal(body)
	request, _ := http.NewRequestWithContext(w.ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	request.Header.Set("Content-Type", "application/json")
	response, err := w.httpClient.Do(request)
	if err == nil {
		_ = response.Body.Close()
	}
}

func (w *nativeWorker) close() {
	w.mu.Lock()
	mixer, publisher, sources := w.mixer, w.publisher, w.sources
	w.mixer, w.publisher, w.sources = nil, nil, nil
	w.mu.Unlock()
	if mixer != nil {
		mixer.Close()
	}
	if publisher != nil {
		publisher.Close()
	}
	for _, source := range sources {
		source.Close()
	}
}

func workerConfigEqual(a, b workerConfig) bool {
	aJSON, _ := json.Marshal(a)
	bJSON, _ := json.Marshal(b)
	return bytes.Equal(aJSON, bJSON)
}

type signalMessage struct {
	Command      string  `json:"command"`
	Definition   string  `json:"definition,omitempty"`
	StreamID     string  `json:"streamId"`
	Type         string  `json:"type,omitempty"`
	SDP          string  `json:"sdp,omitempty"`
	Candidate    string  `json:"candidate,omitempty"`
	Label        *uint16 `json:"label,omitempty"`
	ID           string  `json:"id,omitempty"`
	Token        string  `json:"token,omitempty"`
	Video        *bool   `json:"video,omitempty"`
	Audio        *bool   `json:"audio,omitempty"`
	SubscriberID string  `json:"subscriberId,omitempty"`
}

type signalPeer struct {
	ctx       context.Context
	streamID  string
	conn      *websocket.Conn
	pc        *webrtc.PeerConnection
	writeMu   sync.Mutex
	pendingMu sync.Mutex
	pending   []webrtc.ICECandidateInit
	errors    chan error
}

func newSignalPeer(ctx context.Context, websocketURL, streamID string, pc *webrtc.PeerConnection) (*signalPeer, error) {
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, websocketURL, nil)
	if err != nil {
		return nil, err
	}
	peer := &signalPeer{ctx: ctx, streamID: streamID, conn: conn, pc: pc, errors: make(chan error, 1)}
	pc.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate == nil {
			return
		}
		_ = peer.send(candidateSignalMessage(streamID, candidate.ToJSON()))
	})
	return peer, nil
}

func candidateSignalMessage(streamID string, init webrtc.ICECandidateInit) signalMessage {
	label := uint16(0)
	if init.SDPMLineIndex != nil {
		label = *init.SDPMLineIndex
	}
	id := strconv.Itoa(int(label))
	if init.SDPMid != nil && *init.SDPMid != "" {
		id = *init.SDPMid
	}
	return signalMessage{
		Command: "takeCandidate", StreamID: streamID, Candidate: init.Candidate,
		Label: &label, ID: id,
	}
}

func (p *signalPeer) send(message signalMessage) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	return p.conn.WriteJSON(message)
}

func (p *signalPeer) run(onMessage func(signalMessage) error) {
	go func() {
		for {
			var message signalMessage
			if err := p.conn.ReadJSON(&message); err != nil {
				p.fail(err)
				return
			}
			if message.StreamID != "" && message.StreamID != p.streamID {
				continue
			}
			if err := onMessage(message); err != nil {
				p.fail(err)
				return
			}
		}
	}()
}

func (p *signalPeer) takeCandidate(message signalMessage) error {
	label := uint16(0)
	if message.Label != nil {
		label = *message.Label
	}
	candidate := webrtc.ICECandidateInit{Candidate: message.Candidate, SDPMLineIndex: &label}
	if message.ID != "" {
		candidate.SDPMid = &message.ID
	}
	if p.pc.RemoteDescription() == nil {
		p.pendingMu.Lock()
		p.pending = append(p.pending, candidate)
		p.pendingMu.Unlock()
		return nil
	}
	return p.pc.AddICECandidate(candidate)
}

func (p *signalPeer) setRemote(description webrtc.SessionDescription) error {
	if err := p.pc.SetRemoteDescription(description); err != nil {
		return err
	}
	p.pendingMu.Lock()
	pending := p.pending
	p.pending = nil
	p.pendingMu.Unlock()
	for _, candidate := range pending {
		if err := p.pc.AddICECandidate(candidate); err != nil {
			return err
		}
	}
	return nil
}

func (p *signalPeer) fail(err error) {
	select {
	case p.errors <- err:
	default:
	}
}
func (p *signalPeer) Close() {
	_ = p.send(signalMessage{Command: "stop", StreamID: p.streamID})
	_ = p.conn.Close()
	_ = p.pc.Close()
}

type audioPacketBuffer struct {
	mu      sync.Mutex
	packets [][]byte
	limit   int
	primed  bool
}

func newAudioPacketBuffer(target time.Duration) *audioPacketBuffer {
	frames := int(math.Ceil(float64(target) / float64(audioFrame)))
	return &audioPacketBuffer{limit: frames + 2}
}
func (b *audioPacketBuffer) Push(payload []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	copyPayload := append([]byte(nil), payload...)
	b.packets = append(b.packets, copyPayload)
	if len(b.packets) > b.limit {
		b.packets = b.packets[len(b.packets)-b.limit:]
	}
}
func (b *audioPacketBuffer) Pop(target time.Duration) []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	frames := int(math.Ceil(float64(target) / float64(audioFrame)))
	if len(b.packets) > frames {
		b.packets = b.packets[len(b.packets)-frames:]
	}
	if !b.primed {
		if len(b.packets) < frames {
			return nil
		}
		b.primed = true
	}
	if len(b.packets) == 0 {
		b.primed = false
		return nil
	}
	payload := b.packets[0]
	b.packets = b.packets[1:]
	return payload
}

type nativeSource struct {
	id         string
	pc         *webrtc.PeerConnection
	signal     *signalPeer
	audio      *audioPacketBuffer
	videoReady chan struct{}
	videoOnce  sync.Once
	mu         sync.RWMutex
	videoCodec webrtc.RTPCodecCapability
	videoSSRC  webrtc.SSRC
}

func newNativeSource(ctx context.Context, websocketURL, id, token string, onVideo func(string, *rtp.Packet)) (*nativeSource, error) {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, err
	}
	source := &nativeSource{id: id, pc: pc, audio: newAudioPacketBuffer(60 * time.Millisecond), videoReady: make(chan struct{})}
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() == webrtc.RTPCodecTypeVideo {
			source.mu.Lock()
			source.videoCodec = track.Codec().RTPCodecCapability
			source.videoSSRC = track.SSRC()
			source.mu.Unlock()
			source.videoOnce.Do(func() { close(source.videoReady) })
			for {
				packet, _, readErr := track.ReadRTP()
				if readErr != nil {
					return
				}
				onVideo(id, packet)
			}
		}
		if strings.EqualFold(track.Codec().MimeType, webrtc.MimeTypeOpus) {
			for {
				packet, _, readErr := track.ReadRTP()
				if readErr != nil {
					return
				}
				source.audio.Push(packet.Payload)
			}
		}
	})
	peer, err := newSignalPeer(ctx, websocketURL, id, pc)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	source.signal = peer
	peer.run(func(message signalMessage) error {
		switch message.Command {
		case "takeConfiguration":
			if message.Type != "offer" {
				return nil
			}
			if err := peer.setRemote(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: message.SDP}); err != nil {
				return err
			}
			answer, err := pc.CreateAnswer(nil)
			if err != nil {
				return err
			}
			if err := pc.SetLocalDescription(answer); err != nil {
				return err
			}
			return peer.send(signalMessage{Command: "takeConfiguration", StreamID: id, Type: "answer", SDP: answer.SDP})
		case "takeCandidate":
			return peer.takeCandidate(message)
		case "error":
			return fmt.Errorf("Ant Media rejected play for %s: %s", id, message.Definition)
		}
		return nil
	})
	if err := peer.send(signalMessage{Command: "play", StreamID: id, Token: token}); err != nil {
		peer.Close()
		return nil, err
	}
	return source, nil
}

func (s *nativeSource) waitVideoCodec(ctx context.Context, timeout time.Duration) (webrtc.RTPCodecCapability, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return webrtc.RTPCodecCapability{}, ctx.Err()
	case err := <-s.signal.errors:
		return webrtc.RTPCodecCapability{}, err
	case <-timer.C:
		return webrtc.RTPCodecCapability{}, errors.New("timed out waiting for WebRTC video track")
	case <-s.videoReady:
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.videoCodec, nil
	}
}
func (s *nativeSource) requestKeyframe() {
	s.mu.RLock()
	ssrc := s.videoSSRC
	s.mu.RUnlock()
	if ssrc != 0 {
		_ = s.pc.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: uint32(ssrc)}})
	}
}
func (s *nativeSource) Close() { s.signal.Close() }

type videoRelay struct {
	track              *webrtc.TrackLocalStaticRTP
	codec              webrtc.RTPCodecCapability
	latency            time.Duration
	mu                 sync.Mutex
	selected           string
	active             string
	sequence           uint16
	timestamp          uint32
	lastInputTimestamp uint32
	pending            []delayedVideoPacket
}

type delayedVideoPacket struct {
	packet    *rtp.Packet
	releaseAt time.Time
}

func newVideoRelay(ctx context.Context, track *webrtc.TrackLocalStaticRTP, codec webrtc.RTPCodecCapability, latency time.Duration) *videoRelay {
	relay := &videoRelay{track: track, codec: codec, latency: latency}
	go relay.run(ctx)
	return relay
}

func (v *videoRelay) Select(sourceID string) {
	v.mu.Lock()
	if v.selected != sourceID {
		v.pending = nil
	}
	v.selected = sourceID
	v.mu.Unlock()
}
func (v *videoRelay) Write(sourceID string, packet *rtp.Packet) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if sourceID != v.selected {
		return
	}
	if v.active != sourceID {
		v.active = sourceID
		v.timestamp += 3000
		v.lastInputTimestamp = packet.Timestamp
	} else {
		delta := packet.Timestamp - v.lastInputTimestamp
		if delta <= 90000 {
			v.timestamp += delta
		}
		v.lastInputTimestamp = packet.Timestamp
	}
	clone := *packet
	clone.Header = packet.Header
	clone.Payload = append([]byte(nil), packet.Payload...)
	clone.SequenceNumber = v.sequence
	clone.Timestamp = v.timestamp
	v.sequence++
	v.pending = append(v.pending, delayedVideoPacket{packet: &clone, releaseAt: time.Now().Add(v.latency)})
}

func (v *videoRelay) run(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for {
				v.mu.Lock()
				if len(v.pending) == 0 || v.pending[0].releaseAt.After(now) {
					v.mu.Unlock()
					break
				}
				packet := v.pending[0].packet
				v.pending = v.pending[1:]
				v.mu.Unlock()
				_ = v.track.WriteRTP(packet)
			}
		}
	}
}

type nativePublisher struct {
	pc     *webrtc.PeerConnection
	signal *signalPeer
	video  *videoRelay
	audio  *webrtc.TrackLocalStaticSample
	errors chan error
}

func newNativePublisher(ctx context.Context, websocketURL, streamID, token string, videoCodec webrtc.RTPCodecCapability, latency time.Duration, onReady func()) (*nativePublisher, error) {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, err
	}
	videoTrack, err := webrtc.NewTrackLocalStaticRTP(videoCodec, "video", "native-mixer")
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	audioTrack, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeOpus, ClockRate: audioSampleRate, Channels: audioChannels,
		SDPFmtpLine: "minptime=10;useinbandfec=1;stereo=1;sprop-stereo=1",
	}, "audio", "native-mixer")
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	for _, track := range []webrtc.TrackLocal{videoTrack, audioTrack} {
		sender, addErr := pc.AddTrack(track)
		if addErr != nil {
			_ = pc.Close()
			return nil, addErr
		}
		go func() {
			buffer := make([]byte, 1500)
			for {
				if _, _, readErr := sender.Read(buffer); readErr != nil {
					return
				}
			}
		}()
	}
	peer, err := newSignalPeer(ctx, websocketURL, streamID, pc)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	publisher := &nativePublisher{
		pc: pc, signal: peer, video: newVideoRelay(ctx, videoTrack, videoCodec, latency), audio: audioTrack, errors: make(chan error, 1),
	}
	peer.run(func(message signalMessage) error {
		switch message.Command {
		case "start":
			offer, offerErr := pc.CreateOffer(nil)
			if offerErr != nil {
				return offerErr
			}
			if setErr := pc.SetLocalDescription(offer); setErr != nil {
				return setErr
			}
			return peer.send(signalMessage{Command: "takeConfiguration", StreamID: streamID, Type: "offer", SDP: offer.SDP})
		case "takeConfiguration":
			if message.Type == "answer" {
				return peer.setRemote(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: message.SDP})
			}
		case "takeCandidate":
			return peer.takeCandidate(message)
		case "notification":
			if message.Definition == "publish_started" {
				onReady()
			}
			if message.Definition == "publish_finished" {
				return errors.New("Ant Media ended native mixer publish")
			}
		case "error":
			return fmt.Errorf("Ant Media rejected publish: %s", message.Definition)
		}
		return nil
	})
	go func() {
		select {
		case <-ctx.Done():
		case signalErr := <-peer.errors:
			select {
			case publisher.errors <- signalErr:
			default:
			}
		}
	}()
	video, audio := true, true
	if err := peer.send(signalMessage{Command: "publish", StreamID: streamID, Token: token, Video: &video, Audio: &audio}); err != nil {
		peer.Close()
		return nil, err
	}
	return publisher, nil
}
func (p *nativePublisher) Errors() <-chan error { return p.errors }
func (p *nativePublisher) Close()               { p.signal.Close() }

type mixerInput struct {
	buffer *audioPacketBuffer
	volume float64
}

type opusMixer struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func newOpusMixer(parent context.Context, output *webrtc.TrackLocalStaticSample, latency time.Duration, inputs func() []mixerInput) (*opusMixer, error) {
	encoder, err := opus.NewEncoder(audioSampleRate, audioChannels, opus.AppAudio)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	mixer := &opusMixer{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(mixer.done)
		decoders := make(map[*audioPacketBuffer]*opus.Decoder)
		ticker := time.NewTicker(audioFrame)
		defer ticker.Stop()
		encoded := make([]byte, 4000)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				mixed := make([]int32, audioFrameSize*audioChannels)
				for _, input := range inputs() {
					payload := input.buffer.Pop(latency)
					if len(payload) == 0 {
						continue
					}
					decoder := decoders[input.buffer]
					if decoder == nil {
						decoder, err = opus.NewDecoder(audioSampleRate, audioChannels)
						if err != nil {
							continue
						}
						decoders[input.buffer] = decoder
					}
					pcm := make([]int16, audioFrameSize*audioChannels)
					n, decodeErr := decoder.Decode(payload, pcm)
					if decodeErr != nil {
						continue
					}
					limit := n * audioChannels
					if limit > len(mixed) {
						limit = len(mixed)
					}
					for i := 0; i < limit; i++ {
						mixed[i] += int32(float64(pcm[i]) * input.volume)
					}
				}
				pcm := make([]int16, len(mixed))
				for i, sample := range mixed {
					if sample > math.MaxInt16 {
						sample = math.MaxInt16
					}
					if sample < math.MinInt16 {
						sample = math.MinInt16
					}
					pcm[i] = int16(sample)
				}
				n, encodeErr := encoder.Encode(pcm, encoded)
				if encodeErr == nil {
					_ = output.WriteSample(media.Sample{Data: append([]byte(nil), encoded[:n]...), Duration: audioFrame})
				}
			}
		}
	}()
	return mixer, nil
}
func (m *opusMixer) Close() {
	m.cancel()
	<-m.done
}
