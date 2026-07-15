---
type: "query"
date: "2026-07-15T04:49:32.075525+00:00"
question: "flow ตอนนี้คือ backend เป็นคนรวมภาพและเสียง และสร้าง live และส่งออกไปเส้นเดียวถูกมั้ย"
contributor: "graphify"
outcome: "useful"
source_nodes: ["Headless WebRTC Worker", "Backend WebRTC Compositor", "Program Mixer", "Ant Media", "BuildBrowserArgs()", ".Reconcile()", "BuildFFmpegArgs()"]
---

# Q: flow ตอนนี้คือ backend เป็นคนรวมภาพและเสียง และสร้าง live และส่งออกไปเส้นเดียวถูกมั้ย

## Answer

Expanded from original query via graph vocab: [backend, composition, compositor, audio, video, mixer, program, live, stream, webrtc, worker, antmedia]. ใช่ในระดับ program output: source แต่ละตัว publish เข้า Ant Media แยกกันก่อน จากนั้น backend program-mixer เปิด Headless WebRTC Worker เพื่อรับ source ที่เลือก ทำ backend composition รวมภาพและเสียง แล้ว publish กลับเข้า Ant Media เป็น program live stream หนึ่งเส้นสำหรับ viewer. ข้อควรแยกคือ source ต้นทางยังเป็นหลาย live streams; ที่เหลือเส้นเดียวคือผลลัพธ์ program output ไม่ใช่ว่าทั้งระบบมี stream เดียว. Current Reconcile calls BuildBrowserArgs, so active composition path is the headless browser/WebRTC compositor; BuildFFmpegArgs exists as an audio-mixing helper but is not connected as the active Reconcile call in the graph.

## Outcome

- Signal: useful

## Source Nodes

- Headless WebRTC Worker
- Backend WebRTC Compositor
- Program Mixer
- Ant Media
- BuildBrowserArgs()
- .Reconcile()
- BuildFFmpegArgs()