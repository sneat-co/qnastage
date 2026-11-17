import React from 'react';
import { AbsoluteFill } from 'remotion';
import { C } from './theme.js';
import {
  Art, Caption, EndCard, KineticHeadline,
  OnAirConversation, QuestionCard, RankedQuestionList, SafeArea, StatusBadge, mix, snap,
} from './components.jsx';
import { Backstage, liveCallerFrame, nextCallerFrame } from './backstage.jsx';
import { PanelMatch, QuestionToken } from './motion.jsx';
import { conversationFace } from './facial-cues.mjs';

const prompt = 'What would you do differently?';
export const firstQuestionFrame = { x: 858, y: 387.625, w: 808, h: 137, r: 23 };

export function FirstQuestion({ progress = 1, width = firstQuestionFrame.w }) {
  return <QuestionCard text={prompt} type="video" votes={8} width={width} progress={progress} />;
}
const center = { display: 'grid', placeItems: 'center' };

function IllustrationLabel({ light = false }) {
  return <Caption color={light ? '#fdeedc' : C.wine} style={{ position: 'absolute', right: 0, bottom: 0, fontSize: 17, letterSpacing: 2 }}>Illustrative sequence</Caption>;
}

export function Hook({ t, timing }) {
  const { scene } = timing;
  const enter = snap(t, 0.12, 0.4);
  return <>
    <AbsoluteFill><Art name="hero.png" position="center 61%" scale={1.03 + t * 0.016} /></AbsoluteFill>
    <AbsoluteFill style={{ background: 'linear-gradient(90deg,#211329ef 0%,#211329bc 32%,#21132933 61%,transparent 78%),linear-gradient(0deg,#2113296b,transparent 34%)' }} />
    <SafeArea>
      <div style={{ position: 'absolute', left: 0, top: 236 }}>
        <KineticHeadline progress={enter} size={119}>Your audience<br />has <em style={{ color: C.apricot }}>more to say.</em></KineticHeadline>
      </div>
      <div style={{ position: 'absolute', right: 305, top: 149, transform: `translate(${t * 7}px,${-t * 16}px) rotate(-12deg)`, opacity: snap(t, scene.ama - 0.65) * 0.9 }}>
        <QuestionToken size={143} style={{ filter: "drop-shadow(0 0 15px #ffd087bc)" }} />
      </div>
    </SafeArea>
  </>;
}

export function AMA({ t, timing }) {
  const { scene } = timing;
  const p = snap(t, scene.ama, 0.32);
  return <>
    <AbsoluteFill><Art name="hero.png" position="center 48%" scale={1.08 + (t - scene.ama) * 0.014} opacity={0.55} /></AbsoluteFill>
    <AbsoluteFill style={{ background: 'radial-gradient(ellipse at 50% 42%,#21132935,#211329bc 64%,#211329)' }} />
    <SafeArea style={center}>
      <div style={{ textAlign: 'center', marginTop: 155 }}>
        <Caption style={{ marginBottom: 22, opacity: p }}>Live AMA</Caption>
        <KineticHeadline progress={p} size={150}>Ask Me{' '}<em style={{ color: C.apricot, marginLeft: '0.06em' }}>Anything.</em></KineticHeadline>
      </div>
    </SafeArea>
  </>;
}

export function Questions({ t, timing, hideVideo = false }) {
  const { action, scene } = timing;
  const exitAudience = snap(t, scene.choose, 0.21);
  const enterHost = snap(t, scene.choose + 0.15, 0.32);
  const video = snap(t, scene.questions + 0.19, 0.46);
  const typed = snap(t, action.typed);
  const vote = snap(t, action.vote, 0.95);
  const pick = snap(t, action.pick);
  const ranked = snap(t, action.rank, 0.35);
  const drop = snap(t, action.typed, 0.33) * (1 - ranked);
  return <SafeArea style={{ display: 'grid', gridTemplateColumns: '630px 1fr', gap: 100, alignItems: 'center' }}>
    <div style={{ display: 'grid', alignSelf: 'center', opacity: snap(t, scene.questions + 0.43, 0.22) }}>
      <div style={{ gridArea: '1 / 1', opacity: 1 - exitAudience, transform: `translateY(${-32 * exitAudience}px)` }}>
        <Caption color={C.wine} style={{ marginBottom: 23 }}>Audience view</Caption>
        <KineticHeadline progress={snap(t, scene.questions + 0.28, 0.40)} color={C.dark} size={103}>
          Ask.<br /><em style={{ color: C.wine }}>Upvote.</em>
        </KineticHeadline>
      </div>
      <div style={{ gridArea: '1 / 1', opacity: enterHost, transform: `translateY(${32 * (1 - enterHost)}px)` }}>
        <Caption color={C.wine} style={{ marginBottom: 23 }}>Host view</Caption>
        <KineticHeadline color={C.dark} size={103}>You pick<br />what’s next.</KineticHeadline>
      </div>
    </div>
    <div style={{ position: 'relative', paddingTop: 12 }}>
      <div style={{ display: 'grid', marginBottom: 32 }}>
        <Caption color={C.wine} style={{ gridArea: '1 / 1', opacity: 1 - exitAudience }}>Questions for the show</Caption>
        <Caption color={C.wine} style={{ gridArea: '1 / 1', opacity: enterHost }}>Choose a question</Caption>
      </div>
      <RankedQuestionList items={[
        { id: 'text', y: mix(0, 166, ranked), text: 'How did you get started?', votes: 18, width: 808, progress: typed },
        ...(hideVideo ? [] : [{ id: 'video', y: 166 * drop, text: prompt, type: 'video', votes: Math.round(mix(8, 32, vote)), width: 808, progress: video, featured: pick, offsetX: 52 * (1 - video) }]),
      ]} />
      <div style={{ height: 58, marginTop: 15, opacity: pick }}>
        <StatusBadge live>✓ SELECTED BY HOST</StatusBadge>
      </div>
    </div>
    <IllustrationLabel />
  </SafeArea>;
}

export function Exchange({ t, timing }) {
  const { scene } = timing;
  const progress = snap(t, scene.exchange, 0.53);
  const chrome = snap(t, scene.exchange + 0.21, 0.32);
  return <>
    {progress < 1 && <Backstage t={t} timing={timing} hideCaller opacity={1 - progress} />}
    <SafeArea>
      <KineticHeadline progress={chrome} size={76}>
        One question.{' '}<em style={{ color: C.apricot, marginLeft: '0.06em' }}>A real exchange.</em>
      </KineticHeadline>
      {chrome > 0.6 && <IllustrationLabel light />}
    </SafeArea>
    <PanelMatch progress={progress} from={nextCallerFrame} to={liveCallerFrame}>
      <OnAirConversation t={t - scene.exchange} caption={prompt}
        fill cropProgress={progress} chrome={chrome} face={conversationFace(t, timing)} />
    </PanelMatch>
  </>;
}

export function Brand({ t, timing }) {
  const { scene, cue } = timing;
  const settle = snap(t, scene.brand, 0.54);
  const tagline = snap(t, cue('brand', 'now') - 0.18, 0.58);
  return <AbsoluteFill style={{ ...center, background: 'radial-gradient(ellipse at 50% 48%,#4e2b5b,#211329 71%)' }}>
    {settle < 1 && <div style={{ position: 'absolute', inset: 0, opacity: 1 - settle,
      transform: `scale(${mix(1, 0.34, settle)})` }}>
      <Exchange t={t} timing={timing} />
    </div>}
    <EndCard progress={1} tagline={tagline} elapsed={t - scene.brand} />
  </AbsoluteFill>;
}
