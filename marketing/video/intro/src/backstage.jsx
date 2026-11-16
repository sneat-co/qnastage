import React from 'react';
import { AbsoluteFill, Img, staticFile } from 'remotion';
import { CallerPortrait, Caption, KineticHeadline, SafeArea, StatusBadge, snap } from './components.jsx';
import { C, sans, mono } from './theme.js';

export const nextCallerFrame = { x: 128, y: 318, w: 612, h: 345, r: 24 };
export const liveCallerFrame = { x: 128, y: 193, w: 1664, h: 692, r: 25 };

const tileStyle = { position: 'relative', overflow: 'hidden', borderRadius: 24, border: '1px solid #d9c4ff4d', background: '#40284a' };
const body = { font: `550 31px/1.28 ${sans}`, color: C.cream };
const small = { fontSize: 19, letterSpacing: 2 };

function Meter({ t, color = C.apricot, active = false }) {
  return <div style={{ display: 'flex', alignItems: 'center', gap: 5, height: 25 }}>
    {Array.from({ length: 7 }, (_, index) => <span key={index} style={{
      display: 'block', height: active ? 5 + Math.abs(Math.sin(t * 10 + index * 0.87)) * 18 : 4,
      width: 4, borderRadius: 2, background: color, opacity: active ? 0.9 : 0.5,
    }} />)}
  </div>;
}

function Check({ title, t, cue, delay }) {
  const active = t >= cue && t < cue + delay;
  const ready = t >= cue + delay;
  return <div style={{ ...body, flex: 1, padding: '18px 22px', borderRadius: 14, background: '#503456',
    display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, opacity: t >= cue - 0.3 ? 1 : 0.56 }}>
    <span>{title}</span>
    {ready ? <span style={{ color: '#f6d49e', font: `700 21px ${mono}` }}>✓ READY</span>
      : active && title === 'Microphone' ? <Meter t={t} active /> : <span style={{ color: C.lilac, font: `600 18px ${mono}` }}>{active ? 'CHECKING' : 'TO CHECK'}</span>}
  </div>;
}

function AwaitingTile({ number, person }) {
  return <div style={{ ...tileStyle, height: 143, flex: '1 1 0' }}>
    <svg width="100%" height="100%" viewBox="0 0 270 143" aria-hidden="true" preserveAspectRatio="xMidYMid slice">
      <rect width="270" height="143" fill={person === 'one' ? '#5c3f68' : '#473454'} />
      <circle cx="162" cy="49" r={person === 'one' ? 28 : 26} fill={person === 'one' ? '#a57591' : '#9d739b'} opacity=".7" />
      <path d="M101 143q8-62 60-61 53 4 69 61" fill={person === 'one' ? '#ae71817c' : '#b5839471'} />
    </svg>
    <div style={{ position: 'absolute', left: 18, bottom: 16 }}><Caption color={C.cream} style={small}>{number} · WAITING</Caption></div>
  </div>;
}

export function Backstage({ t, timing, hideCaller = false, opacity = 1, callerAsset }) {
  const { action, scene } = timing;
  const entered = snap(t, scene.backstage, 0.34);
  const briefing = snap(t, action.briefing - 0.17, 0.35);
  const bringing = t >= action.bring;
  return <AbsoluteFill style={{ background: 'radial-gradient(at 58% 12%,#4b2b54,#211329 82%)', opacity }}>
    <SafeArea>
      <div><StatusBadge>BACKSTAGE · OFF AIR</StatusBadge></div>
      <KineticHeadline size={89} progress={entered} style={{ marginTop: 23 }}>Get ready <em style={{ color: C.apricot }}>off air.</em></KineticHeadline>
      <Caption style={{ position: 'absolute', left: 0, top: 188 }}>Ready queue</Caption>
      <div style={{ position: 'absolute', left: 0, right: 1027, top: 598, display: 'flex', gap: 16 }}>
        <AwaitingTile number="02" person="one" /><AwaitingTile number="03" person="two" />
      </div>
      <div style={{ position: 'absolute', left: 669, top: 230, width: 995, opacity: entered }}>
        <Caption style={{ marginBottom: 14 }}>Caller checks</Caption>
        <div style={{ display: 'flex', gap: 16 }}>
          <Check title="Microphone" t={t} cue={action.mic} delay={0.43} />
          <Check title="Camera" t={t} cue={action.camera} delay={0.35} />
        </div>
        <div style={{ ...tileStyle, display: 'flex', height: 237, marginTop: 20, alignItems: 'stretch', opacity: 0.57 + briefing * 0.43 }}>
          <Img src={staticFile('art/on-air-cohost.png')} style={{ width: '42%', height: '100%', objectFit: 'cover', objectPosition: 'center' }} />
          <div style={{ padding: 24, display: 'flex', flex: 1, flexDirection: 'column', justifyContent: 'center', gap: 14 }}>
            <Caption style={small}>Co-host briefing</Caption>
            <div style={body}>Review the format and the question.</div>
            <Meter t={t} active={t >= action.briefing && !bringing} />
          </div>
        </div>
        <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: 25 }}>
          <StatusBadge live={bringing}>{bringing ? 'HOST · BRING ON AIR' : 'HOST CONTROLS GOING LIVE'}</StatusBadge>
        </div>
      </div>
      <Caption style={{ position: 'absolute', right: 0, bottom: 0, ...small, color: C.cream }}>Illustrative sequence</Caption>
    </SafeArea>
    {!hideCaller && <div style={{ ...tileStyle, position: 'absolute', left: nextCallerFrame.x, top: nextCallerFrame.y,
      width: nextCallerFrame.w, height: nextCallerFrame.h, borderColor: '#ffcc91bd' }}>
      <CallerPortrait t={t} asset={callerAsset} />
      <div style={{ position: 'absolute', left: 18, top: 17 }}><StatusBadge live>01 · UP NEXT</StatusBadge></div>
      <div style={{ position: 'absolute', bottom: 0, left: 0, right: 0, padding: '28px 20px 18px',
        ...body, background: 'linear-gradient(transparent,#211329bb)' }}>Caller agrees · Private preview</div>
    </div>}
  </AbsoluteFill>;
}
