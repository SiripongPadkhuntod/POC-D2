import Link from "next/link";
import { Camera, Mic, MonitorPlay, SlidersHorizontal, RadioTower } from "lucide-react";

export default function Home() {
  return (
    <main className="home shell">
      <header className="topbar"><div className="brand"><i /> POC-D2</div><span>BACKEND COMPOSITOR · ANT MEDIA</span></header>
      <section className="hero">
        <p><RadioTower size={15} /> BACKEND MIXING PROOF OF CONCEPT</p>
        <h1>หลายกล้อง หลายเสียง<br /><em>รวมที่ Backend</em></h1>
        <span>Source ส่งเข้า Ant Media โดยตรง ส่วน Backend WebRTC Worker เลือกภาพ ผสมเสียง และ Publish Program แบบ realtime</span>
      </section>
      <section className="home-grid">
        <Link href="/camera"><Camera size={28} /><strong>ต่อกล้อง</strong><span>Publish กล้องและไมค์ตรงเข้า D2</span></Link>
        <Link href="/microphone"><Mic size={28} /><strong>ต่อไมโครโฟน</strong><span>Publish audio-only ตรงเข้า D2</span></Link>
        <Link href="/studio"><SlidersHorizontal size={28} /><strong>เปิด Studio</strong><span>ควบคุม Backend Mixer และ Program</span></Link>
        <Link href="/viewer"><MonitorPlay size={28} /><strong>เปิด Viewer</strong><span>รับชม Program จาก Ant Media D2</span></Link>
      </section>
    </main>
  );
}
