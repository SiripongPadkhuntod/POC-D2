package mixer

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type controlledTestProcess struct {
	done chan struct{}
	once sync.Once
}

func newControlledTestProcess() *controlledTestProcess {
	return &controlledTestProcess{done: make(chan struct{})}
}

func (p *controlledTestProcess) Start() error { return nil }
func (p *controlledTestProcess) Wait() error  { <-p.done; return nil }
func (p *controlledTestProcess) SignalInterrupt() error {
	p.once.Do(func() { close(p.done) })
	return nil
}
func (p *controlledTestProcess) Kill() error { return p.SignalInterrupt() }

func newControlledTestManager(ttl time.Duration) (*Manager, *[]*controlledTestProcess) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager := NewManager(Config{ControlLeaseTTL: ttl}, logger)
	processes := []*controlledTestProcess{}
	manager.factory = func(context.Context, string, []string, io.Writer) Process {
		process := newControlledTestProcess()
		processes = append(processes, process)
		return process
	}
	return manager, &processes
}

func TestControllerTakeoverGuardsUpdatesAndStopWithoutRestart(t *testing.T) {
	manager, processes := newControlledTestManager(time.Minute)
	spec := ProgramSpec{
		StudioID: "studio-a", ProgramStreamID: "program-a", VideoSourceID: "camera-a",
		AudioSources: []AudioSource{{SourceID: "mic-a", Volume: 0.8}},
		PlayToken:    "play-secret", PublishToken: "publish-secret",
	}
	if _, err := manager.ReconcileControlled(context.Background(), spec, ReconcileOptions{ControllerID: "controller-a"}); err != nil {
		t.Fatalf("start program: %v", err)
	}
	if len(*processes) != 1 {
		t.Fatalf("expected one native worker, got %d", len(*processes))
	}

	changed := spec
	changed.VideoSourceID = "camera-b"
	if _, err := manager.ReconcileControlled(context.Background(), changed, ReconcileOptions{ControllerID: "controller-b"}); err != ErrControlConflict {
		t.Fatalf("expected controller conflict, got %v", err)
	}
	if _, err := manager.AcquireControl("studio-a", "controller-b", true); err != nil {
		t.Fatalf("force takeover: %v", err)
	}
	if _, err := manager.StopControlled("studio-a", "controller-a"); err != ErrControlConflict {
		t.Fatalf("old controller should not stop program, got %v", err)
	}

	changed.PlayToken = ""
	changed.PublishToken = ""
	status, err := manager.ReconcileControlled(context.Background(), changed, ReconcileOptions{
		ControllerID: "controller-b", PreservePlayToken: true, PreservePublishToken: true,
	})
	if err != nil {
		t.Fatalf("update after takeover: %v", err)
	}
	if status.VideoSourceID != "camera-b" || status.ControlState != "owned" {
		t.Fatalf("unexpected updated status: %+v", status)
	}
	if len(*processes) != 1 {
		t.Fatalf("takeover update restarted native worker: got %d processes", len(*processes))
	}
	current := manager.items["studio-a"]
	if current.spec.PlayToken != "play-secret" || current.spec.PublishToken != "publish-secret" {
		t.Fatalf("tokens were not preserved: %+v", current.spec)
	}
	if stopped, err := manager.StopControlled("studio-a", "controller-b"); err != nil || !stopped {
		t.Fatalf("new controller should stop program: stopped=%v err=%v", stopped, err)
	}
}

func TestExpiredLeaseCanBeClaimedWithoutStoppingProgram(t *testing.T) {
	manager, processes := newControlledTestManager(10 * time.Millisecond)
	spec := ProgramSpec{StudioID: "studio-a", ProgramStreamID: "program-a", VideoSourceID: "camera-a"}
	if _, err := manager.ReconcileControlled(context.Background(), spec, ReconcileOptions{ControllerID: "controller-a"}); err != nil {
		t.Fatalf("start program: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	status, err := manager.AcquireControl("studio-a", "controller-b", false)
	if err != nil || status.ControlState != "owned" {
		t.Fatalf("claim expired lease: status=%+v err=%v", status, err)
	}
	if len(*processes) != 1 {
		t.Fatalf("claiming lease restarted native worker: got %d processes", len(*processes))
	}
	manager.Close()
}

func TestHTTPControllerLeaseAndGuardedStop(t *testing.T) {
	manager, _ := newControlledTestManager(time.Minute)
	handler := NewHTTPHandler(manager, slog.New(slog.NewTextHandler(io.Discard, nil)))

	program := map[string]any{
		"programStreamId": "program-a", "videoSourceId": "camera-a", "audioSources": []any{},
		"playToken": "play-secret", "publishToken": "publish-secret",
	}
	if response := programRequestForTest(t, handler, http.MethodPut, "/api/programs/studio-a", program, ""); response.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing controller id: got %d", response.StatusCode)
	}
	if response := programRequestForTest(t, handler, http.MethodPut, "/api/programs/studio-a", program, "controller-a"); response.StatusCode != http.StatusOK {
		t.Fatalf("start with controller: got %d", response.StatusCode)
	}

	response := programRequestForTest(t, handler, http.MethodGet, "/api/programs/studio-a", nil, "controller-b")
	var viewed ProgramStatus
	if err := json.NewDecoder(response.Body).Decode(&viewed); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	_ = response.Body.Close()
	if viewed.ControlState != "view-only" {
		t.Fatalf("second controller should be view-only: %+v", viewed)
	}
	if response := programRequestForTest(t, handler, http.MethodDelete, "/api/programs/studio-a", nil, "controller-b"); response.StatusCode != http.StatusConflict {
		t.Fatalf("non-owner stop: got %d", response.StatusCode)
	}
	if response := programRequestForTest(t, handler, http.MethodPost, "/api/programs/studio-a/control", map[string]bool{"force": true}, "controller-b"); response.StatusCode != http.StatusOK {
		t.Fatalf("force takeover: got %d", response.StatusCode)
	}
	if response := programRequestForTest(t, handler, http.MethodDelete, "/api/programs/studio-a", nil, "controller-a"); response.StatusCode != http.StatusConflict {
		t.Fatalf("old owner stop after takeover: got %d", response.StatusCode)
	}
	if response := programRequestForTest(t, handler, http.MethodDelete, "/api/programs/studio-a", nil, "controller-b"); response.StatusCode != http.StatusOK {
		t.Fatalf("new owner stop: got %d", response.StatusCode)
	}
}

func programRequestForTest(t *testing.T, handler http.Handler, method, path string, body any, controllerID string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode request: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}
	request := httptest.NewRequest(method, path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if controllerID != "" {
		request.Header.Set(controllerIDHeader, controllerID)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Result()
}
