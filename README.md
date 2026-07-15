# POC-D2

ระบบ multi-camera / multi-audio บน Ant Media ที่ย้ายการสร้าง Program จาก Frontend ไปเป็น Backend composition

Camera และ Microphone publish WebRTC เข้า Ant Media โดยตรง หน้า Studio ส่งเฉพาะคำสั่งควบคุมไปยัง `program-mixer` ซึ่งเปิด headless Chromium เป็น Backend WebRTC compositor: รับ source ผ่าน WebRTC, เลือก video, ผสม audio และ publish Program กลับเข้า Ant Media ผ่าน WebRTC

## Repository structure

```text
POC-D2/
├── services/
│   ├── frontend/                 # Next.js source publisher, preview, control และ viewer
│   ├── program-mixer/            # Go control API + Backend WebRTC compositor manager
│   │   ├── cmd/api/
│   │   └── internal/mixer/
│   └── source-registry/          # Go source metadata/heartbeat API
├── antmedia/init-antmedia.sh
├── Caddyfile
├── docker-compose.yml
├── flow.md
└── Makefile
```

## Architecture

```text
Camera/Microphone browser
  └── WebRTC publish ───────────────> Ant Media

Studio browser
  ├── WebRTC play ─────────────────> Ant Media (source preview only)
  ├── PUT /api/programs/{studioId} -> Program Mixer
  └── WebRTC play <program-id> ────> Ant Media (program return)

Program Mixer / headless Chromium
  ├── WebRTC play source IDs ──────> Ant Media
  ├── select/replace video track
  ├── Web Audio mix selected audio
  └── WebRTC publish program ID ───> Ant Media
```

Media path เป็น WebRTC ตลอดทางและไม่มี HLS segment buffer จึงออกแบบมาสำหรับ end-to-end latency ต่ำกว่า 1 วินาทีบน LAN ที่เครื่องไม่ overload ทั้งนี้ค่าจริงขึ้นกับ network, encoder ของ source และ Ant Media load

Frontend ไม่มี Program publisher การเลือก/ผสม/publish Program อยู่ใน container `program-mixer` ทั้งหมด

## Program Mixer API

เริ่ม Program หรือ reconcile configuration เดิม:

```bash
curl -X PUT http://localhost:3644/api/programs/sell-01 \
  -H 'Content-Type: application/json' \
  -H 'X-Studio-Controller-ID: controller-example-a' \
  -d '{
    "programStreamId": "sell-image-sell-01",
    "videoSourceId": "camera-main",
    "audioSources": [
      {"sourceId": "microphone-host", "volume": 1.0},
      {"sourceId": "camera-main", "volume": 0.35}
    ]
  }'
```

```bash
curl -H 'X-Studio-Controller-ID: controller-example-a' http://localhost:3644/api/programs/sell-01
curl -X DELETE -H 'X-Studio-Controller-ID: controller-example-a' http://localhost:3644/api/programs/sell-01
```

`PUT` ที่เปลี่ยนกล้องหรือ audio gain จะอัปเดต compositor เดิมแบบ live โดยใช้ `RTCRtpSender.replaceTrack()` และ Web Audio gain ไม่ restart Program stream ส่วนการเปลี่ยน Program stream ID หรือ token จะสร้าง compositor session ใหม่

แต่ละหน้า Studio มี controller ID และต่ออายุ control lease ทุก 5 วินาที เจ้าของ lease เท่านั้นที่ `PUT` หรือ `DELETE` ได้ หากปิดแท็บหรือเครื่องควบคุมดับ Program จะยัง Live ต่อใน Backend และ lease จะหมดอายุตาม `CONTROL_LEASE_TTL` (ค่าเริ่มต้น 20 วินาที) เครื่องอื่นเปิด Studio ID เดิมจะเห็น Program return และสถานะเดิมแบบ read-only จากนั้นเลือก “รับช่วงควบคุม” ได้โดยไม่ restart compositor

รับช่วงผ่าน API โดยตรง:

```bash
curl -X POST http://localhost:3644/api/programs/sell-01/control \
  -H 'Content-Type: application/json' \
  -H 'X-Studio-Controller-ID: controller-example-b' \
  -d '{"force":true}'
```

การไม่ส่ง `playToken` หรือ `publishToken` ใน `PUT` ครั้งถัดไปหมายถึงคง token เดิมใน Backend จึงสามารถรับช่วง CUT/ปรับเสียงโดยไม่เปิดเผย token และไม่ restart Program

## Other APIs

- `GET /api/sources?studioId=<studio-id>`
- `POST /api/sources`
- `DELETE /api/sources?studioId=<studio-id>&id=<stream-id>`
- `GET /api/stream-stats`
- `GET /healthz` ที่ Source Registry port
- `GET /healthz` ที่ Program Mixer port

Source Registry เก็บ metadata ใน Redis ด้วย TTL 30 วินาที ไม่ได้ส่งต่อ media

## Run

```bash
cp .env.example .env
# ใส่ ANT_MEDIA_LICENSE_KEY ใน .env
make up
```

Endpoints ของ D2 ถูกแยกจาก D1 เพื่อให้รันคู่กันได้:

- HTTPS gateway: `https://localhost:3643`
- Loopback HTTP gateway: `http://localhost:3644`
- Frontend diagnostics: `http://localhost:3200`
- Ant Media dashboard: `http://localhost:5081`
- Ant Media RTMP host port: `1936`
- Source Registry health: `http://localhost:8086/healthz`
- Program Mixer health: `http://localhost:8091/healthz`
- WebRTC UDP: `62200-62300`
- Local CA certificate: `http://localhost:8282/root.crt`

บนเครื่องอื่นใน LAN ให้ตั้ง `POC_D2_LAN_IP` และ `ANT_MEDIA_SERVER_NAME` เป็น LAN IP ของเครื่อง Docker แล้วติดตั้ง Caddy local CA บนอุปกรณ์ที่เปิดกล้อง/ไมค์

## Usage

1. เปิด `/camera?studio=sell-01` หรือ `/microphone?studio=sell-01` และ publish source
2. เปิด `/studio?studio=sell-01`
3. เลือก Preview และกด CUT เพื่อกำหนด video source ที่ Backend
4. เลือก `MIX AUDIO` และ volume ของแต่ละ source
5. กด `เริ่ม Backend Program`
6. เปิด `/viewer?id=sell-image-sell-01` เพื่อดู Program return

หากไม่ระบุ Studio ID ระบบใช้ `default` และ Program stream เริ่มต้นคือ `sell-image`

## Development and tests

```bash
cd services/program-mixer && go test ./...
cd services/source-registry && go test ./...
cd services/frontend && npm install && npm run lint && npm run build
```

หรือรันทั้งหมดด้วย:

```bash
make test
```

ดู Backend WebRTC compositor logs:

```bash
docker compose logs -f program-mixer
```
