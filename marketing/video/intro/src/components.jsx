import React, { useId } from 'react';
import { AbsoluteFill, Easing, Img, interpolate, interpolateColors, staticFile } from 'remotion';
import { C, mono, sans, serif } from './theme.js';
import { PaintedPortrait } from './facial-portrait.jsx';

const smooth = Easing.bezier(0.22, 0.7, 0.25, 1);
export const snap = (time, start, length = 0.36) => interpolate(time, [start, start + length], [0, 1], {
  easing: smooth, extrapolateLeft: 'clamp', extrapolateRight: 'clamp',
});
export const mix = (a, b, p) => a + (b - a) * p;
export const Art = ({ name, scale = 1, position = 'center', opacity = 1 }) =>
  <Img src={staticFile(`art/${name}`)} style={{ width: '100%', height: '100%', objectFit: 'cover', objectPosition: position, transform: `scale(${scale})`, opacity }} />;

export function SceneTransition({ progress, color = C.dark, children }) {
  return <AbsoluteFill style={{ background: color, overflow: 'hidden', opacity: progress }}>{children}</AbsoluteFill>;
}

export function SafeArea({ children, style }) {
  return <AbsoluteFill style={{ inset: '88px 128px', width: 'auto', height: 'auto', ...style }}>{children}</AbsoluteFill>;
}

export function Caption({ children, color = C.apricot, style }) {
  return <div style={{ font: `700 25px/1.25 ${mono}`, letterSpacing: 4, textTransform: 'uppercase', color, ...style }}>{children}</div>;
}

export function KineticHeadline({ children, progress = 1, size = 100, color = C.cream, style }) {
  return <div style={{ font: `650 ${size}px/1.03 ${sans}`, letterSpacing: '-0.056em', color, opacity: progress,
    transform: `translateY(${mix(24, 0, progress)}px)`, ...style }}>{children}</div>;
}

export function BrandLockup({ size = 100, color = C.cream, accent = C.apricot, elapsed }) {
  const mark = 'QnAStage.tv';
  const icon = elapsed === undefined ? 1 : snap(elapsed, 0, 0.32);
  return <div style={{ display: 'flex', alignItems: 'center', gap: size * 0.23 }}>
    <Img src={staticFile('art/mark.svg')} style={{ width: size * 0.8, height: size * 0.8, opacity: icon }} />
    <div aria-label={mark} style={{ font: `650 ${size}px/1 ${sans}`, color, letterSpacing: '-0.07em' }}>
      {[...mark].map((letter, index) => <span key={index} aria-hidden="true"
        style={{ color: index >= 8 ? accent : color, opacity: elapsed === undefined ? 1 : snap(elapsed, 0.15 + 0.04 * index, 0.18) }}>{letter}</span>)}
    </div>
  </div>;
}

export function StatusBadge({ children, live = false }) {
  return <span style={{ display: 'inline-flex', alignItems: 'center', gap: 12, whiteSpace: 'nowrap', padding: '12px 18px',
    border: `1px solid ${live ? '#ffc78e66' : '#fff6e955'}`, borderRadius: 32, background: live ? C.apricot : C.dark,
    color: live ? C.dark : C.cream, font: `750 21px/1 ${mono}`, letterSpacing: 1 }}>
    <span style={{ width: 10, height: 10, background: live ? C.wine : C.lilac, borderRadius: '50%' }} />{children}
  </span>;
}

export function VoteCounter({ votes, active = false, progress = 1 }) {
  return <div style={{ minWidth: 101, textAlign: 'center', padding: '13px 14px', borderRadius: 20,
    background: interpolateColors(Number(active), [0, 1], ['#eee3f1', C.plum]),
    color: interpolateColors(Number(active), [0, 1], [C.plum, C.cream]), font: `700 27px/1 ${sans}`,
    transform: `scale(${mix(0.92, 1, progress)})` }}>↑ {votes}</div>;
}

export function QuestionCard({ text, type = 'text', votes, featured = false, width = 760, progress = 1, offsetX = 0 }) {
  return <div style={{ width, minHeight: 137, padding: '25px 31px', display: 'flex', alignItems: 'center', gap: 23,
    background: interpolateColors(Number(featured), [0, 1], [C.cream, '#ffe1b6']), color: C.dark, borderRadius: 23,
    border: `2px solid ${interpolateColors(Number(featured), [0, 1], ['#e1d0e6', C.apricot])}`, boxShadow: '0 18px 35px #21132924',
    opacity: progress, transform: `translate(${offsetX}px, ${mix(21, 0, progress)}px)` }}>
    <div style={{ width: 70, height: 70, flex: '0 0 auto', display: 'grid', placeItems: 'center', borderRadius: 13,
      background: type === 'video' ? C.plum : '#e5d2ef', color: type === 'video' ? C.apricot : C.plum, font: `700 31px ${sans}` }}>
      {type === 'video' ? '▶' : 'Aa'}
    </div>
    <div style={{ flex: 1 }}>
      <Caption color={C.wine} style={{ fontSize: 16, letterSpacing: 2, marginBottom: 8 }}>{type === 'video' ? 'Video question' : 'Typed question'}</Caption>
      <div style={{ font: `650 32px/1.12 ${sans}`, letterSpacing: -1 }}>{text}</div>
    </div>
    {votes !== undefined && <VoteCounter votes={votes} active={featured} progress={progress} />}
  </div>;
}

export function RankedQuestionList({ items, style }) {
  return <div style={{ position: 'relative', height: 307, ...style }}>
    {items.map(({ id, y, ...item }) => <div key={id} style={{ position: 'absolute', top: y, left: 0 }}><QuestionCard {...item} /></div>)}
  </div>;
}

export function StreamFrame({ children, label, live = false, style }) {
  return <div style={{ position: 'relative', overflow: 'hidden', borderRadius: 25, background: C.plum, border: '2px solid #f8e0ff40', ...style }}>
    {children}
    {label && <div style={{ position: 'absolute', left: 24, top: 23 }}><StatusBadge live={live}>{label}</StatusBadge></div>}
  </div>;
}

function Portrait({ person, t, callerWoman }) {
  const gradient = useId();
  const host = person === 'host';
  const tilt = Math.sin(t * (host ? 2.1 : 1.8)) * 2;
  return <svg viewBox="0 0 500 360" width="100%" height="100%" role="presentation">
    <defs>
      <radialGradient id={gradient} cx={host ? '48%' : '70%'} cy="25%" r="75%">
        <stop stopColor={host ? '#ae728c' : '#84669d'} /><stop offset="1" stopColor="#372049" />
      </radialGradient>
    </defs>
    <rect width="500" height="360" fill={`url(#${gradient})`} />
    <circle cx={host ? 287 : 230} cy="128" r="103" fill={host ? '#f9c5a2' : '#bba0e4'} opacity=".21" />
    <path d="M0 304Q105 222 223 317T500 292V360H0Z" fill="#301d49" opacity=".58" />
    <g transform={`rotate(${tilt} 250 255)`}>
      <path d="M94 360q12-93 103-104l104-2q85 20 105 106" fill={host ? '#492342' : '#684477'} stroke="#edbe9b" strokeOpacity=".35" strokeWidth="4" />
      {host ? <>
        <path d="M190 229q-30-70 12-105 38-35 90-9 45 24 34 96l-27 70-111 10Z" fill="#24182e" />
        <path d="M224 228v39q36 29 64-7l-3-45" fill="#9c5874" />
        <path d="M211 156q11-32 57-27 40 12 37 54-5 54-53 60-35-8-41-48Z" fill="#c68986" />
        <path d="M203 165q16 6 52-33 19 20 49 24l-5-28-53-19-43 20Z" fill="#2f1a32" />
        <path d="M218 209q-33 36-22 73l20 6 13-62m67-27q8 38 29 66l-25 14-18-44" fill="#2f1a32" />
      </> : callerWoman ? <>
        <path d="M222 226v39q33 29 63-8l-5-42" fill="#955570" />
        <path d="M210 150q20-35 64-22 35 10 34 54-7 47-54 58-40-10-44-49Z" fill="#ad7284" />
        <path d="M202 169q-11-20 9-43 31-43 74-13 34 19 23 55-25-6-44-32-17 23-62 33Z" fill="#321c35" />
        <circle cx="206" cy="128" r="28" fill="#321c35" stroke="#db996f" strokeWidth="2" />
        <circle cx="195" cy="146" r="17" fill="#321c35" />
        <path d="M190 137q44-39 92-6" fill="none" stroke="#d9a2aa" strokeWidth="2" opacity=".56" />
      </> : <>
        <path d="M227 230v36q36 28 62-7l-6-42" fill="#86516b" />
        <path d="M205 161q21-61 79-30 30 17 25 58-7 52-54 58-43-8-50-56Z" fill="#ae7180" />
        <path d="M196 176q-14-27 7-50 23-33 68-22 44 12 43 47l-33-15-19 6-20-3-17 18-10 29Z" fill="#24182f" />
        <path d="M210 168q-1-63 51-64 52 3 51 57" fill="none" stroke="#e1b4ce" strokeWidth="6" />
        <rect x="204" y="160" width="12" height="28" rx="5" fill="#e1b4ce" />
        <rect x="306" y="153" width="12" height="29" rx="5" fill="#e1b4ce" />
      </>}
      <path d="M235 183l7-1m35 0h7m-34 31q11 5 23-2" fill="none" stroke="#381f3b" strokeWidth="3" strokeLinecap="round" />
    </g>
    {host && <g transform="rotate(18 350 260)"><path d="M350 370v-91" stroke="#291a37" strokeWidth="13" /><rect x="331" y="245" width="38" height="63" rx="19" fill="#25162e" stroke="#e1b298" strokeWidth="2" /></g>}
  </svg>;
}

export function BackstageSeat({ t, live = false }) {
  return <StreamFrame label={live ? "ON AIR" : "OFF AIR"} live={live} style={{ width: 600, height: 420 }}>
    <Art name="backstage.webp" scale={1.07 + t * 0.003} position="center 58%" />
    <div style={{ position: 'absolute', inset: 0, background: 'linear-gradient(135deg,#24142a88,transparent 50%,#24142a55)' }} />
  </StreamFrame>;
}

export function OnAirSplit({ t, title = 'CALLER · ON AIR', callerWoman = false, activeSpeaker }) {
  const speaker = activeSpeaker === undefined ? (Math.floor(t / 1.28) % 2 === 0 ? 'host' : 'caller') : activeSpeaker;
  return <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 20 }}>
    {['host', 'caller'].map((person) => {
      const active = person === speaker;
      return <StreamFrame key={person} style={{ height: 429, borderColor: active ? C.apricot : '#f8e0ff40',
        boxShadow: active ? '0 0 20px #ffc78e35' : 'none' }} label={person === 'host' ? 'HOST' : title} live={person === 'caller'}>
        <Portrait person={person} t={t} callerWoman={callerWoman} />
        <div style={{ display: 'flex', alignItems: 'center', gap: 5, position: 'absolute', bottom: 22, right: 25,
          height: 31, opacity: active ? 0.95 : 0.28 }}>
          {Array.from({ length: 7 }, (_, i) => <span key={i} style={{ width: 4, borderRadius: 3, background: C.apricot,
            height: active ? 7 + 20 * Math.abs(Math.sin(t * 9 + i * 0.6)) : 5 }} />)}
        </div>
      </StreamFrame>;
    })}
  </div>;
}

export function EndCard({ progress, tagline = progress, elapsed }) {
  return <div style={{ display: 'grid', justifyItems: 'center', gap: 38, opacity: progress, transform: `translateY(${mix(12, 0, progress)}px)` }}>
    <BrandLockup size={171} elapsed={elapsed} />
    <div style={{ textAlign: 'center', font: `italic 57px/1.04 ${serif}`, color: C.lilac, opacity: tagline }}>Now you can make the show <span style={{ color: C.apricot }}>together.</span></div>
  </div>;
}

export function CallerPortrait({ t, progress = 0, asset = 'art/on-air-caller.png', mouth }) {
  const width = `${mix(100, 107, progress)}%`;
  const left = `${mix(0, -7, progress)}%`;
  const top = `${mix(49, 27, progress)}%`;
  if (mouth && asset === 'art/on-air-caller.png') {
    const framing = `${mix(49, 10, progress)}%`;
    return <PaintedPortrait asset={asset} mouth={mouth} layoutProgress={progress} style={{
      display: 'block', position: 'absolute', width, height: 'auto', left, top: framing,
      transform: `translateY(-${framing}) scale(${1 + 0.013 * progress})`,
    }} />;
  }
  const drift = Math.sin(t * 0.85) * 2 * progress;
  return <Img src={staticFile(asset)} style={{
    position: 'absolute', width, height: '100%', left,
    objectFit: 'cover', objectPosition: `center ${top}`,
    transform: `translateY(${drift}px) scale(${1 + 0.013 * progress})`,
  }} />;
}

export function OnAirConversation({
  t, caption, caller = 'art/on-air-caller.png', guest = 'art/on-air-guest.png', fill = false,
  cropProgress = 1, chrome = 1, face,
}) {
  return <StreamFrame style={{ height: fill ? '100%' : 692, borderRadius: fill ? 0 : 25 }}>
    <CallerPortrait t={t} progress={cropProgress} asset={caller} mouth={face?.caller} />
    <AbsoluteFill style={{ opacity: chrome }}>
      <div style={{ position: 'absolute', top: 23, left: 24 }}><StatusBadge live>CALLER · ON AIR</StatusBadge></div>
      <div style={{ position: 'absolute', right: 32, top: 31, width: '36.8%', aspectRatio: '16 / 9', overflow: 'hidden',
        borderRadius: 17, border: '2px solid #ffe4bf9c', background: C.plum, boxShadow: '0 10px 30px #21132970' }}>
        {face?.listener && guest === 'art/on-air-guest.png'
          ? <PaintedPortrait asset={guest} listener={face.listener} style={{ width: '100%', height: '100%', display: 'block' }} />
          : <Img src={staticFile(guest)} style={{ width: '100%', height: '100%', objectFit: 'cover' }} />}
      </div>
      {caption && <div style={{
        position: 'absolute', bottom: 0, left: 0, right: 0,
        background: 'linear-gradient(transparent,#211329eb)', color: C.cream,
        padding: '77px 38px 31px', font: `580 48px/1.15 ${sans}`, letterSpacing: '-0.03em',
      }}>{caption}</div>}
    </AbsoluteFill>
  </StreamFrame>;
}
