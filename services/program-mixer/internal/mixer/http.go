package mixer

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type programRequest struct {
	ProgramStreamID  string        `json:"programStreamId"`
	VideoSourceID    string        `json:"videoSourceId"`
	PreloadSourceIDs []string      `json:"preloadSourceIds"`
	AudioSources     []AudioSource `json:"audioSources"`
	PlayToken        *string       `json:"playToken"`
	PublishToken     *string       `json:"publishToken"`
}

const controllerIDHeader = "X-Studio-Controller-ID"

func NewHTTPHandler(manager *Manager, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) })
	mux.HandleFunc("GET /internal/compositor/{studioId}", func(w http.ResponseWriter, request *http.Request) {
		studioID, secret := request.PathValue("studioId"), request.URL.Query().Get("key")
		if _, found := manager.InternalConfig(studioID, secret); !found {
			http.Error(w, "compositor session not found", http.StatusNotFound)
			return
		}
		page, err := renderCompositorPage(manager.config, studioID, secret)
		if err != nil {
			http.Error(w, "render compositor page", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /internal/programs/{studioId}", func(w http.ResponseWriter, request *http.Request) {
		spec, found := manager.InternalConfig(request.PathValue("studioId"), request.URL.Query().Get("key"))
		if !found {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "compositor session not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"studioId": spec.StudioID, "programStreamId": spec.ProgramStreamID,
			"videoSourceId": spec.VideoSourceID, "preloadSourceIds": spec.PreloadSourceIDs, "audioSources": spec.AudioSources,
			"playToken": spec.PlayToken, "publishToken": spec.PublishToken,
		})
	})
	mux.HandleFunc("POST /internal/ready/{studioId}", func(w http.ResponseWriter, request *http.Request) {
		if !manager.MarkReady(request.PathValue("studioId"), request.URL.Query().Get("key")) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "compositor session not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /internal/error/{studioId}", func(w http.ResponseWriter, request *http.Request) {
		var body struct {
			Error string `json:"error"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, request.Body, 16<<10))
		if err := decoder.Decode(&body); err != nil || strings.TrimSpace(body.Error) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid error report"})
			return
		}
		if !manager.MarkError(request.PathValue("studioId"), request.URL.Query().Get("key"), strings.TrimSpace(body.Error)) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "compositor session not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /internal/event/{studioId}", func(w http.ResponseWriter, request *http.Request) {
		var body struct {
			Event  string `json:"event"`
			Detail string `json:"detail"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, request.Body, 16<<10))
		if err := decoder.Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid event report"})
			return
		}
		studioID, secret := request.PathValue("studioId"), request.URL.Query().Get("key")
		if _, found := manager.InternalConfig(studioID, secret); !found {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "compositor session not found"})
			return
		}
		logger.Info("compositor event", "studioId", studioID, "event", body.Event, "detail", body.Detail)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/programs/{studioId}/control", func(w http.ResponseWriter, request *http.Request) {
		studioID := strings.TrimSpace(request.PathValue("studioId"))
		if !safeID.MatchString(studioID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid studioId"})
			return
		}
		var body struct {
			Force bool `json:"force"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, request.Body, 4<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
			return
		}
		status, err := manager.AcquireControl(studioID, request.Header.Get(controllerIDHeader), body.Force)
		if err != nil {
			writeManagerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, status)
	})
	mux.HandleFunc("GET /api/programs/{studioId}", func(w http.ResponseWriter, request *http.Request) {
		studioID := strings.TrimSpace(request.PathValue("studioId"))
		if !safeID.MatchString(studioID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid studioId"})
			return
		}
		status, found := manager.StatusFor(studioID, request.Header.Get(controllerIDHeader))
		if !found {
			writeJSON(w, http.StatusOK, status)
			return
		}
		writeJSON(w, http.StatusOK, status)
	})
	mux.HandleFunc("PUT /api/programs/{studioId}", func(w http.ResponseWriter, request *http.Request) {
		var body programRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, request.Body, 64<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
			return
		}
		spec := ProgramSpec{
			StudioID: request.PathValue("studioId"), ProgramStreamID: body.ProgramStreamID,
			VideoSourceID: body.VideoSourceID, PreloadSourceIDs: body.PreloadSourceIDs, AudioSources: body.AudioSources,
		}
		if body.PlayToken != nil {
			spec.PlayToken = *body.PlayToken
		}
		if body.PublishToken != nil {
			spec.PublishToken = *body.PublishToken
		}
		status, err := manager.ReconcileControlled(request.Context(), spec, ReconcileOptions{
			ControllerID:         request.Header.Get(controllerIDHeader),
			PreservePlayToken:    body.PlayToken == nil,
			PreservePublishToken: body.PublishToken == nil,
		})
		if err != nil {
			writeManagerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, status)
	})
	mux.HandleFunc("DELETE /api/programs/{studioId}", func(w http.ResponseWriter, request *http.Request) {
		studioID := strings.TrimSpace(request.PathValue("studioId"))
		if !safeID.MatchString(studioID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid studioId"})
			return
		}
		if _, err := manager.StopControlled(studioID, request.Header.Get(controllerIDHeader)); err != nil {
			writeManagerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	return accessLog(mux, logger)
}

func writeManagerError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, ErrControlConflict) {
		status = http.StatusConflict
	} else if errors.Is(err, ErrProgramNotFound) {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func accessLog(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, request)
		logger.Info("request", "method", request.Method, "path", request.URL.Path, "duration", time.Since(started))
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
