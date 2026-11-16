import React from 'react';
import { AbsoluteFill, Audio, Sequence, staticFile, useCurrentFrame } from 'remotion';
import './fonts/fonts.css';
import { FPS, lines } from './clock.js';
import { SceneTransition, snap } from './components.jsx';
import { C, serif } from './theme.js';
import { AMA, Backstage, Brand, Exchange, Hook, Link, Questions, Request, Together } from './scenes.jsx';

const schedule = [
  [0, C.dark, Hook], [4, C.dark, AMA], [8, C.cream, Link],
  [14, '#f5e8f0', Questions], [25, C.dark, Request], [30, C.dark, Backstage],
  [36, C.dark, Exchange], [40, C.apricot, Together], [44, C.dark, Brand],
];

export function Film() {
  const t = useCurrentFrame() / FPS;
  const active = schedule.findLastIndex(([start]) => t >= start);
  return <AbsoluteFill style={{ background: C.dark, boxSizing: 'border-box' }}>
    <style>{`* { box-sizing: border-box; } em { font-family: ${serif}; font-weight: 400; letter-spacing: -0.025em; word-spacing: 0.06em; }`}</style>
    {schedule.slice(Math.max(0, active - 1), active + 1).map(([start, color, Scene], index, visible) => (
      <SceneTransition key={start} progress={index === 0 || visible.length === 1 ? 1 : snap(t, start, 0.21)} color={color}>
        <Scene t={t} />
      </SceneTransition>
    ))}
    <Audio src={staticFile('audio/score.mp3')} />
    {lines.map(({ id, at, clip }) => (
      <Sequence key={id} from={Math.round(at * FPS)} durationInFrames={Math.ceil((clip.length + 0.16) * FPS)}>
        <Audio src={staticFile(clip.file)} />
      </Sequence>
    ))}
  </AbsoluteFill>;
}
