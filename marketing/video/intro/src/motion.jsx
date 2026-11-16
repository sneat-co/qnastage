import React, { useId } from 'react';
import { AbsoluteFill, Easing, interpolate, staticFile } from 'remotion';
import { C } from './theme.js';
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

export function PanelMatch({ progress, from, to, children }) {
  const lerp = (key) => mix(from[key], to[key], progress);
  return <div style={{ position: 'absolute', left: lerp('x'), top: lerp('y'), width: lerp('w'), height: lerp('h'),
    overflow: 'hidden', borderRadius: lerp('r') }}>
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
  const moving = mix(646, 585, open);
  const bottom = mix(423, 394, open);
  const stroke = mix(moving, 589, 1 - closed);
  return <g opacity={opacity}>
    <ellipse cx="600" cy="405" rx="60" ry="10" fill="#391f49" opacity=".28" />
    <path d={`M559 356 Q${(559 + stroke) / 2} ${mix(403, 369, open)} ${stroke} ${bottom - 37}`} fill="none"
      stroke="#462444" strokeWidth="7" strokeLinecap="round" />
    <path d={`M559 355 Q${(559 + stroke) / 2} ${mix(401, 367, open)} ${stroke} ${bottom - 38}`} fill="none"
      stroke="#ec9c6b" strokeWidth="2" strokeLinecap="round" />
    {[[559, 393], [moving, bottom]].map(([x, y], i) => <g key={i} transform={`translate(${x} ${y})`}>
      <ellipse cy="0" rx="13" ry="4" fill="#582e5b" />
      <path d="M0 0v-39" stroke="#5c365b" strokeWidth="6" strokeLinecap="round" />
      <path d="M1 0v-38" stroke="#f4b779" strokeWidth="1.6" strokeLinecap="round" />
      <circle cy="-40" r="5.3" fill="#ffcf86" stroke="#9a635c" strokeWidth="1.5" />
    </g>)}
  </g>;
}

export function WalkingSprite({ x, y, size, stride, lift, sprite = 'art/backstage-walker.png' }) {
  const id = useId();
  const image = () => <image href={staticFile(sprite)} x="-82" y="-232" width="171" height="257" />;
  return <g transform={`translate(${x} ${y}) scale(${size})`}>
    <defs>
      <filter id={`${id}-edge`} x="-10%" y="-10%" width="120%" height="120%">
        <feComponentTransfer><feFuncA type="linear" slope="1.19" intercept="-0.15" /></feComponentTransfer>
      </filter>
      <clipPath id={`${id}-body`}><path d="M-63-232H81V-92H-37V-79H-63Z" /></clipPath>
      <clipPath id={`${id}-left-leg`}><path d="M-59-101H17L8-70L-4-26L-8 9H-60Z" /></clipPath>
      <clipPath id={`${id}-right-leg`}><path d="M17-101H61V9H-8L-4-26L8-70Z" /></clipPath>
    </defs>
    <ellipse cy="-2" rx="29" ry="7" fill="#4c245c" opacity=".35" />
    <g transform={`translate(0 ${-lift * 4})`} filter={`url(#${id}-edge)`}>
      <g transform={`rotate(${-stride * 15},10,-99)`} clipPath={`url(#${id}-right-leg)`}>{image()}</g>
      <g transform={`rotate(${stride * 16},5,-99)`} clipPath={`url(#${id}-left-leg)`}>{image()}</g>
      <g clipPath={`url(#${id}-body)`}>{image()}</g>
    </g>
  </g>;
}
