package mixer

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
)

func BuildBrowserArgs(config Config, studioID, secret string) []string {
	pageURL := fmt.Sprintf("%s/internal/compositor/%s?key=%s", config.InternalBaseURL, url.PathEscape(studioID), url.QueryEscape(secret))
	return []string{
		"--headless",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--disable-gpu",
		"--mute-audio",
		"--autoplay-policy=no-user-gesture-required",
		"--disable-background-timer-throttling",
		"--disable-backgrounding-occluded-windows",
		"--disable-renderer-backgrounding",
		"--disable-features=Translate,MediaRouter,WebRtcHideLocalIpsWithMdns",
		"--log-level=3",
		"--force-webrtc-ip-handling-policy=default_public_interface_only",
		"--user-data-dir=/tmp/poc-d2-compositor-" + studioID,
		pageURL,
	}
}

type compositorPageData struct {
	StudioID     template.JS
	Secret       template.JS
	WebSocketURL template.JS
	ScriptURL    string
}

func renderCompositorPage(config Config, studioID, secret string) ([]byte, error) {
	studioJSON, _ := json.Marshal(studioID)
	secretJSON, _ := json.Marshal(secret)
	webSocketJSON, _ := json.Marshal(config.AntMediaWebSocketURL)
	data := compositorPageData{
		StudioID: template.JS(studioJSON), Secret: template.JS(secretJSON),
		WebSocketURL: template.JS(webSocketJSON), ScriptURL: config.WebRTCAdaptorScriptURL,
	}
	var output byteBuffer
	if err := compositorPage.Execute(&output, data); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

type byteBuffer struct{ data []byte }

func (b *byteBuffer) Write(data []byte) (int, error) {
	b.data = append(b.data, data...)
	return len(data), nil
}
func (b *byteBuffer) Bytes() []byte { return b.data }

var compositorPage = template.Must(template.New("compositor").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><title>POC-D2 realtime backend compositor</title></head>
<body>
<div id="sources"></div>
<script src="{{.ScriptURL}}"></script>
<script>
(() => {
  "use strict";
  const studioID = {{.StudioID}};
  const secret = {{.Secret}};
  const websocketURL = {{.WebSocketURL}};
  const endpoint = "/internal/programs/" + encodeURIComponent(studioID) + "?key=" + encodeURIComponent(secret);
  const WebRTCAdaptor = globalThis.webrtc_adaptor && globalThis.webrtc_adaptor.WebRTCAdaptor;
  const players = new Map();
  const audioNodes = new Map();
  const audioContext = new AudioContext({ latencyHint: "interactive", sampleRate: 48000 });
  const audioDestination = audioContext.createMediaStreamDestination();
  const oscillator = audioContext.createOscillator();
  const silentGain = audioContext.createGain();
  let publisher = null;
  let programStreamID = "";
  let lastConfig = "";
  let applying = false;
  let pending = null;

  oscillator.frequency.value = 440;
  silentGain.gain.value = 0.0001;
  oscillator.connect(silentGain).connect(audioDestination);
  oscillator.start();

  function report(path, body) {
    return fetch(path + "?key=" + encodeURIComponent(secret), {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {})
    }).catch(() => undefined);
  }

  function reportEvent(event, detailValue) {
    return report("/internal/event/" + encodeURIComponent(studioID), { event, detail: detailValue || "" });
  }

  function reportAdaptorEvent(scope, info, id) {
    if (["initialized", "ice_connection_state_changed", "play_started", "publish_started", "reconnection_attempt_for_publisher", "closed"].includes(info)) {
      reportEvent(scope + "_" + info, id);
    }
  }

  function detail(value) {
    if (typeof value === "string") return value;
    if (value && typeof value.message === "string") return value.message;
    try { return JSON.stringify(value); } catch (_) { return String(value || "unknown error"); }
  }

  function tuneForRealtime(adaptor, streamID) {
    const connection = adaptor.remotePeerConnection && adaptor.remotePeerConnection[streamID];
    if (!connection || typeof connection.getReceivers !== "function") return;
    for (const receiver of connection.getReceivers()) {
      try { receiver.playoutDelayHint = 0; } catch (_) {}
      try { receiver.jitterBufferTarget = 0; } catch (_) {}
    }
  }

  function mediaStreamFrom(video) {
    return video.srcObject instanceof MediaStream ? video.srcObject : null;
  }

  function waitForTrack(record, kind, timeoutMs = 8000) {
    const started = performance.now();
    return new Promise((resolve, reject) => {
      const inspect = () => {
        const stream = mediaStreamFrom(record.video);
        const track = stream && (kind === "video" ? stream.getVideoTracks()[0] : stream.getAudioTracks()[0]);
        if (track && track.readyState === "live") { record.stream = stream; resolve(track); return; }
        if (performance.now() - started >= timeoutMs) { reject(new Error("source " + record.id + " has no live " + kind + " track")); return; }
        setTimeout(inspect, 40);
      };
      inspect();
    });
  }

  function ensureSource(id, playToken) {
    const existing = players.get(id);
    if (existing) return Promise.resolve(existing);
    const video = document.createElement("video");
    video.autoplay = true;
    video.muted = true;
    video.playsInline = true;
    video.dataset.streamId = id;
    document.getElementById("sources").appendChild(video);
    const record = { id, video, adaptor: null, stream: null };
    players.set(id, record);
    return new Promise((resolve, reject) => {
      let settled = false;
      const timeout = setTimeout(() => {
        if (settled) return;
        settled = true;
        players.delete(id);
        const state = record.adaptor && record.adaptor.webSocketAdaptor && record.adaptor.webSocketAdaptor.wsConn
          ? String(record.adaptor.webSocketAdaptor.wsConn.readyState) : "no_socket";
        reportEvent("play_timeout", id + " · websocket_state=" + state);
		try { if (record.adaptor) { record.adaptor.stop(id); record.adaptor.closeWebSocket(); } } catch (_) {}
        reject(new Error("WebRTC play timeout for source " + id));
      }, 8000);
      reportEvent("play_create", id);
      const adaptor = new WebRTCAdaptor({
        websocket_url: websocketURL,
        websocketURL: websocketURL,
        remoteVideoElement: video,
        isPlayMode: true,
        mediaConstraints: { video: false, audio: false },
        peerconnection_config: { iceServers: [] },
        callback: (info) => {
          reportAdaptorEvent("play", info, id);
          if (info === "initialized") adaptor.play(id, playToken || undefined);
          if (info === "play_started") {
            tuneForRealtime(adaptor, id);
            video.play().catch(() => undefined);
            if (!settled) { settled = true; clearTimeout(timeout); resolve(record); }
          }
          if (info === "play_finished" && !settled) { settled = true; clearTimeout(timeout); reject(new Error("source " + id + " stopped")); }
        },
        callbackError: (error, value) => {
          const message = error + (value ? " · " + detail(value) : "");
          report("/internal/error/" + encodeURIComponent(studioID), { error: "play " + id + ": " + message });
          if (!settled) { settled = true; clearTimeout(timeout); players.delete(id); reject(new Error(message)); }
        }
      });
      record.adaptor = adaptor;
      adaptor.checkWebSocketConnection();
    });
  }

  async function rebuildAudio(config) {
    for (const nodes of audioNodes.values()) {
      try { nodes.source.disconnect(); nodes.gain.disconnect(); } catch (_) {}
    }
    audioNodes.clear();
    for (const setting of config.audioSources || []) {
      const record = await ensureSource(setting.sourceId, config.playToken);
      await waitForTrack(record, "audio");
      const source = audioContext.createMediaStreamSource(record.stream);
      const gain = audioContext.createGain();
      gain.gain.value = setting.volume;
      source.connect(gain).connect(audioDestination);
      audioNodes.set(setting.sourceId, { source, gain });
    }
    if (audioContext.state === "suspended") await audioContext.resume();
  }

  function startPublisher(config, videoTrack) {
    return new Promise((resolve, reject) => {
      const audioTrack = audioDestination.stream.getAudioTracks()[0];
      const stream = new MediaStream([videoTrack, audioTrack]);
      programStreamID = config.programStreamId;
      let settled = false;
      const adaptor = new WebRTCAdaptor({
        websocket_url: websocketURL,
        websocketURL: websocketURL,
        localStream: stream,
        mediaConstraints: { video: false, audio: false },
        peerconnection_config: { iceServers: [] },
        sdp_constraints: { OfferToReceiveAudio: false, OfferToReceiveVideo: false },
        callback: (info) => {
          reportAdaptorEvent("publish", info, config.programStreamId);
          if (info === "initialized") adaptor.publish(config.programStreamId, config.publishToken || undefined);
          if (info === "publish_started") {
            report("/internal/ready/" + encodeURIComponent(studioID), {});
            if (!settled) { settled = true; resolve(); }
          }
          if (info === "publish_finished") report("/internal/error/" + encodeURIComponent(studioID), { error: "program publish finished" });
        },
        callbackError: (error, value) => {
          const message = error + (value ? " · " + detail(value) : "");
          report("/internal/error/" + encodeURIComponent(studioID), { error: "publish: " + message });
          if (!settled) { settled = true; reject(new Error(message)); }
        }
      });
      publisher = adaptor;
      adaptor.checkWebSocketConnection();
    });
  }

  async function applyConfig(config) {
    const preloadIDs = Array.from(new Set([config.videoSourceId, ...(config.preloadSourceIds || [])]));
    for (const id of preloadIDs) {
      if (id !== config.videoSourceId) {
		ensureSource(id, config.playToken).catch(error => reportEvent("preload_error", id + " · " + detail(error)));
      }
    }
    const videoRecord = await ensureSource(config.videoSourceId, config.playToken);
    const videoTrack = await waitForTrack(videoRecord, "video");
    await rebuildAudio(config);
    if (!publisher) {
      await startPublisher(config, videoTrack);
      return;
    }
    const sender = publisher.getSender(programStreamID, "video");
    if (!sender) throw new Error("program video sender is not ready");
    await sender.replaceTrack(videoTrack);
	reportEvent("video_replaced", config.videoSourceId);
  }

  async function poll() {
    try {
      const response = await fetch(endpoint, { cache: "no-store" });
      if (!response.ok) throw new Error("config HTTP " + response.status);
      const config = await response.json();
      const signature = JSON.stringify(config);
      if (signature !== lastConfig) {
        lastConfig = signature;
        pending = config;
      }
      if (!applying && pending) {
        applying = true;
        const next = pending;
        pending = null;
        try { await applyConfig(next); }
        catch (error) { await report("/internal/error/" + encodeURIComponent(studioID), { error: detail(error) }); }
        finally { applying = false; }
      }
    } catch (error) {
      await report("/internal/error/" + encodeURIComponent(studioID), { error: detail(error) });
    } finally {
      setTimeout(poll, 150);
    }
  }

  addEventListener("beforeunload", () => {
    for (const record of players.values()) {
      try { record.adaptor.stop(record.id); record.adaptor.closeWebSocket(); } catch (_) {}
    }
    try { if (publisher) { publisher.stop(programStreamID); publisher.closeWebSocket(); } } catch (_) {}
  });

  if (!WebRTCAdaptor) {
    report("/internal/error/" + encodeURIComponent(studioID), { error: "WebRTC adaptor script did not load" });
  } else {
    poll();
  }
})();
</script>
</body></html>`))
