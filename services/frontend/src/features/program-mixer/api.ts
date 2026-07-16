export type ProgramAudioSource = {
  sourceId: string;
  volume: number;
};

export type ProgramConfig = {
  programStreamId: string;
  videoSourceId: string;
  preloadSourceIds?: string[];
  audioSources: ProgramAudioSource[];
  playToken?: string;
  publishToken?: string;
};

export type ProgramStatus = {
  studioId: string;
  programStreamId?: string;
  videoSourceId?: string;
  preloadSourceIds?: string[];
  audioSources?: ProgramAudioSource[];
  state: "starting" | "running" | "stopped";
  startedAt?: string;
  lastError?: string;
  controlState: "available" | "owned" | "view-only";
  controlLeaseExpiresAt?: string;
  playTokenRequired?: boolean;
  publishTokenConfigured?: boolean;
  audioMixerTargetLatencyMs?: number;
};

const controllerHeader = "X-Studio-Controller-ID";

export async function putProgram(studioId: string, config: ProgramConfig, controllerId: string) {
  const response = await fetch(`/api/programs/${encodeURIComponent(studioId)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json", [controllerHeader]: controllerId },
    body: JSON.stringify(config),
  });
  const body = await response.json() as ProgramStatus & { error?: string };
  if (!response.ok) throw new Error(body.error ?? "backend mixer failed");
  return body;
}

export async function getProgram(studioId: string, controllerId: string) {
  const response = await fetch(`/api/programs/${encodeURIComponent(studioId)}`, {
    cache: "no-store",
    headers: { [controllerHeader]: controllerId },
  });
  const body = await response.json() as ProgramStatus & { error?: string };
  if (!response.ok) throw new Error(body.error ?? "load backend mixer status failed");
  return body;
}

export async function acquireProgramControl(studioId: string, controllerId: string, force = false) {
  const response = await fetch(`/api/programs/${encodeURIComponent(studioId)}/control`, {
    method: "POST",
    headers: { "Content-Type": "application/json", [controllerHeader]: controllerId },
    body: JSON.stringify({ force }),
  });
  const body = await response.json() as ProgramStatus & { error?: string };
  if (!response.ok) throw new Error(body.error ?? "acquire program control failed");
  return body;
}

export async function stopProgram(studioId: string, controllerId: string) {
  const response = await fetch(`/api/programs/${encodeURIComponent(studioId)}`, {
    method: "DELETE",
    headers: { [controllerHeader]: controllerId },
  });
  if (!response.ok) {
    const body = await response.json() as { error?: string };
    throw new Error(body.error ?? "stop backend mixer failed");
  }
}
