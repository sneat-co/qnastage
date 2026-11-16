import React from 'react';
import { AbsoluteFill, Audio, Sequence, staticFile, useCurrentFrame } from 'remotion';
import './fonts/fonts.css';
import { buildTimeline, FPS } from './timeline.mjs';
import script from '../data/script.json';
import narration from './narration.json';
import { Backstage } from './backstage.jsx';
import { audienceFlyoutFrame, SharedStream } from './live-stream.jsx';
import { mix, snap } from './components.jsx';
import { C, serif } from './theme.js';
import { AMA, Brand, Exchange, Hook, Questions, Together } from './scenes.jsx';
import { IllustratedStage } from './illustrated-stage.jsx';
import { CardSweep, DirectionalReveal } from './motion.jsx';

export function Film({ audience = false }) {
  const timing = buildTimeline(script, narration, audience);
  const { lines, scene } = timing;
  const t = useCurrentFrame() / FPS;
  const schedule = [
    [scene.hook, C.dark, Hook, 'cut'],
    [scene.ama, C.dark, AMA, 'sweep'],
    [scene.stream, C.cream, SharedStream, 'cut'],
    [scene.questions, '#f5e8f0', Questions, 'page'],
    [scene.walk, C.dark, IllustratedStage, 'walk'],
    [scene.backstage, C.dark, Backstage, 'backstage'],
    [scene.exchange, C.dark, Exchange, 'cut'],
    [scene.together, C.apricot, Together, 'cut'],
    [scene.brand, C.dark, Brand, 'brand'],
  ];
  const index = schedule.findLastIndex(([start]) => t >= start);
  const [start, color, Scene, transition] = schedule[index];
  const cut = transition === 'cut';
  const progress = cut ? 1 : snap(t, start, 0.42);
  const Previous = index > 0 ? schedule[index - 1][2] : null;
  const flyout = audienceFlyoutFrame;
  const pageEdges = [flyout.y / 1080, (1920 - flyout.x - flyout.w) / 1920, (1080 - flyout.y - flyout.h) / 1080, flyout.x / 1920];
  const inset = pageEdges.map((edge) => `${mix(edge * 100, 0, progress)}%`).join(' ');
  const clips = {
    page: `inset(${inset} round ${mix(flyout.r, 0, progress)}px)`,
    walk: `circle(${mix(0, 120, progress)}% at 65% 38%)`,
    backstage: `circle(${mix(0, 118, progress)}% at 67% 23%)`,
    brand: `circle(${mix(0, 115, progress)}% at 49% 49%)`,
  };

  const picture = <AbsoluteFill style={{ background: color }}><Scene t={t} timing={timing} /></AbsoluteFill>;
  return <AbsoluteFill style={{ background: C.dark, boxSizing: 'border-box' }}>
    <style>{`* { box-sizing: border-box; } em { font-family: ${serif}; font-weight: 400; letter-spacing: -0.025em; word-spacing: 0.06em; }`}</style>
    {Previous && progress < 1 && <AbsoluteFill style={{ background: schedule[index - 1][1] }}><Previous t={t} timing={timing} /></AbsoluteFill>}
    {transition === 'sweep' && progress < 1 ? <DirectionalReveal progress={progress}>{picture}</DirectionalReveal>
      : <AbsoluteFill style={{ clipPath: progress < 1 ? clips[transition] : undefined }}>{picture}</AbsoluteFill>}
    <CardSweep t={t} start={scene.ama - 0.14} />
    <Audio src={staticFile(audience ? 'audio/score-ensemble.mp3' : 'audio/score.mp3')} />
    {lines.map(({ id, startFrame, frames, clip }) => (
      <Sequence key={id} from={startFrame} durationInFrames={frames}>
        <Audio src={staticFile(clip.file)} volume={id === 'audience' ? 0.86 : 1} />
      </Sequence>
    ))}
  </AbsoluteFill>;
}
