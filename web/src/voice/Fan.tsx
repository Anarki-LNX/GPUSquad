// The fan of the logo. It opens with the voice of the person, turns while the
// model thinks and moves with what is spoken. Whoever wants less motion only sees
// it become brighter.
import { useEffect, useRef } from "react";
import { settings } from "../lib/settings";
import { useStore } from "../lib/store";

export type Mood = "ready" | "listens" | "thinks" | "speaks" | "trouble";

// One of the six blades and the ring from docs/LOGO.md.
const blade = "M125.42 149.9 A56 56 0 0 1 99.02 155.99 Q111.42 135.15 104.94 115.22 A16 16 0 0 0 113.11 109.18 Q124.69 133.98 125.42 149.9Z";
const turns = [0, 60, 120, 180, 240, 300];

export function Fan({ mood, level }: { mood: Mood; level: () => number }) {
  const motion = useStore(settings, (s) => s.motion);
  const wheel = useRef<SVGGElement>(null);
  const ring = useRef<SVGCircleElement>(null);
  const angle = useRef(0);
  useEffect(() => {
    const moves = motion === "full";
    let frame = 0, last = performance.now(), smooth = 0, speed = 0;
    const paint = (loud: number) => {
      wheel.current!.style.transform = moves ? `rotate(${angle.current}deg)` : "";
      wheel.current!.style.setProperty("--open", moves ? String(1 + loud * 0.34) : "1");
      wheel.current!.style.opacity = String(moves ? 1 : 0.72 + Math.round(loud * 4) * 0.07);
      ring.current!.style.opacity = String(0.25 + loud * 0.75);
      ring.current!.style.transform = moves ? `scale(${1 + loud * 0.07})` : "";
    };
    if (mood === "ready" || mood === "trouble") { paint(0); return; }
    const step = (now: number) => {
      const dt = Math.min(0.1, (now - last) / 1000);
      last = now;
      const loud = mood === "thinks" ? 0 : level();
      smooth += (loud - smooth) * Math.min(1, dt * (loud > smooth ? 24 : 9));
      const wish = mood === "thinks" ? 150 : mood === "speaks" ? 24 + smooth * 80 : 0;
      speed += (wish - speed) * Math.min(1, dt * 4);
      angle.current = (angle.current + speed * dt) % 360;
      paint(smooth);
      frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [mood, motion, level]);
  return (
    <svg className="voice-fan" data-mood={mood} viewBox="0 0 200 200" aria-hidden="true">
      <circle className="rim" cx="100" cy="100" r="82" />
      <circle ref={ring} className="ring" cx="100" cy="100" r="82" />
      <g ref={wheel} className="wheel">{turns.map((a) => <g key={a} transform={`rotate(${a} 100 100)`}><path d={blade} /></g>)}</g>
      <circle className="hub" cx="100" cy="100" r="9" />
    </svg>
  );
}
