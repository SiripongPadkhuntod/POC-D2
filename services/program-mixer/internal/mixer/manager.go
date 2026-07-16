package mixer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"time"
)

type Process interface {
	Start() error
	Wait() error
	SignalInterrupt() error
	Kill() error
}

type ProcessFactory func(context.Context, string, []string, io.Writer) Process

type ProgramStatus struct {
	StudioID                  string        `json:"studioId"`
	ProgramStreamID           string        `json:"programStreamId"`
	VideoSourceID             string        `json:"videoSourceId"`
	PreloadSourceIDs          []string      `json:"preloadSourceIds,omitempty"`
	AudioSources              []AudioSource `json:"audioSources"`
	State                     string        `json:"state"`
	StartedAt                 time.Time     `json:"startedAt"`
	LastError                 string        `json:"lastError,omitempty"`
	ControlState              string        `json:"controlState"`
	ControlLeaseExpiresAt     time.Time     `json:"controlLeaseExpiresAt,omitempty"`
	PlayTokenRequired         bool          `json:"playTokenRequired,omitempty"`
	PublishTokenConfigured    bool          `json:"publishTokenConfigured,omitempty"`
	AudioMixerTargetLatencyMS int64         `json:"audioMixerTargetLatencyMs"`
}

type session struct {
	spec                    ProgramSpec
	process                 Process
	startedAt               time.Time
	secret                  string
	ready                   bool
	lastError               string
	controllerID            string
	controlLeaseExpiresAt   time.Time
	audioMixerTargetLatency time.Duration
}

var (
	ErrControllerRequired = errors.New("controller id is required")
	ErrControlConflict    = errors.New("studio is controlled by another operator")
	ErrProgramNotFound    = errors.New("program is not running")
)

type ReconcileOptions struct {
	ControllerID         string
	ForceTakeover        bool
	PreservePlayToken    bool
	PreservePublishToken bool
}

type Manager struct {
	mu      sync.Mutex
	config  Config
	logger  *slog.Logger
	factory ProcessFactory
	items   map[string]*session
}

func NewManager(config Config, logger *slog.Logger) *Manager {
	if config.ControlLeaseTTL <= 0 {
		config.ControlLeaseTTL = 20 * time.Second
	}
	if config.WorkerBin == "" {
		config.WorkerBin = "program-mixer"
	}
	if config.AudioMixerTargetLatency < 40*time.Millisecond || config.AudioMixerTargetLatency > 60*time.Millisecond {
		config.AudioMixerTargetLatency = 60 * time.Millisecond
	}
	return &Manager{config: config, logger: logger, factory: commandFactory, items: map[string]*session{}}
}

func (m *Manager) Reconcile(ctx context.Context, spec ProgramSpec) (ProgramStatus, error) {
	return m.ReconcileControlled(ctx, spec, ReconcileOptions{ControllerID: "internal", ForceTakeover: true})
}

func (m *Manager) ReconcileControlled(ctx context.Context, spec ProgramSpec, options ReconcileOptions) (ProgramStatus, error) {
	if err := spec.Normalize(); err != nil {
		return ProgramStatus{}, err
	}
	controllerID := strings.TrimSpace(options.ControllerID)
	if !validControllerID(controllerID) {
		return ProgramStatus{}, ErrControllerRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	current := m.items[spec.StudioID]
	if current != nil {
		if err := m.claimControlLocked(current, controllerID, options.ForceTakeover, now); err != nil {
			return statusOf(current, controllerID, now), err
		}
		if options.PreservePlayToken {
			spec.PlayToken = current.spec.PlayToken
		}
		if options.PreservePublishToken {
			spec.PublishToken = current.spec.PublishToken
		}
	}
	if current != nil && reflect.DeepEqual(current.spec, spec) {
		return statusOf(current, controllerID, now), nil
	}
	if current != nil {
		if current.spec.ProgramStreamID == spec.ProgramStreamID &&
			current.spec.PlayToken == spec.PlayToken && current.spec.PublishToken == spec.PublishToken {
			current.spec = spec
			m.logger.Info("realtime program updated", "studioId", spec.StudioID, "videoSourceId", spec.VideoSourceID, "audioSources", len(spec.AudioSources))
			return statusOf(current, controllerID, now), nil
		}
		m.stopLocked(spec.StudioID, current)
	}

	secret, err := randomSecret()
	if err != nil {
		return ProgramStatus{}, fmt.Errorf("create native mixer session: %w", err)
	}
	args := BuildNativeWorkerArgs(m.config, spec.StudioID, secret)
	logWriter := &sessionLog{logger: m.logger, studioID: spec.StudioID}
	process := m.factory(context.Background(), m.config.WorkerBin, args, logWriter)
	if err := process.Start(); err != nil {
		return ProgramStatus{}, fmt.Errorf("start native WebRTC mixer: %w", err)
	}
	current = &session{
		spec: spec, process: process, startedAt: now, secret: secret,
		controllerID: controllerID, controlLeaseExpiresAt: now.Add(m.config.ControlLeaseTTL),
		audioMixerTargetLatency: m.config.AudioMixerTargetLatency,
	}
	m.items[spec.StudioID] = current
	m.logger.Info("native WebRTC mixer started", "studioId", spec.StudioID, "programStreamId", spec.ProgramStreamID, "videoSourceId", spec.VideoSourceID, "audioSources", len(spec.AudioSources), "audioLatencyTarget", m.config.AudioMixerTargetLatency)
	go m.wait(spec.StudioID, current)
	return statusOf(current, controllerID, now), nil
}

func validControllerID(value string) bool {
	return value != "" && len(value) <= 128 && safeID.MatchString(value)
}

func (m *Manager) claimControlLocked(current *session, controllerID string, force bool, now time.Time) error {
	if current.controllerID == controllerID || force || !current.controlLeaseExpiresAt.After(now) {
		current.controllerID = controllerID
		current.controlLeaseExpiresAt = now.Add(m.config.ControlLeaseTTL)
		return nil
	}
	return ErrControlConflict
}

func (m *Manager) AcquireControl(studioID, controllerID string, force bool) (ProgramStatus, error) {
	studioID = strings.TrimSpace(studioID)
	controllerID = strings.TrimSpace(controllerID)
	if !safeID.MatchString(studioID) || !validControllerID(controllerID) {
		return ProgramStatus{}, ErrControllerRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.items[studioID]
	if current == nil {
		return ProgramStatus{StudioID: studioID, State: "stopped", ControlState: "available"}, ErrProgramNotFound
	}
	now := time.Now().UTC()
	if err := m.claimControlLocked(current, controllerID, force, now); err != nil {
		return statusOf(current, controllerID, now), err
	}
	m.logger.Info("program control acquired", "studioId", studioID, "force", force)
	return statusOf(current, controllerID, now), nil
}

func (m *Manager) InternalConfig(studioID, secret string) (ProgramSpec, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.items[studioID]
	if current == nil || current.secret != secret {
		return ProgramSpec{}, false
	}
	return current.spec, true
}

func (m *Manager) MarkReady(studioID, secret string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.items[studioID]
	if current == nil || current.secret != secret {
		return false
	}
	current.ready = true
	current.lastError = ""
	m.logger.Info("realtime WebRTC program is live", "studioId", studioID, "programStreamId", current.spec.ProgramStreamID)
	return true
}

func (m *Manager) MarkError(studioID, secret, message string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.items[studioID]
	if current == nil || current.secret != secret {
		return false
	}
	current.lastError = message
	m.logger.Error("native WebRTC mixer error", "studioId", studioID, "error", message)
	return true
}

func (m *Manager) Status(studioID string) (ProgramStatus, bool) {
	return m.StatusFor(studioID, "")
}

func (m *Manager) StatusFor(studioID, controllerID string) (ProgramStatus, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.items[studioID]
	if current == nil {
		return ProgramStatus{StudioID: studioID, State: "stopped", ControlState: "available"}, false
	}
	return statusOf(current, strings.TrimSpace(controllerID), time.Now().UTC()), true
}

func (m *Manager) Stop(studioID string) bool {
	stopped, _ := m.StopControlled(studioID, "internal")
	return stopped
}

func (m *Manager) StopControlled(studioID, controllerID string) (bool, error) {
	controllerID = strings.TrimSpace(controllerID)
	if !validControllerID(controllerID) {
		return false, ErrControllerRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.items[studioID]
	if current == nil {
		return false, nil
	}
	now := time.Now().UTC()
	if controllerID != "internal" {
		if err := m.claimControlLocked(current, controllerID, false, now); err != nil {
			return false, err
		}
	}
	m.stopLocked(studioID, current)
	return true, nil
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for studioID, current := range m.items {
		m.stopLocked(studioID, current)
	}
}

func (m *Manager) stopLocked(studioID string, current *session) {
	delete(m.items, studioID)
	if err := current.process.SignalInterrupt(); err != nil {
		_ = current.process.Kill()
	}
	m.logger.Info("program pipeline stopped", "studioId", studioID)
}

func (m *Manager) wait(studioID string, current *session) {
	err := current.process.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.items[studioID] != current {
		return
	}
	delete(m.items, studioID)
	if err != nil {
		current.lastError = err.Error()
		m.logger.Error("program pipeline exited", "studioId", studioID, "error", err)
	} else {
		m.logger.Info("program pipeline exited", "studioId", studioID)
	}
}

func statusOf(current *session, controllerID string, now time.Time) ProgramStatus {
	state := "starting"
	if current.ready {
		state = "running"
	}
	controlState := "view-only"
	if !current.controlLeaseExpiresAt.After(now) {
		controlState = "available"
	} else if controllerID != "" && controllerID == current.controllerID {
		controlState = "owned"
	}
	return ProgramStatus{
		StudioID: current.spec.StudioID, ProgramStreamID: current.spec.ProgramStreamID,
		VideoSourceID: current.spec.VideoSourceID, PreloadSourceIDs: current.spec.PreloadSourceIDs,
		AudioSources: current.spec.AudioSources, State: state, StartedAt: current.startedAt,
		LastError: current.lastError, ControlState: controlState,
		ControlLeaseExpiresAt: current.controlLeaseExpiresAt,
		PlayTokenRequired:     current.spec.PlayToken != "", PublishTokenConfigured: current.spec.PublishToken != "",
		AudioMixerTargetLatencyMS: current.audioMixerTargetLatency.Milliseconds(),
	}
}

func randomSecret() (string, error) {
	data := make([]byte, 18)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}

type commandProcess struct{ command *exec.Cmd }

func commandFactory(ctx context.Context, binary string, args []string, stderr io.Writer) Process {
	command := exec.CommandContext(ctx, binary, args...)
	command.Stdout = stderr
	command.Stderr = stderr
	return &commandProcess{command: command}
}

func (p *commandProcess) Start() error { return p.command.Start() }
func (p *commandProcess) Wait() error  { return p.command.Wait() }
func (p *commandProcess) SignalInterrupt() error {
	if p.command.Process == nil {
		return errors.New("process not started")
	}
	return p.command.Process.Signal(execInterrupt())
}
func (p *commandProcess) Kill() error {
	if p.command.Process == nil {
		return errors.New("process not started")
	}
	return p.command.Process.Kill()
}

type sessionLog struct {
	logger   *slog.Logger
	studioID string
}

func (w *sessionLog) Write(data []byte) (int, error) {
	if message := string(data); message != "" {
		w.logger.Warn("native-worker", "studioId", w.studioID, "message", message)
	}
	return len(data), nil
}
