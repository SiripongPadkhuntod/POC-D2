"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import type { WebRTCAdaptor } from "@antmedia/webrtc_adaptor";
import { ArrowLeft, Camera, Hand, Mic, RadioTower, RefreshCw, Square, Volume2, VolumeX } from "lucide-react";
import { browserWebSocketURL, defaultProgramStreamID, defaultWebSocketURL } from "@/shared/config/media";
import { listSources, type D1Source } from "@/features/source-registry/api";
import { acquireProgramControl, getProgram, putProgram, stopProgram as stopBackendProgram, type ProgramStatus } from "@/features/program-mixer/api";
import { useWebRTCStats, WebRTCStats } from "@/components/webrtc-stats";

type AudioSetting = { enabled: boolean; volume: number };
type StudioStatus = "ready" | "connecting" | "live" | "error";
type ControlState = "available" | "owned" | "view-only";

export default function StudioPage() {
  const previewVideoRef = useRef<HTMLVideoElement>(null);
  const programVideoRef = useRef<HTMLVideoElement>(null);
  const streamsRef = useRef(new Map<string, MediaStream>());
  const settingsRef = useRef<Record<string, AudioSetting>>({});
  const returnPlayerRef = useRef<WebRTCAdaptor | null>(null);
  const programKeyRef = useRef("");
  const reconcileTimerRef = useRef<number | null>(null);
  const returnTimerRef = useRef<number | null>(null);
  const mountedRef = useRef(true);
  const disconnectRef = useRef<() => void>(() => undefined);
  const restoreRef = useRef<(controllerID: string) => Promise<void>>(async () => undefined);
  const controllerIDRef = useRef("");
  const activeStudioIDRef = useRef(initialStudioID());

  const [websocketUrl, setWebsocketUrl] = useState(defaultWebSocketURL);
  const [activeStudioID, setActiveStudioID] = useState(initialStudioID);
  const [studioIDInput, setStudioIDInput] = useState(initialStudioID);
  const [programStreamID, setProgramStreamID] = useState(() => programStreamForStudio(initialStudioID()));
  const [playToken, setPlayToken] = useState("");
  const [publishToken, setPublishToken] = useState("");
  const [playTokenRequired, setPlayTokenRequired] = useState(false);
  const [sources, setSources] = useState<D1Source[]>([]);
  const [audioSettings, setAudioSettings] = useState<Record<string, AudioSetting>>({});
  const [previewCameraID, setPreviewCameraID] = useState<string | null>(null);
  const [programCameraID, setProgramCameraID] = useState<string | null>(null);
  const [streamVersion, setStreamVersion] = useState(0);
  const [status, setStatus] = useState<StudioStatus>("ready");
  const [controlState, setControlState] = useState<ControlState>("available");
  const [message, setMessage] = useState("กำลังค้นหา Source ที่ต่อ D1 อยู่…");
  const [returnAudio, setReturnAudio] = useState(false);
  const [logs, setLogs] = useState<string[]>([]);
  const programStats = useWebRTCStats(returnPlayerRef, programStreamID, status === "live");
  activeStudioIDRef.current = activeStudioID;

  useEffect(() => {
    controllerIDRef.current = studioControllerID();
    setWebsocketUrl(browserWebSocketURL());
  }, []);

  useEffect(() => {
    const stream = previewCameraID ? streamsRef.current.get(previewCameraID) : null;
    if (previewVideoRef.current) previewVideoRef.current.srcObject = stream ?? null;
  }, [previewCameraID, streamVersion]);

  const refreshSources = useCallback(async () => {
    const requestedStudioID = activeStudioID;
    try {
      const next = await listSources(requestedStudioID);
      if (!mountedRef.current || activeStudioIDRef.current !== requestedStudioID) return;
      setSources((current) => sameSourceList(current, next) ? current : next);
      setAudioSettings((current) => {
        const settings: Record<string, AudioSetting> = {};
        next.forEach((source) => { settings[source.id] = current[source.id] ?? { enabled: false, volume: 100 }; });
        const unchanged = Object.keys(current).length === Object.keys(settings).length
          && Object.entries(settings).every(([id, setting]) => current[id] === setting);
        const result = unchanged ? current : settings;
        settingsRef.current = result;
        return result;
      });
      const cameraIDs = next.filter((source) => source.kind === "camera").map((source) => source.id);
      setPreviewCameraID((current) => current && cameraIDs.includes(current) ? current : cameraIDs[0] ?? null);
      setProgramCameraID((current) => current && cameraIDs.includes(current) ? current : cameraIDs[0] ?? null);
      if (!programKeyRef.current) {
        setMessage(next.length ? `Studio ${activeStudioID} พบ Source ออนไลน์ ${next.length} รายการ` : `Studio ${activeStudioID} ยังไม่มี Source ออนไลน์`);
      }
    } catch (error) {
      if (activeStudioIDRef.current === requestedStudioID) {
        setMessage(error instanceof Error ? error.message : "โหลด Source registry ไม่สำเร็จ");
      }
    }
  }, [activeStudioID]);

  useEffect(() => {
    mountedRef.current = true;
    const controllerID = controllerIDRef.current || studioControllerID();
    controllerIDRef.current = controllerID;
    void refreshSources();
    void restoreRef.current(controllerID);
    const timer = window.setInterval(() => void refreshSources(), 3_000);
    return () => {
      mountedRef.current = false;
      window.clearInterval(timer);
      disconnectRef.current();
    };
  }, [refreshSources]);

  useEffect(() => {
    if (controlState !== "owned" || (status !== "live" && status !== "connecting")) return;
    let disposed = false;
    const heartbeat = window.setInterval(() => {
      void acquireProgramControl(activeStudioID, controllerIDRef.current).catch((error: unknown) => {
        if (disposed || !mountedRef.current) return;
        setControlState("view-only");
        setMessage(error instanceof Error ? `เสียสิทธิ์ควบคุม · ${error.message}` : "เสียสิทธิ์ควบคุมให้ Studio เครื่องอื่น");
      });
    }, 5_000);
    return () => {
      disposed = true;
      window.clearInterval(heartbeat);
    };
  }, [activeStudioID, controlState, status]);

  function joinStudio() {
    const next = studioIDInput.trim();
    if (!validStudioID(next)) {
      setStatus("error");
      setMessage("Studio ID ใช้ได้เฉพาะตัวอักษร ตัวเลข _ และ -");
      return;
    }
    if (next === activeStudioID) {
      void refreshSources();
      void restoreBackendProgram(controllerIDRef.current);
      return;
    }
    streamsRef.current.clear();
    setSources([]);
    setPreviewCameraID(null);
    setProgramCameraID(null);
    setStatus("ready");
    setControlState("available");
    setMessage(`กำลังเข้า Studio ${next}…`);
    setProgramStreamID((current) => current === programStreamForStudio(activeStudioID) ? programStreamForStudio(next) : current);
    window.history.replaceState(null, "", `/studio?studio=${encodeURIComponent(next)}`);
    setActiveStudioID(next);
  }

  function handleSourceStream(id: string, stream: MediaStream | null) {
    if (stream) streamsRef.current.set(id, stream);
    else streamsRef.current.delete(id);
    setStreamVersion((value) => value + 1);
    log("SOURCE", stream ? "media_received" : "media_removed", id);
  }

  function log(scope: string, event: string, detail = "") {
    const line = `${new Date().toLocaleTimeString("th-TH", { hour12: false })}  ${scope.padEnd(7)} ${event}${detail ? ` · ${detail}` : ""}`;
    setLogs((current) => [...current.slice(-99), line]);
    console.info(`[POC-D2 STUDIO ${scope}] ${event}`, detail);
  }

  function updateAudio(id: string, patch: Partial<AudioSetting>) {
    if (status === "live" && controlState !== "owned") {
      setMessage("Studio นี้ถูกควบคุมจากเครื่องอื่น · กดรับช่วงควบคุมก่อนปรับเสียง");
      return;
    }
    const next = { ...settingsRef.current, [id]: { ...(settingsRef.current[id] ?? { enabled: false, volume: 100 }), ...patch } };
    settingsRef.current = next;
    setAudioSettings(next);
    if (status === "live" && controlState === "owned" && programCameraID) {
      if (reconcileTimerRef.current !== null) window.clearTimeout(reconcileTimerRef.current);
      reconcileTimerRef.current = window.setTimeout(() => {
        void reconcileProgram(programCameraID, next).catch((error: unknown) => {
          setMessage(error instanceof Error ? error.message : "Backend audio update ไม่สำเร็จ");
        });
      }, 500);
    }
  }

  async function startProgram() {
    const url = websocketUrl.trim();
    const key = programStreamID.trim();
    if ((!url.startsWith("wss://") && !url.startsWith("ws://")) || !key || !programCameraID) {
      setStatus("error");
      setMessage("ตรวจ WebSocket URL, Program Stream Key และเลือกกล้องที่มีสัญญาณก่อน");
      return;
    }
    if (programVideoRef.current) programVideoRef.current.srcObject = null;
    setStatus("connecting");
    setMessage("กำลังสั่ง Backend Mixer ให้ดึง Source และสร้าง Program…");
    log("BACKEND", "start", `${key} · video=${programCameraID}`);
    try {
      const backend = await reconcileProgram(programCameraID, settingsRef.current);
      setControlState(backend.controlState);
      setPlayTokenRequired(Boolean(backend.playTokenRequired));
      await waitForBackendProgram(activeStudioID, controllerIDRef.current);
      const { WebRTCAdaptor } = await import("@antmedia/webrtc_adaptor");
      programKeyRef.current = key;
      setStatus("live");
      setMessage(`Backend Mixer กำลัง Publish Program ${key} เข้า D1`);
      scheduleReturn(WebRTCAdaptor, url, key);
    } catch (error) {
      disconnectLocalProgram();
      setStatus("error");
      setMessage(error instanceof Error ? error.message : "เริ่ม Program ไม่สำเร็จ");
    }
  }

  async function reconcileProgram(videoSourceID: string, settings: Record<string, AudioSetting>) {
    const backend = await putProgram(activeStudioID, {
      programStreamId: programStreamID.trim(),
      videoSourceId: videoSourceID,
      preloadSourceIds: sources.filter((source) => source.kind === "camera").map((source) => source.id),
      audioSources: Object.entries(settings)
        .filter(([, setting]) => setting.enabled)
        .map(([sourceId, setting]) => ({ sourceId, volume: setting.volume / 100 })),
      playToken: playToken.trim() || undefined,
      publishToken: publishToken.trim() || undefined,
    }, controllerIDRef.current);
    log("BACKEND", "pipeline_reconciled", `video=${videoSourceID}`);
    return backend;
  }

  function scheduleReturn(Adaptor: typeof WebRTCAdaptor, url: string, key: string) {
    const current = returnPlayerRef.current;
    returnPlayerRef.current = null;
    if (current) { current.stop(key); current.closeWebSocket(); }
    if (returnTimerRef.current !== null) window.clearTimeout(returnTimerRef.current);
    returnTimerRef.current = window.setTimeout(() => startReturn(Adaptor, url, key), 100);
  }

  function startReturn(Adaptor: typeof WebRTCAdaptor, url: string, key: string) {
    const player = new Adaptor({
      websocket_url: url,
      remoteVideoElement: programVideoRef.current,
      isPlayMode: true,
      mediaConstraints: { video: false, audio: false },
      peerconnection_config: { iceServers: [{ urls: "stun:stun1.l.google.com:19302" }] },
      callback: (info: string) => {
        log("RETURN", info);
        if (info === "initialized") player.play(key, playToken.trim() || undefined);
        if (info === "play_started") setMessage(`PROGRAM LIVE · D1 RETURN RECEIVED · ${key}`);
      },
      callbackError: (error: string, detail?: unknown) => {
        log("RETURN", `ERROR ${error}`, detailText(detail));
        if (programKeyRef.current === key) {
          returnTimerRef.current = window.setTimeout(() => scheduleReturn(Adaptor, url, key), 400);
        }
      },
    });
    returnPlayerRef.current = player;
  }

  async function cut() {
    if (!previewCameraID) return;
    if (status === "live" && controlState !== "owned") {
      setMessage("Studio นี้ถูกควบคุมจากเครื่องอื่น · กดรับช่วงควบคุมก่อน CUT");
      return;
    }
    if (status === "live") {
      try {
        setMessage(`กำลังสั่ง Backend CUT ไป ${previewCameraID}…`);
        await reconcileProgram(previewCameraID, settingsRef.current);
        log("BACKEND", "cut", previewCameraID);
      } catch (error) {
        setMessage(error instanceof Error ? error.message : "Backend CUT ไม่สำเร็จ");
        return;
      }
    }
    setProgramCameraID(previewCameraID);
  }

  function disconnectLocalProgram() {
    const key = programKeyRef.current;
    const player = returnPlayerRef.current;
    returnPlayerRef.current = null;
    programKeyRef.current = "";
    if (reconcileTimerRef.current !== null) window.clearTimeout(reconcileTimerRef.current);
    if (returnTimerRef.current !== null) window.clearTimeout(returnTimerRef.current);
    if (player) { if (key) player.stop(key); player.closeWebSocket(); }
    if (programVideoRef.current) programVideoRef.current.srcObject = null;
  }

  async function stopProgram() {
    if (controlState !== "owned") {
      setMessage("เครื่องนี้ไม่มีสิทธิ์หยุด Program");
      return;
    }
    try {
      await stopBackendProgram(activeStudioID, controllerIDRef.current);
      disconnectLocalProgram();
      if (mountedRef.current) {
        setStatus("ready");
        setControlState("available");
        setPlayTokenRequired(false);
        setMessage("หยุด Backend Program แล้ว · Source ยังต่อ D1 อยู่");
        log("BACKEND", "stopped");
      }
    } catch (error) {
      if (mountedRef.current) {
        setControlState("view-only");
        setMessage(error instanceof Error ? error.message : "หยุด Backend Program ไม่สำเร็จ");
      }
    }
  }

  async function takeControl() {
    const force = controlState === "view-only";
    if (force && !window.confirm("Studio นี้มีเครื่องอื่นควบคุมอยู่ ต้องการรับช่วงควบคุมทันทีหรือไม่?")) return;
    try {
      const backend = await acquireProgramControl(activeStudioID, controllerIDRef.current, force);
      setControlState(backend.controlState);
      setPlayTokenRequired(Boolean(backend.playTokenRequired));
      hydrateProgramSettings(backend);
      setMessage(`รับช่วงควบคุม Program ${backend.programStreamId} แล้ว`);
      log("CONTROL", force ? "takeover" : "acquired", activeStudioID);
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "รับช่วงควบคุมไม่สำเร็จ");
    }
  }

  async function reconnectProgramReturn() {
    const key = programKeyRef.current;
    const url = websocketUrl.trim();
    if (!key || (!url.startsWith("wss://") && !url.startsWith("ws://"))) return;
    const { WebRTCAdaptor } = await import("@antmedia/webrtc_adaptor");
    if (mountedRef.current && programKeyRef.current === key) scheduleReturn(WebRTCAdaptor, url, key);
  }

  async function restoreBackendProgram(controllerID: string) {
    const requestedStudioID = activeStudioID;
    try {
      const backend = await getProgram(requestedStudioID, controllerID);
      if (!mountedRef.current || activeStudioIDRef.current !== requestedStudioID) return;
      if (backend.state === "stopped" || !backend.programStreamId) {
        programKeyRef.current = "";
        setPlayTokenRequired(false);
        setStatus("ready");
        setControlState("available");
        return;
      }
      hydrateProgramSettings(backend);
      setPlayTokenRequired(Boolean(backend.playTokenRequired));
      setStatus(backend.state === "running" ? "live" : "connecting");
      setControlState(backend.controlState);
      const key = backend.programStreamId;
      programKeyRef.current = key;
      setMessage(backend.controlState === "owned"
        ? `เชื่อมต่อ Program ${key} เดิมแล้ว · เครื่องนี้ถือสิทธิ์ควบคุม`
        : `Program ${key} กำลัง Live · ดูได้แต่ต้องรับช่วงก่อนควบคุม`);
      const { WebRTCAdaptor } = await import("@antmedia/webrtc_adaptor");
      if (mountedRef.current && activeStudioIDRef.current === requestedStudioID && programKeyRef.current === key) {
        scheduleReturn(WebRTCAdaptor, browserWebSocketURL(), key);
      }
    } catch (error) {
      if (mountedRef.current && activeStudioIDRef.current === requestedStudioID) {
        setMessage(error instanceof Error ? error.message : "ตรวจสถานะ Backend Program ไม่สำเร็จ");
      }
    }
  }

  function hydrateProgramSettings(backend: ProgramStatus) {
    if (backend.programStreamId) setProgramStreamID(backend.programStreamId);
    if (backend.videoSourceId) setProgramCameraID(backend.videoSourceId);
    setAudioSettings((current) => {
      const next = Object.fromEntries(Object.entries(current).map(([id, setting]) => [id, { ...setting, enabled: false }]));
      for (const audio of backend.audioSources ?? []) {
        next[audio.sourceId] = { enabled: true, volume: Math.round(audio.volume * 100) };
      }
      settingsRef.current = next;
      return next;
    });
  }

  disconnectRef.current = disconnectLocalProgram;
  restoreRef.current = restoreBackendProgram;
  const busy = status === "connecting" || status === "live";
  const programReturnBadge = `${status === "live" ? "LIVE" : status === "connecting" ? "CONNECTING" : status === "error" ? "ERROR" : "OFF AIR"} · ${programStreamID}`;

  async function toggleReturnAudio() {
    const video = programVideoRef.current;
    if (!video) return;
    const next = !returnAudio;
    video.muted = !next;
    setReturnAudio(next);
    if (next) await video.play();
  }

  return (
    <main className="studio-page shell">
      <header className="studio-header"><Link href="/"><ArrowLeft size={16} /> POC-D2</Link><div><span>{controlState === "owned" ? "CONTROL · THIS DEVICE" : controlState === "view-only" ? "CONTROL · OTHER DEVICE" : "CONTROL · AVAILABLE"}</span><span>{sources.length} SOURCES</span><b className={status}><i /> {status.toUpperCase()}</b></div></header>
      <section className="studio-title"><p>REALTIME BACKEND WEBRTC COMPOSITION · STUDIO {activeStudioID}</p><h1>Studio</h1><span>Frontend ใช้ Preview/Control · Backend รับ ผสม และส่งด้วย WebRTC โดยตรง</span></section>

      <section className="destination-panel">
        <div className="studio-selector">
          <label><span>STUDIO ID</span><input value={studioIDInput} onChange={(event) => setStudioIDInput(event.target.value)} placeholder="default" /></label>
          <button className="primary" onClick={joinStudio}>เข้า Studio</button>
        </div>
        <label className="wide"><span>WEBRTC WEBSOCKET URL</span><input value={websocketUrl} onChange={(event) => setWebsocketUrl(event.target.value)} disabled={busy} /></label>
        <label><span>PROGRAM STREAM KEY</span><input value={programStreamID} onChange={(event) => setProgramStreamID(event.target.value)} disabled={busy} /></label>
        <label><span>PLAY TOKEN <small>{playTokenRequired ? "จำเป็นสำหรับ Program Return" : "ไม่บังคับ"}</small></span><input type="password" value={playToken} onChange={(event) => setPlayToken(event.target.value)} onBlur={() => void reconnectProgramReturn()} disabled={status === "connecting" || (status === "live" && controlState === "owned")} /></label>
        <label><span>BACKEND PUBLISH TOKEN <small>ไม่บังคับ</small></span><input type="password" value={publishToken} onChange={(event) => setPublishToken(event.target.value)} disabled={busy} /></label>
        <div className={`studio-message ${status}`}>{message}</div>
      </section>

      <section className="monitor-grid">
        <Monitor title="PREVIEW" videoRef={previewVideoRef} badge={previewCameraID ?? "NO SOURCE"} />
        <button className="cut-button" onClick={cut} disabled={!previewCameraID || previewCameraID === programCameraID || (status === "live" && controlState !== "owned")}><span>CUT</span><small>→</small></button>
        <Monitor title="PROGRAM / D1 RETURN" videoRef={programVideoRef} badge={programReturnBadge} live={status === "live"} stats={programStats} />
      </section>

      <section className="sources-section">
        <header><div><strong>ONLINE SOURCES · STUDIO {activeStudioID}</strong><span>Source registry TTL 30 วินาที</span></div><button onClick={() => void refreshSources()}><RefreshCw size={14} /> Refresh</button></header>
        <div className="source-grid">
          {sources.length === 0 && <div className="empty-source">ยังไม่มี Camera/Microphone ที่ Publish อยู่บน D1</div>}
          {sources.map((source) => (
            <SourceReceiver
              key={`${source.websocketUrl}:${source.id}:${playToken}`}
              source={source}
              playToken={playToken}
              preview={previewCameraID === source.id}
              program={programCameraID === source.id}
              audio={audioSettings[source.id] ?? { enabled: false, volume: 100 }}
              controlDisabled={status === "live" && controlState !== "owned"}
              onStream={handleSourceStream}
              onPreview={() => source.kind === "camera" && setPreviewCameraID(source.id)}
              onAudio={(patch) => updateAudio(source.id, patch)}
            />
          ))}
        </div>
      </section>

      <section className="studio-console"><header><strong>CONNECTION CONSOLE</strong><button onClick={() => setLogs([])}>CLEAR</button></header><div>{logs.length ? logs.map((line, index) => <code key={`${line}-${index}`}>{line}</code>) : <span>Events จะแสดงที่นี่</span>}</div></section>

      <footer className="studio-dock">
        <button className="return-audio" onClick={toggleReturnAudio} disabled={status !== "live"}>{returnAudio ? <Volume2 size={16} /> : <VolumeX size={16} />} {returnAudio ? "ปิดเสียง Return" : "เปิดเสียง Return"}</button>
        {busy && controlState !== "owned"
          ? <button className="primary" onClick={() => void takeControl()}><Hand size={16} /> {controlState === "view-only" ? "รับช่วงควบคุม" : "เข้าควบคุม"}</button>
          : status === "live"
            ? <button className="danger" onClick={() => void stopProgram()}><Square size={15} /> หยุด Program</button>
            : <button className="primary" onClick={startProgram} disabled={status === "connecting" || !programCameraID}><RadioTower size={16} /> เริ่ม Backend Program</button>}
      </footer>
    </main>
  );
}

function Monitor({ title, videoRef, badge, live, stats }: { title: string; videoRef: React.RefObject<HTMLVideoElement | null>; badge: string; live?: boolean; stats?: ReturnType<typeof useWebRTCStats> }) {
  return <div className="monitor"><header><strong>{title}</strong><span className={live ? "live" : ""}>{badge}</span></header><video ref={videoRef} autoPlay muted playsInline /><div className="monitor-empty">NO SIGNAL</div>{stats && <WebRTCStats stats={stats} compact />}</div>;
}

function SourceReceiver({ source, playToken, preview, program, audio, controlDisabled, onStream, onPreview, onAudio }: {
  source: D1Source;
  playToken: string;
  preview: boolean;
  program: boolean;
  audio: AudioSetting;
  controlDisabled: boolean;
  onStream: (id: string, stream: MediaStream | null) => void;
  onPreview: () => void;
  onAudio: (patch: Partial<AudioSetting>) => void;
}) {
  const mediaRef = useRef<HTMLVideoElement>(null);
  const adaptorRef = useRef<WebRTCAdaptor | null>(null);
  const onStreamRef = useRef(onStream);
  const [state, setState] = useState("CONNECTING");
  onStreamRef.current = onStream;

  useEffect(() => {
    let disposed = false;
    void import("@antmedia/webrtc_adaptor").then(({ WebRTCAdaptor }) => {
      if (disposed) return;
      const adaptor = new WebRTCAdaptor({
        websocket_url: source.websocketUrl,
        remoteVideoElement: mediaRef.current,
        isPlayMode: true,
        mediaConstraints: { video: false, audio: false },
        peerconnection_config: { iceServers: [{ urls: "stun:stun1.l.google.com:19302" }] },
        callback: (info: string) => {
          if (disposed) return;
          if (info === "initialized") adaptor.play(source.id, playToken.trim() || undefined);
          if (info === "play_started") { setState("RECEIVING"); window.setTimeout(reportStream, 150); }
          if (info === "play_finished") setState("OFFLINE");
        },
        callbackError: (error: string) => setState(`ERROR · ${error}`),
      });
      adaptorRef.current = adaptor;
    });
    function reportStream() {
      const stream = mediaRef.current?.srcObject;
      if (stream instanceof MediaStream) onStreamRef.current(source.id, stream);
    }
    return () => {
      disposed = true;
      const adaptor = adaptorRef.current;
      adaptorRef.current = null;
      if (adaptor) { adaptor.stop(source.id); adaptor.closeWebSocket(); }
      onStreamRef.current(source.id, null);
    };
  }, [playToken, source.id, source.websocketUrl]);

  return (
    <article className={`receiver-card ${preview ? "preview" : ""} ${program ? "program" : ""}`}>
      <div className="receiver-media">
        <video ref={mediaRef} autoPlay muted playsInline onLoadedMetadata={() => { const stream = mediaRef.current?.srcObject; if (stream instanceof MediaStream) onStreamRef.current(source.id, stream); }} />
        {source.kind === "microphone" && <div className="audio-icon"><Mic size={32} /></div>}
        <span>{state}</span>
      </div>
      <div className="receiver-info"><div>{source.kind === "camera" ? <Camera size={15} /> : <Mic size={15} />}<strong>{source.label}</strong></div><code>{source.id}</code></div>
      <div className="receiver-actions">
        {source.kind === "camera" && <button onClick={onPreview} className={preview ? "active" : ""}>PREVIEW</button>}
        <label><input type="checkbox" checked={audio.enabled} disabled={controlDisabled} onChange={(event) => onAudio({ enabled: event.target.checked })} /> MIX AUDIO</label>
        <input type="range" min="0" max="150" value={audio.volume} disabled={controlDisabled} onChange={(event) => onAudio({ volume: Number(event.target.value) })} />
        <small>{audio.volume}%</small>
      </div>
    </article>
  );
}

function detailText(detail: unknown) {
  if (typeof detail === "string") return detail;
  if (detail && typeof detail === "object" && "message" in detail && typeof detail.message === "string") return detail.message;
  return "";
}

function wait(milliseconds: number) {
  return new Promise<void>((resolve) => window.setTimeout(resolve, milliseconds));
}

async function waitForBackendProgram(studioID: string, controllerID: string) {
  const deadline = Date.now() + 10_000;
  while (Date.now() < deadline) {
    const backend = await getProgram(studioID, controllerID);
    if (backend.state === "running") return;
    if (backend.lastError) throw new Error(`Backend WebRTC compositor: ${backend.lastError}`);
    await wait(200);
  }
  throw new Error("Backend WebRTC compositor ใช้เวลาเริ่มนานเกิน 10 วินาที · ตรวจ program-mixer logs");
}

function studioControllerID() {
  if (typeof window === "undefined") return "server";
  const storageKey = "poc-d2-studio-controller-id";
  const current = window.sessionStorage.getItem(storageKey);
  if (current && /^[A-Za-z0-9_-]{1,128}$/.test(current)) return current;
  const next = `controller-${crypto.randomUUID()}`;
  window.sessionStorage.setItem(storageKey, next);
  return next;
}

function initialStudioID() {
  if (typeof window === "undefined") return "default";
  return new URLSearchParams(window.location.search).get("studio")?.trim() || "default";
}

function validStudioID(value: string) {
  return /^[A-Za-z0-9_-]+$/.test(value);
}

function programStreamForStudio(studioID: string) {
  return studioID === "default" ? defaultProgramStreamID : `${defaultProgramStreamID}-${studioID}`;
}

function sameSourceList(current: D1Source[], next: D1Source[]) {
  return current.length === next.length && current.every((source, index) => {
    const candidate = next[index];
    return candidate !== undefined
      && source.studioId === candidate.studioId
      && source.id === candidate.id
      && source.kind === candidate.kind
      && source.label === candidate.label
      && source.websocketUrl === candidate.websocketUrl;
  });
}
