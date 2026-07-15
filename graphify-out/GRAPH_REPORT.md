# Graph Report - .  (2026-07-15)

## Corpus Check
- Corpus is ~12,321 words - fits in a single context window. You may not need a graph.

## Summary
- 341 nodes · 509 edges · 26 communities (15 shown, 11 thin omitted)
- Extraction: 93% EXTRACTED · 7% INFERRED · 0% AMBIGUOUS · INFERRED: 36 edges (avg confidence: 0.8)
- Token cost: 0 input · 0 output

## Community Hubs (Navigation)
- Source Registry API
- Studio and Playback UI
- Mixer Process Management
- Streaming Architecture
- TypeScript Configuration
- Frontend Dependencies
- Compositor HTTP Server
- Source Publishing UI
- Ant Media Statistics
- TypeScript Tooling
- Stream Stats Service
- FFmpeg Argument Builder
- Ant Media Client Tests
- Redis Source Repository
- Ant Media Initialization
- ESLint Compatibility Config
- Frontend Root Layout
- Unix Process Signals
- Windows Process Signals
- Next.js Configuration
- Next.js Type Declarations
- Compose Stack Overview
- Composition Flow Overview
- Program Mixer Image
- Source Registry Image

## God Nodes (most connected - your core abstractions)
1. `Manager` - 17 edges
2. `compilerOptions` - 16 edges
3. `Handler` - 11 edges
4. `Source` - 10 edges
5. `Registry` - 9 edges
6. `newHandler()` - 9 edges
7. `StudioPage()` - 8 edges
8. `BuildFFmpegArgs()` - 8 edges
9. `NewHTTPHandler()` - 8 edges
10. `session` - 8 edges

## Surprising Connections (you probably didn't know these)
- `Headless WebRTC Worker` --semantically_similar_to--> `Backend WebRTC Compositor`  [INFERRED] [semantically similar]
  flow.md → README.md
- `Program Mixer API` --semantically_similar_to--> `Program Mixer API`  [INFERRED] [semantically similar]
  flow.md → README.md
- `Source Registry and Redis` --semantically_similar_to--> `Redis TTL Source Metadata`  [INFERRED] [semantically similar]
  flow.md → README.md
- `antmedia Service` --implements--> `Ant Media`  [INFERRED]
  docker-compose.yml → README.md
- `frontend Service` --implements--> `Frontend`  [INFERRED]
  docker-compose.yml → README.md

## Import Cycles
- None detected.

## Hyperedges (group relationships)
- **Docker Compose Runtime Services** — docker_compose_antmedia, docker_compose_redis, docker_compose_source_registry, docker_compose_program_mixer, docker_compose_frontend, docker_compose_caddy [EXTRACTED 1.00]
- **WebRTC Program Composition Pipeline** — flow_camera_browser, flow_microphone_browser, flow_ant_media, flow_headless_webrtc_worker, flow_backend_composition, flow_viewer [EXTRACTED 1.00]
- **Backend Composition Architecture Across Documentation and Deployment** — readme_backend_webrtc_compositor, docker_compose_program_mixer, flow_headless_webrtc_worker, flow_backend_composition [INFERRED 0.85]

## Communities (26 total, 11 thin omitted)

### Community 0 - "Source Registry API"
Cohesion: 0.10
Nodes (25): Registry, SourceRepository, Source, Handler, memoryRepository, staticStatsProvider, Context, Time (+17 more)

### Community 1 - "Studio and Playback UI"
Cohesion: 0.08
Nodes (26): AudioSetting, initialStudioID(), programStreamForStudio(), sameSourceList(), StudioPage(), StudioStatus, wait(), waitForBackendProgram() (+18 more)

### Community 2 - "Mixer Process Management"
Cohesion: 0.10
Nodes (21): Cmd, AudioSource, commandProcess, Manager, Process, ProcessFactory, programRequest, ProgramSpec (+13 more)

### Community 3 - "Streaming Architecture"
Cohesion: 0.10
Nodes (30): antmedia Service, antmedia-init Service, caddy Service, frontend Service, program-mixer Service, redis Service, source-registry Service, Ant Media (+22 more)

### Community 4 - "TypeScript Configuration"
Cohesion: 0.07
Nodes (29): dom, dom.iterable, esnext, .next-build/types/**/*.ts, next-env.d.ts, .next/types/**/*.ts, node_modules, ./src/* (+21 more)

### Community 5 - "Frontend Dependencies"
Cohesion: 0.08
Nodes (23): @antmedia/webrtc_adaptor, hls.js, lucide-react, next, react, react-dom, dependencies, @antmedia/webrtc_adaptor (+15 more)

### Community 6 - "Compositor HTTP Server"
Cohesion: 0.13
Nodes (16): HandlerFunc, JS, byteBuffer, compositorPageData, Config, ResponseWriter, main(), BuildBrowserArgs() (+8 more)

### Community 7 - "Source Publishing UI"
Cohesion: 0.16
Nodes (10): ActualVideo, initialStudioID(), SourcePublisher(), Status, VideoSourceMode, D1Source, registerSource(), SourceKind (+2 more)

### Community 8 - "Ant Media Statistics"
Cohesion: 0.27
Nodes (9): broadcast, Client, streamInfo, LiveStream, StreamServer, StreamStats, bestStreamInfo(), Context (+1 more)

### Community 9 - "TypeScript Tooling"
Cohesion: 0.13
Nodes (15): eslint, eslint-config-next, @eslint/eslintrc, devDependencies, eslint, eslint-config-next, @eslint/eslintrc, @types/node (+7 more)

### Community 10 - "Stream Stats Service"
Cohesion: 0.22
Nodes (9): StreamStatsProvider, StreamStatsService, Config, main(), Context, NewStreamStatsService(), env(), envInt() (+1 more)

### Community 11 - "FFmpeg Argument Builder"
Cohesion: 0.33
Nodes (9): appendInput(), BuildFFmpegArgs(), formatVolume(), sourceURL(), streamURL(), T, TestBuildFFmpegArgsAddsSilenceWhenNoAudioSelected(), TestBuildFFmpegArgsMixesSelectedAudio() (+1 more)

### Community 12 - "Ant Media Client Tests"
Cohesion: 0.36
Nodes (8): roundTripFunc, Request, Response, NewClient(), T, response(), TestStatsMarksDisconnectedServer(), TestStatsReturnsOnlyLiveBroadcastsAndCombinesViewers()

### Community 13 - "Redis Source Repository"
Cohesion: 0.39
Nodes (5): SourceRepository, Context, Duration, key(), NewSourceRepository()

## Knowledge Gaps
- **70 isolated node(s):** `compat`, `eslintConfig`, `nextConfig`, `name`, `version` (+65 more)
  These have ≤1 connection - possible missing edges or undocumented components.
- **11 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Handler` connect `Source Registry API` to `Stream Stats Service`, `Compositor HTTP Server`?**
  _High betweenness centrality (0.090) - this node is a cross-community bridge._
- **Why does `NewHTTPHandler()` connect `Compositor HTTP Server` to `Source Registry API`, `Mixer Process Management`?**
  _High betweenness centrality (0.067) - this node is a cross-community bridge._
- **Why does `main()` connect `Stream Stats Service` to `Source Registry API`, `Ant Media Client Tests`, `Redis Source Repository`?**
  _High betweenness centrality (0.058) - this node is a cross-community bridge._
- **What connects `compat`, `eslintConfig`, `nextConfig` to the rest of the system?**
  _70 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `Source Registry API` be split into smaller, more focused modules?**
  _Cohesion score 0.0951219512195122 - nodes in this community are weakly interconnected._
- **Should `Studio and Playback UI` be split into smaller, more focused modules?**
  _Cohesion score 0.07948717948717948 - nodes in this community are weakly interconnected._
- **Should `Mixer Process Management` be split into smaller, more focused modules?**
  _Cohesion score 0.09672830725462304 - nodes in this community are weakly interconnected._