import React from 'react';
import { AbsoluteFill } from 'remotion';
import { C, mono, sans } from './theme.js';
import {
  Art, BrandLockup, Caption, EndCard, KineticHeadline,
  OnAirSplit, QuestionCard, RankedQuestionList, SafeArea, StatusBadge, mix, snap,
} from './components.jsx';
import { PanelMatch, QuestionToken } from './motion.jsx';

const prompt = 'What would you do differently?';
const center = { display: 'grid', placeItems: 'center' };
const copy = { font: `550 38px/1.35 ${sans}`, letterSpacing: -1.4 };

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

export function Link({ t, timing }) {
  const { action, scene } = timing;
  const shrink = snap(t, scene.stream, 0.46);
  const leaveTitle = snap(t, scene.stream, 0.23);
  const show = snap(t, action.streamLink, 0.43);
  return <>
    <SafeArea>
      <Caption color={C.wine}>For your next stream</Caption>
      <KineticHeadline progress={snap(t, scene.stream + 0.16)} color={C.dark} size={106} style={{ marginTop: 24 }}>Share one link.</KineticHeadline>
      <div style={{ position: 'absolute', left: 778, top: 473, width: 105 }}>
        <svg viewBox="0 0 105 44" width="105"><path d="M12 22H91m-12-11 12 11-12 11" stroke={C.wine} strokeWidth="3"
          fill="none" strokeLinecap="round" strokeLinejoin="round" pathLength="1" strokeDasharray="1" strokeDashoffset={1 - show} /></svg>
      </div>
      <div style={{ position: 'absolute', left: 883, top: 254, width: 781, height: 450, background: '#e9d9f3', border: '2px solid #bb9bc9',
        borderRadius: 24, padding: 37, opacity: show, transform: `translateX(${mix(33, 0, show)}px)` }}>
        <BrandLockup size={47} color={C.dark} accent={C.wine} />
        <div style={{ ...copy, color: C.dark, margin: '42px 0 29px' }}>Your audience question page</div>
        <Caption color={C.wine} style={{ fontSize: 18, marginBottom: 10, letterSpacing: 2 }}>Example link</Caption>
        <div style={{ font: `30px/1.1 ${mono}`, color: C.dark, background: C.cream, borderRadius: 12, padding: 25 }}>askstage.tv/your-show</div>
        <div style={{ marginTop: 16, display: 'flex', alignItems: 'center', gap: 13, color: C.plum, font: `600 21px/1 ${sans}` }}>
          <QuestionToken size={42} /> Audience questions
        </div>
      </div>
      <IllustrationLabel />
    </SafeArea>
    <PanelMatch progress={shrink} from={{ x: 0, y: 0, w: 1920, h: 1080, r: 0 }} to={{ x: 128, y: 342, w: 778, h: 450, r: 25 }}>
      <Art name="hero.png" position="center 48%" scale={1.12 - shrink * 0.06} opacity={mix(0.55, 1, shrink)} />
      <AbsoluteFill style={{ opacity: 1 - shrink, background: 'radial-gradient(ellipse at 50% 42%,#21132935,#211329bc 64%,#211329)' }} />
      {leaveTitle < 1 && <AbsoluteFill style={{ ...center, opacity: 1 - leaveTitle }}>
        <div style={{ textAlign: 'center', marginTop: 155, transform: `scale(${1 - shrink * 0.49})` }}>
          <Caption style={{ marginBottom: 22 }}>Live AMA</Caption>
          <KineticHeadline size={150}>Ask Me{' '}<em style={{ color: C.apricot, marginLeft: '0.06em' }}>Anything.</em></KineticHeadline>
        </div>
      </AbsoluteFill>}
      <AbsoluteFill style={{ background: 'linear-gradient(0deg,#211329d8,transparent 50%)' }} />
      <div style={{ position: 'absolute', left: 24, top: 23, opacity: shrink }}><StatusBadge live>LIVE ON YOUR CHANNEL</StatusBadge></div>
      <div style={{ position: 'absolute', bottom: 28, left: 28, ...copy, color: C.cream, opacity: shrink }}>Your live stream</div>
    </PanelMatch>
  </>;
}

export function Questions({ t, timing }) {
  const { action, scene } = timing;
  const choosing = t >= scene.choose;
  const video = snap(t, scene.questions - 0.03, 0.36);
  const typed = snap(t, action.typed);
  const vote = snap(t, action.vote, 0.95);
  const pick = snap(t, action.pick);
  const ranked = snap(t, action.rank, 0.35);
  const drop = snap(t, action.typed, 0.33) * (1 - ranked);
  return <SafeArea style={{ display: 'grid', gridTemplateColumns: '630px 1fr', gap: 100, alignItems: 'center' }}>
    <div style={{ alignSelf: 'center' }}>
      <Caption color={C.wine} style={{ marginBottom: 23 }}>{choosing ? 'Host view' : 'Audience view'}</Caption>
      <KineticHeadline progress={snap(t, choosing ? scene.choose : scene.questions + 0.18)} color={C.dark} size={103}>
        {choosing ? <>You pick<br />what’s next.</> : <>Ask.<br /><em style={{ color: C.wine }}>Upvote.</em></>}
      </KineticHeadline>
    </div>
    <div style={{ position: 'relative', paddingTop: 12 }}>
      <Caption color={C.wine} style={{ marginBottom: 32 }}>{choosing ? 'Choose a question' : 'Questions for the show'}</Caption>
      <RankedQuestionList items={[
        { id: 'text', y: mix(0, 166, ranked), text: 'How did you get started?', votes: 18, width: 808, progress: typed },
        { id: 'video', y: 166 * drop, text: prompt, type: 'video', votes: Math.round(mix(8, 32, vote)), width: 808, progress: video, featured: pick > 0.6 },
      ]} />
      <div style={{ height: 58, marginTop: 15, opacity: pick }}>
        <StatusBadge live>✓ SELECTED BY HOST</StatusBadge>
      </div>
    </div>
    <IllustrationLabel />
  </SafeArea>;
}

export function Exchange({ t, timing }) {
  const { scene, at, end } = timing;
  const show = snap(t, scene.exchange, 0.34);
  return <SafeArea>
    <Caption style={{ marginBottom: 21 }}>One caller on air</Caption>
    <KineticHeadline progress={snap(t, scene.exchange + 0.16)} size={99}>
      One question.{' '}<em style={{ color: C.apricot, marginLeft: '0.06em' }}>A real exchange.</em>
    </KineticHeadline>
    <div style={{ marginTop: 41, opacity: show, transform: `translateY(${mix(14, 0, show)}px)` }}>
      <OnAirSplit t={t - scene.exchange} callerWoman activeSpeaker={at.audience ? (t >= at.audience && t < end.audience ? "caller" : null) : undefined} />
    </div>
    <div style={{ display: 'flex', justifyContent: 'center', marginTop: 23 }}>
      <QuestionCard text={prompt} width={960} type="video" featured progress={snap(t, scene.exchange + 0.22)} />
    </div>
    <IllustrationLabel light />
  </SafeArea>;
}

export function Together({ t, timing }) {
  const { scene, at, cue } = timing;
  const compress = snap(t, scene.together, 0.46);
  return <><div style={{ position: 'absolute', left: 128, top: 282, width: 1664, opacity: 1 - compress,
    transformOrigin: '52% 50%', transform: `translateY(${compress * 41}px) scale(${mix(1, 0.08, compress)})` }}>
    <OnAirSplit t={t - scene.exchange} callerWoman activeSpeaker={null} />
  </div><SafeArea style={{ display: 'flex', flexDirection: 'column', justifyContent: 'center', gap: 14 }}>
    <KineticHeadline size={143} progress={snap(t, at.together)} color={C.dark}>Your channel.</KineticHeadline>
    <KineticHeadline size={143} progress={snap(t, cue('together', 'audience') - 0.15)} color={C.dark}>Your audience.</KineticHeadline>
    <KineticHeadline size={143} progress={snap(t, cue('together', 'show') - 0.19)} color={C.wine}><em>A show together.</em></KineticHeadline>
  </SafeArea></>;
}

export function Brand({ t, timing }) {
  const { scene } = timing;
  return <AbsoluteFill style={{ ...center, background: 'radial-gradient(ellipse at 50% 48%,#4e2b5b,#211329 71%)' }}>
    <EndCard progress={snap(t, scene.brand, 0.38)} />
  </AbsoluteFill>;
}
