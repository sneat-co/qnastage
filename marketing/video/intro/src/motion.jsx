import React, { useId } from 'react';
import { AbsoluteFill, Easing, interpolate, staticFile } from 'remotion';
import { kneeFor } from './gait.js';
import { mix, snap } from './components.jsx';

const clamped = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' };
const ramp = (t, a, b) => interpolate(t, [a, b], [0, 1], clamped);

export function QuestionToken({ size = 66, style }) {
  return <svg viewBox="0 0 66 48" width={size} height={size * 48 / 66} role="presentation" style={style}>
    <rect x="1" y="1" width="64" height="46" rx="7" fill="#ffdb96" stroke="#fff0b1" strokeWidth="2" />
    <path d="M11 14q4-4 8 0t8 0t8 0M11 23q4-4 8 0t8 0t8 0M11 32q4-4 8 0t8 0" fill="none"
      stroke="#643351" strokeWidth="2.4" strokeLinecap="round" />
    <path d="m39 20 9-10 9 10h-6v14h-6V20z" fill="#653454" />
  </svg>;
}

export function CardSweep({ t, start, length = 0.45 }) {
  const p = snap(t, start, length);
  if (p === 0 || p === 1) return null;
  const x = mix(1730, -540, p);
  const y = mix(680, 280, p);
  return <AbsoluteFill style={{ pointerEvents: 'none' }}>
    <div style={{ position: 'absolute', left: x, top: y, transform: `translate(-50%,-50%) rotate(${mix(-22, 11, p)}deg) scale(${mix(0.66, 2.5, p)})`,
      filter: 'drop-shadow(0 0 21px #ffcb727a)', opacity: Math.min(1, p * 12, (1 - p) * 10) }}>
      <QuestionToken size={430} />
    </div>
  </AbsoluteFill>;
}

export function DirectionalReveal({ progress, fromRight = true, children }) {
  const hidden = `${(1 - progress) * 100}%`;
  return <AbsoluteFill style={{ clipPath: fromRight ? `inset(0 0 0 ${hidden})` : `inset(0 ${hidden} 0 0)`, overflow: 'hidden' }}>
    {children}
  </AbsoluteFill>;
}

export function PanelMatch({ progress, from, to, children, style }) {
  const lerp = (key) => mix(from[key], to[key], progress);
  return <div style={{ position: 'absolute', left: lerp('x'), top: lerp('y'), width: lerp('w'), height: lerp('h'),
    overflow: 'hidden', borderRadius: lerp('r'), ...style }}>
    {children}
  </div>;
}

export function QuestionHandoff({ t, start, end, from, to, arch = 72, scale = 1 }) {
  const glow = useId();
  const p = ramp(t, start, end);
  const eased = Easing.inOut(Easing.sin)(p);
  const x = mix(from.x, to.x, eased);
  const y = mix(from.y, to.y, eased) - arch * Math.sin(Math.PI * p);
  const trail = Math.sin(Math.PI * p);
  const angle = mix(-17, 12, eased) + 19 * trail;
  return <g transform={`translate(${x} ${y}) rotate(${angle}) scale(${scale})`}>
    <defs><radialGradient id={glow}><stop stopColor="#ffe19b" stopOpacity=".58" /><stop offset="1" stopColor="#ffe19b" stopOpacity="0" /></radialGradient></defs>
    <ellipse cx="-8" cy="0" rx={47 + 24 * trail} ry="39" fill={`url(#${glow})`} />
    {trail > 0 && <path d="M-31 10q-21 7-42 9m46-13q-12 0-24 1" fill="none" stroke="#ffda91" strokeWidth="2.5"
      strokeLinecap="round" opacity={0.72 * trail} />}
    <g transform="translate(-25 -18)"><QuestionToken size={50} /></g>
  </g>;
}

export function VelvetBarrier({ closed = 1, open = 0, opacity = 1 }) {
  const hinge = { x: 638, y: 429 };
  const arm = { x: 552 - hinge.x, y: 386 - hinge.y };
  const angle = open * Math.PI / 2;
  const tip = {
    x: hinge.x + arm.x * Math.cos(angle) - arm.y * Math.sin(angle),
    y: hinge.y + arm.x * Math.sin(angle) + arm.y * Math.cos(angle),
  };
  const center = { x: (tip.x + hinge.x) / 2, y: (tip.y + hinge.y) / 2 };
  const length = Math.hypot(arm.x, arm.y);
  const shadowAngle = Math.atan2(tip.y - hinge.y, tip.x - hinge.x) * 180 / Math.PI;
  const rope = (offset) => `M${tip.x} ${tip.y - 40 + offset} Q${(tip.x + hinge.x) / 2} ${(tip.y + hinge.y) / 2 - 40 + 11 + offset} ${hinge.x} ${hinge.y - 40 + offset}`;
  return <g opacity={opacity}>
    <ellipse cx={center.x} cy={center.y} rx={length / 2 + 5} ry="8" fill="#391f49" opacity=".28"
      transform={`rotate(${shadowAngle} ${center.x} ${center.y})`} />
    <path d={rope(0)} fill="none" stroke="#462444" strokeWidth="7" strokeLinecap="round" opacity={closed} />
    <path d={rope(-1.6)} fill="none" stroke="#ec9c6b" strokeWidth="2" strokeLinecap="round" opacity={closed} />
    {[tip, hinge].map(({ x, y }, i) => <g key={i} transform={`translate(${x} ${y})`}>
      <ellipse cy="0" rx="13" ry="4" fill="#582e5b" />
      <path d="M0 0v-39" stroke="#5c365b" strokeWidth="6" strokeLinecap="round" />
      <path d="M1 0v-38" stroke="#f4b779" strokeWidth="1.6" strokeLinecap="round" />
      <circle cy="-40" r="5.3" fill="#ffcf86" stroke="#9a635c" strokeWidth="1.5" />
    </g>)}
  </g>;
}

const source = {
  hip: { x: 10, y: -94 }, knee: { x: -11, y: -53 },
  ankle: { x: -28, y: -15 }, sole: { x: -28, y: -1 },
};

function fitBone(from, to, a, b) {
  const original = Math.atan2(to.y - from.y, to.x - from.x);
  const next = Math.atan2(b.y - a.y, b.x - a.x);
  const ratio = Math.hypot(b.x - a.x, b.y - a.y) / Math.hypot(to.x - from.x, to.y - from.y);
  return `translate(${a.x} ${a.y}) rotate(${next * 180 / Math.PI}) scale(${ratio} 1) rotate(${-original * 180 / Math.PI}) translate(${-from.x} ${-from.y})`;
}

export function WalkingSprite({ pose, sprite = 'art/backstage-walker.png' }) {
  const id = useId();
  const { hip, feet, size, tilt } = pose;
  const image = () => <image href={staticFile(sprite)} x="-82" y="-232" width="171" height="257" />;
  const piece = (name, transform) => <g transform={transform}><g clipPath={`url(#${id}-${name})`}>{image()}</g></g>;
  return <g transform={`translate(${hip.x} ${hip.y}) scale(${size})`}>
    <defs>
      <filter id={`${id}-edge`} x="-20%" y="-20%" width="140%" height="140%">
        <feComponentTransfer><feFuncA type="linear" slope="1.19" intercept="-0.15" /></feComponentTransfer>
      </filter>
      <clipPath id={`${id}-body`}><path d="M-63-232H81V-100H30L17-87H-19L-36-94V-74H-63Z" /></clipPath>
      <clipPath id={`${id}-thigh`}><path d="M-26-107H25L16-80L2-47L-28-52L-33-81Z" /></clipPath>
      <clipPath id={`${id}-shin`}><path d="M-29-59L8-60L-5-21L-23-14L-42-20L-53-23Z" /></clipPath>
      <clipPath id={`${id}-shoe`}><path d="M-36-26L-15-20L-11 7H-49L-45-18Z" /></clipPath>
    </defs>
    {feet.map(({ x, y }, index) => <ellipse key={index} cx={(x - hip.x) / size} cy={(y - hip.y) / size} rx="13" ry="3.5" fill="#4c245c" opacity=".24" />)}
    <g filter={`url(#${id}-edge)`}>
      {feet.map(({ x, y, pitch }, index) => {
        const joint = { x: index === 0 ? 8 : 3, y: 0 };
        const sole = { x: (x - hip.x) / size, y: (y - hip.y) / size };
        const rad = pitch * Math.PI / 180;
        const ankle = { x: sole.x + 14 * Math.sin(rad), y: sole.y - 14 * Math.cos(rad) };
        const knee = kneeFor(joint, ankle, 43, 45);
        return <g key={index} style={index === 0 ? { filter: 'brightness(0.83)' } : undefined}>
          {piece('shoe', `translate(${sole.x} ${sole.y}) rotate(${pitch}) translate(${-source.sole.x} ${-source.sole.y})`)}
          {piece('shin', fitBone(source.knee, source.ankle, knee, ankle))}
          {piece('thigh', fitBone(source.hip, source.knee, joint, knee))}
        </g>;
      })}
      {piece('body', `rotate(${tilt}) translate(${-source.hip.x} ${-source.hip.y})`)}
    </g>
  </g>;
}
