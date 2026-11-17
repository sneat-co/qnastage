import React from 'react';
import { AbsoluteFill, Audio, Easing, Sequence, interpolate, interpolateColors, staticFile, useCurrentFrame } from 'remotion';
import './fonts/fonts.css';
import { buildTimeline, FPS } from './timeline.mjs';
import script from '../data/script.json';
import narration from './narration.json';
import { Backstage } from './backstage.jsx';
import { AudienceInvite, AudienceLinkControl, audienceFlyoutFrame, audienceLinkFrame, SharedStream } from './live-stream.jsx';
import { mix, snap } from './components.jsx';
import { C, serif } from './theme.js';
import { AMA, Brand, Exchange, FirstQuestion, Hook, Questions, firstQuestionFrame } from './scenes.jsx';
import { IllustratedStage } from './illustrated-stage.jsx';
import { CardSweep, DirectionalReveal, PanelMatch } from './motion.jsx';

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
    [scene.brand, C.dark, Brand, 'cut'],
  ];
  const index = schedule.findLastIndex(([start]) => t >= start);
  const [start, color, Scene, transition] = schedule[index];
  const cut = transition === 'cut';
  const pageProgress = interpolate(t, [start, start + 0.66], [0, 1], {
    easing: Easing.inOut(Easing.cubic), extrapolateLeft: 'clamp', extrapolateRight: 'clamp',
  });
  const progress = cut ? 1 : transition === 'page' ? pageProgress : snap(t, start, 0.42);
  const Previous = index > 0 ? schedule[index - 1][2] : null;
  const page = transition === 'page' && progress < 1;
  const invite = 1 - snap(t, scene.questions + 0.07, 0.23);
  const audienceContent = snap(t, scene.questions + 0.31, 0.33);
  const linkCopy = 1 - snap(t, scene.questions + 0.10, 0.15);
  const questionCopy = snap(t, scene.questions + 0.24, 0.34);
  const clips = {
    walk: `circle(${mix(0, 120, progress)}% at 65% 38%)`,
    backstage: `circle(${mix(0, 118, progress)}% at 67% 23%)`,
  };

  const picture = <AbsoluteFill style={{ background: color }}><Scene t={t} timing={timing} /></AbsoluteFill>;
  return <AbsoluteFill style={{ background: C.dark, boxSizing: 'border-box' }}>
    <style>{`* { box-sizing: border-box; } em { font-family: ${serif}; font-weight: 400; letter-spacing: -0.025em; word-spacing: 0.06em; }`}</style>
    {page ? <AbsoluteFill style={{ background: C.cream }}>
      <AbsoluteFill style={{ background: C.cream, opacity: 1 - snap(t, start + 0.13, 0.48) }}>
        <SharedStream t={t} timing={timing} hideFlyout headingOpacity={1 - snap(t, start, 0.16)} />
      </AbsoluteFill>
      <PanelMatch progress={progress} from={audienceFlyoutFrame} to={{ x: 0, y: 0, w: 1920, h: 1080, r: 0 }}
        style={{ background: interpolateColors(progress, [0, 1], ['#e9d9f3', color]),
          boxShadow: `inset 0 0 0 2px rgba(189,154,198,${1 - progress})` }}>
        <div style={{ opacity: invite, transform: `translateY(${-34 * progress}px)` }}><AudienceInvite inPanel /></div>
      </PanelMatch>
      <AbsoluteFill style={{ opacity: audienceContent }}><Questions t={t} timing={timing} hideVideo /></AbsoluteFill>
      <PanelMatch progress={progress} from={audienceLinkFrame} to={firstQuestionFrame}
        style={{ background: C.cream, boxShadow: `0 18px 35px rgba(33,19,41,${0.14 * progress})` }}>
        <AbsoluteFill style={{ opacity: linkCopy }}><AudienceLinkControl /></AbsoluteFill>
        <AbsoluteFill style={{ opacity: questionCopy }}><FirstQuestion width="100%" /></AbsoluteFill>
      </PanelMatch>
    </AbsoluteFill> : <>
      {Previous && progress < 1 && <AbsoluteFill style={{ background: schedule[index - 1][1] }}><Previous t={t} timing={timing} /></AbsoluteFill>}
      {transition === 'sweep' && progress < 1 ? <DirectionalReveal progress={progress}>{picture}</DirectionalReveal>
        : <AbsoluteFill style={{ clipPath: progress < 1 ? clips[transition] : undefined }}>{picture}</AbsoluteFill>}
    </>}
    <CardSweep t={t} start={scene.ama - 0.14} />
    <Audio src={staticFile(audience ? 'audio/score-ensemble.mp3' : 'audio/score.mp3')} />
    {lines.map(({ id, startFrame, frames, clip }) => (
      <Sequence key={id} from={startFrame} durationInFrames={frames}>
        <Audio src={staticFile(clip.file)} volume={id === 'audience' ? 0.86 : 1} />
      </Sequence>
    ))}
  </AbsoluteFill>;
}
