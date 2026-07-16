# POC-D2 Backend Composition Flow

```mermaid
flowchart LR
    Camera["Camera Browser"] -->|"WebRTC publish source ID"| Ant["Ant Media"]
    Mic["Microphone Browser"] -->|"WebRTC publish source ID"| Ant

    Studio["Studio Frontend"] -->|"WebRTC play for preview"| Ant
    Studio -->|"PUT program config: video ID + audio IDs/gains"| Mixer["Program Mixer API"]

    Mixer -->|"spawn/reconcile"| Worker["Native Pion WebRTC Worker"]
    Ant -->|"WebRTC source tracks"| Worker
    Worker -->|"relay selected video RTP"| Compose["Backend Composition"]
    Worker -->|"libopus decode/mix/encode"| Compose
    Compose -->|"WebRTC publish program ID"| Ant

    Ant -->|"WebRTC Program return"| Studio
    Ant -->|"WebRTC Program"| Viewer["Viewer"]

    Registry["Source Registry + Redis"] -.->|"metadata only"| Studio
    Camera -.->|"heartbeat"| Registry
    Mic -.->|"heartbeat"| Registry
```

## Start / CUT / audio update sequence

```mermaid
sequenceDiagram
    actor Operator
    participant Studio as Studio Frontend
    participant Mixer as Program Mixer Backend
    participant Worker as Native WebRTC/Opus Worker
    participant Ant as Ant Media

    Operator->>Studio: เลือก Program camera และ audio mix
    Operator->>Studio: เริ่ม Backend Program
    Studio->>Mixer: PUT /api/programs/{studioId}
    Mixer->>Worker: start(video source, audio sources, gains)
    Worker->>Ant: WebRTC play source streams
    Ant-->>Worker: realtime RTP tracks
    Worker->>Worker: video RTP relay + Opus mix
    Worker->>Ant: WebRTC publish(programStreamId)
    Studio->>Ant: WebRTC play(programStreamId)
    Ant-->>Studio: Program return

    Operator->>Studio: CUT หรือเปลี่ยน audio
    Studio->>Mixer: PUT config ใหม่
    Mixer->>Worker: switch RTP relay / update audio gains

    Operator->>Studio: หยุด Program
    Studio->>Mixer: DELETE /api/programs/{studioId}
    Mixer->>Worker: stop native worker
```

Frontend ใช้ source WebRTC stream เฉพาะ preview และ monitoring เท่านั้น ไม่มีการประกอบ Program media ใน browser

## Studio controller takeover

```mermaid
sequenceDiagram
    participant A as Studio A
    participant Mixer as Program Mixer Backend
    participant B as Studio B

    A->>Mixer: PUT Program + controller A
    A->>Mixer: POST control heartbeat ทุก 5 วินาที
    Note over A,Mixer: ปิดแท็บแล้วหยุดเฉพาะ local preview/return
    A--xMixer: heartbeat หยุด
    Note over Mixer: Native Program mixer ยัง Live ต่อ
    B->>Mixer: GET Program ด้วย Studio ID เดิม
    Mixer-->>B: running + config + view-only/available
    B->>Mixer: POST control force takeover
    Mixer-->>B: owned (ไม่ restart native worker)
    B->>Mixer: PUT CUT/audio โดยคง token เดิม
```
