// Isometric projection of a socket, a VRAM stack and its numbered processor.
// Each of the five wafers represents 20% of card capacity, including partial fills.
import { memo, useId } from "react";

const diamond = "M-81 -4L-7 -43Q0 -47 7 -43L81 -4Q88 0 81 4L7 43Q0 47 -7 43L-81 4Q-88 0 -81 -4Z";
const edge = "M-84.5 0Q-84 3 -81 4L-7 43Q0 47 7 43L81 4Q84 3 84.5 0V6Q84 9 81 10L7 49Q0 53 -7 49L-81 10Q-84 9 -84.5 6Z";
const pins = Array.from({ length: 18 }, (_, i) => 11 + i * 4);

/** A chip drawn entirely in theme colours. The number also appears in accessible text. */
export const OrbitChip = memo(function OrbitChip({ number, fraction }: { number: number; fraction: number | null }) {
  const id = useId();
  const url = (key: string) => `url(#${id}-${key})`;
  return (
    <svg className="orbit-chip" viewBox="-130 -117 260 231" aria-hidden="true">
      <defs>
        <linearGradient id={`${id}-metal`} x2="0.8" y2="1">
          <stop stopColor="var(--glass-solid)" />
          <stop offset=".48" stopColor="var(--glass-3)" />
          <stop offset=".51" stopColor="var(--glass-solid)" />
          <stop offset="1" stopColor="var(--idle-deep)" />
        </linearGradient>
        <linearGradient id={`${id}-edge`}>
          <stop stopColor="var(--idle-deep)" />
          <stop offset=".42" stopColor="var(--glass-solid)" />
          <stop offset=".5" stopColor="var(--idle-deep)" />
          <stop offset=".53" stopColor="var(--muted)" />
          <stop offset="1" stopColor="var(--idle-deep)" />
        </linearGradient>
        <linearGradient id={`${id}-core`} x1=".1" y1=".1" x2=".85" y2="1">
          <stop stopColor="var(--flare)" />
          <stop offset=".32" stopColor="var(--bright)" />
          <stop offset=".85" stopColor="var(--ink)" />
          <stop offset="1" stopColor="var(--bright)" />
        </linearGradient>
        <linearGradient id={`${id}-glass`} x2="1" y2=".3">
          <stop stopColor="var(--glass-solid)" stopOpacity=".84" />
          <stop offset=".5" stopColor="var(--bright)" stopOpacity=".25" />
          <stop offset=".75" stopColor="var(--glass-solid)" stopOpacity=".7" />
          <stop offset="1" stopColor="var(--bright)" stopOpacity=".7" />
        </linearGradient>
        <radialGradient id={`${id}-shade`}>
          <stop stopColor="var(--ink)" stopOpacity=".38" />
          <stop offset="1" stopColor="var(--ink)" stopOpacity="0" />
        </radialGradient>
        <g id={`${id}-pins`}>
          {pins.map((x) => <path key={x} d={`M${x} ${51 - x * .527}v6l4 2`} stroke="var(--muted)" strokeWidth="2" fill="none" />)}
        </g>
        <g id={`${id}-traces`} fill="none" stroke="var(--ink)" strokeWidth=".8">
          <path d="M22 -34L34 -28V-20L49 -12M30 -34L42 -28V-20L57 -12M39 -34L51 -28V-20L66 -12" />
          <circle cx="22" cy="-34" r="1.8" /><circle cx="30" cy="-34" r="1.8" /><circle cx="39" cy="-34" r="1.8" />
        </g>
      </defs>
      <ellipse cx="2" cy="61" rx="122" ry="51" fill={url("shade")} />
      <g transform="translate(0 33) scale(1.13)">
        <use href={`#${id}-pins`} /><use href={`#${id}-pins`} transform="scale(-1 1)" />
        <path d={edge} fill={url("edge")} stroke="var(--muted)" strokeWidth=".65" />
        <path d={diamond} fill={url("metal")} stroke="var(--glass-solid)" strokeWidth="2" />
        <path d={diamond} transform="scale(.9)" fill="var(--text)" stroke="var(--idle-deep)" />
      </g>
      {[0, 1, 2, 3, 4].map((i) => {
        const part = Math.min(1, Math.max(0, (fraction ?? 0) * 5 - i));
        return <g key={i} transform={`translate(0 ${25 - i * 10}) scale(.94)`}>
          <path d={edge} fill={url("edge")} stroke="var(--glass-solid)" opacity=".83" />
          <path d={edge} fill="var(--bright)" opacity={part} />
          <path d={diamond} fill={url("glass")} stroke="var(--glass-solid)" strokeWidth="1.2" />
          <path d={diamond} fill="var(--bright)" opacity={part * .65} />
          {part > 0 && <path d="M-74 11L-6 47Q0 50 6 47L74 11" fill="none" stroke="var(--flare)" strokeWidth="2.8" pathLength="100" strokeDasharray={`${part * 100} 100`} />}
        </g>;
      })}
      <g className="orbit-die">
        <path d={edge} fill={url("core")} stroke="var(--ink)" />
        <path d={diamond} fill={url("metal")} stroke="var(--glass-solid)" strokeWidth="2.5" />
        <path d={diamond} transform="scale(.93)" fill="none" stroke="var(--bright)" strokeWidth=".75" />
        <use href={`#${id}-traces`} transform="translate(-10 12)" />
        <use href={`#${id}-traces`} transform="rotate(180) translate(-10 12)" />
        <g transform="translate(0 -8) scale(.64)">
          <path d={edge} fill="var(--ink)" />
          <path d={diamond} fill={url("core")} stroke="var(--glass-solid)" strokeWidth="2.4" />
          <text transform="matrix(.95 .5 -.95 .5 0 0)" y="14" textAnchor="middle" fill="var(--glass-solid)" fontSize="45" fontWeight="820">{String(number).padStart(2, "0")}</text>
        </g>
      </g>
      <g transform="rotate(-20) scale(1 .32)">
        <path d="M-126 0A126 126 0 0 0 126 0" fill="none" stroke="var(--bright)" strokeWidth="1.2" vectorEffect="non-scaling-stroke" />
        <path d="M-126 0A126 126 0 0 1 -82 -96M82 -96A126 126 0 0 1 126 0" fill="none" stroke="var(--bright)" opacity=".6" strokeDasharray="3 4" vectorEffect="non-scaling-stroke" />
        <path className="orbit-signal" d="M-126 0A126 126 0 0 0 126 0" fill="none" stroke="var(--ink)" strokeLinecap="round" strokeWidth="4" strokeDasharray="1 100" pathLength="100" vectorEffect="non-scaling-stroke" />
      </g>
      <circle cx="118" cy="-43" r="5" fill="var(--bright)" stroke="var(--glass-solid)" strokeWidth="2" />
      <circle cx="-118" cy="43" r="3" fill="var(--ink)" />
    </svg>
  );
});
