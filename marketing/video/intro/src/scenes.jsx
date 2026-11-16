import React from 'react';
import { AbsoluteFill } from 'remotion';
import { at, cue } from './clock.js';
import { C, mono, sans } from './theme.js';
import {
  Art, BackstageSeat, BrandLockup, Caption, EndCard, KineticHeadline,
  OnAirSplit, QuestionCard, RankedQuestionList, SafeArea, StatusBadge, StreamFrame, mix, snap,
} from './components.jsx';

const prompt = 'What would you do differently?';
const center = { display: 'grid', placeItems: 'center' };
const copy = { font: `550 38px/1.35 ${sans}`, letterSpacing: -1.4 };

function IllustrationLabel({ light = false }) {
  return <Caption color={light ? '#fdeedc' : C.wine} style={{ position: 'absolute', right: 0, bottom: 0, fontSize: 17, letterSpacing: 2 }}>Illustrative sequence</Caption>;
}

export function Hook({ t }) {
  const enter = snap(t, 0.42, 0.47);
  return <>
    <AbsoluteFill><Art name="hero.png" position="center 61%" scale={1.03 + t * 0.016} /></AbsoluteFill>
    <AbsoluteFill style={{ background: 'linear-gradient(90deg,#211329ef 0%,#211329bc 32%,#21132933 61%,transparent 78%),linear-gradient(0deg,#2113296b,transparent 34%)' }} />
    <SafeArea>
      <div style={{ position: 'absolute', left: 0, top: 236 }}>
        <KineticHeadline progress={enter} size={119}>Your audience<br />has <em style={{ color: C.apricot }}>more to say.</em></KineticHeadline>
      </div>
      <div style={{ position: 'absolute', right: 305, top: 149, transform: `translate(${t * 7}px,${-t * 16}px) rotate(-12deg)`, opacity: snap(t, 2.15) * 0.9 }}>
        <StatusBadge live>?</StatusBadge>
      </div>
    </SafeArea>
  </>;
}

export function AMA({ t }) {
  const p = snap(t, 4);
  return <>
    <AbsoluteFill><Art name="hero.png" position="center 48%" scale={1.08 + (t - 4) * 0.014} opacity={0.55} /></AbsoluteFill>
    <AbsoluteFill style={{ background: 'radial-gradient(ellipse at 50% 42%,#21132935,#211329bc 64%,#211329)' }} />
    <SafeArea style={center}>
      <div style={{ textAlign: 'center', marginTop: 155 }}>
        <Caption style={{ marginBottom: 22, opacity: p }}>Live AMA</Caption>
        <KineticHeadline progress={p} size={150}>Ask Me{' '}<em style={{ color: C.apricot, marginLeft: '0.06em' }}>Anything.</em></KineticHeadline>
      </div>
    </SafeArea>
  </>;
}

export function Link({ t }) {
  const show = snap(t, cue('link', 'share'));
  return <SafeArea>
    <Caption color={C.wine}>For your next stream</Caption>
    <KineticHeadline progress={snap(t, 8)} color={C.dark} size={106} style={{ marginTop: 24 }}>Share one link.</KineticHeadline>
    <div style={{ display: 'grid', gridTemplateColumns: '1fr 105px 1fr', alignItems: 'center', marginTop: 89 }}>
      <StreamFrame label="LIVE ON YOUR CHANNEL" live style={{ height: 450, opacity: snap(t, 8.1) }}>
        <Art name="backstage.webp" position="center 46%" scale={1.05 + (t - 8) * 0.009} />
        <div style={{ position: 'absolute', inset: 0, background: 'linear-gradient(0deg,#211329d8,transparent 50%)' }} />
        <div style={{ position: 'absolute', bottom: 28, left: 28, ...copy, color: C.cream }}>Your live stream</div>
      </StreamFrame>
      <div style={{ textAlign: 'center', color: C.wine, font: `45px ${mono}`, opacity: show }}>→</div>
      <div style={{ background: '#e9d9f3', border: '2px solid #bb9bc9', borderRadius: 24, minHeight: 450, padding: 37,
        opacity: show, transform: `translateX(${mix(39, 0, show)}px)` }}>
        <BrandLockup size={47} color={C.dark} accent={C.wine} />
        <div style={{ ...copy, color: C.dark, margin: '42px 0 29px' }}>Your audience question page</div>
        <Caption color={C.wine} style={{ fontSize: 18, marginBottom: 10, letterSpacing: 2 }}>Example link</Caption>
        <div style={{ font: `30px/1.1 ${mono}`, color: C.dark, background: C.cream, borderRadius: 12, padding: 25 }}>
          askstage.tv/your-show
        </div>
      </div>
    </div>
    <IllustrationLabel />
  </SafeArea>;
}

export function Questions({ t }) {
  const choosing = t >= 22;
  const video = snap(t, cue('vote', 'video') - 0.17);
  const typed = snap(t, cue('vote', 'type') - 0.02);
  const vote = snap(t, cue('vote', 'vote') + 0.25, 1.15);
  const pick = snap(t, cue('choose', 'choose') + 0.07);
  const ranked = snap(t, cue('vote', 'vote') + 1.23, 0.39);
  return <SafeArea style={{ display: 'grid', gridTemplateColumns: '630px 1fr', gap: 100, alignItems: 'center' }}>
    <div style={{ alignSelf: 'center' }}>
      <Caption color={C.wine} style={{ marginBottom: 23 }}>{choosing ? 'Host view' : 'Audience view'}</Caption>
      <KineticHeadline progress={snap(t, choosing ? 22 : 14)} color={C.dark} size={103}>
        {choosing ? <>You pick<br />what’s next.</> : <>Ask.<br /><em style={{ color: C.wine }}>Upvote.</em></>}
      </KineticHeadline>
    </div>
    <div style={{ position: 'relative', paddingTop: 12 }}>
      <Caption color={C.wine} style={{ marginBottom: 32 }}>{choosing ? 'Choose a question' : 'Questions for the show'}</Caption>
      <RankedQuestionList items={[
        { id: 'text', y: mix(0, 166, ranked), text: 'How did you get started?', votes: 18, width: 808, progress: typed },
        { id: 'video', y: mix(166, 0, ranked), text: prompt, type: 'video', votes: Math.round(mix(8, 32, vote)), width: 808, progress: video, featured: pick > 0.6 },
      ]} />
      <div style={{ height: 58, marginTop: 15, opacity: pick }}>
        <StatusBadge live>✓ SELECTED BY HOST</StatusBadge>
      </div>
    </div>
    <IllustrationLabel />
  </SafeArea>;
}

export function Request({ t }) {
  const request = snap(t, cue('request', 'join'));
  const shade = 'linear-gradient(90deg,#211329f9 7%,#211329ec 35%,#21132965 74%)';
  return <>
    <AbsoluteFill><Art name="backstage.webp" position="center 60%" scale={1.01 + (t - 25) * 0.01} /></AbsoluteFill>
    <AbsoluteFill style={{ background: shade }} />
    <SafeArea style={{ display: 'grid', gridTemplateColumns: '1fr 785px', gap: 50, alignItems: 'center' }}>
      <div>
        <Caption style={{ marginBottom: 26 }}>Optional call-in</Caption>
        <KineticHeadline progress={snap(t, 25)} size={98}>Ask to join<br />the conversation.</KineticHeadline>
      </div>
      <div style={{ padding: 25, borderRadius: 26, background: '#38204a99', border: '1px solid #e7bed450', opacity: request, transform: `translateY(${mix(27, 0, request)}px)` }}>
        <QuestionCard text={prompt} width={665} type="video" />
        <div style={{ marginTop: 24 }}>
          <StatusBadge>CALL-IN REQUEST SENT</StatusBadge>
        </div>
      </div>
      <IllustrationLabel light />
    </SafeArea>
  </>;
}

export function Backstage({ t }) {
  const events = [
    { time: at.approve + 0.25, actor: 'Host', action: 'Approves the request' },
    { time: cue('approve', 'join') - 0.2, actor: 'Caller', action: 'Agrees and joins backstage' },
    { time: cue('approve', 'air'), actor: 'Host', action: 'Brings the caller on air' },
  ];
  const selected = events.findLastIndex(({ time }) => t >= time);
  const joined = snap(t, events[1].time);
  return <SafeArea style={{ display: 'grid', alignItems: 'center', gridTemplateColumns: '820px 1fr', gap: 126 }}>
    <div>
      <Caption style={{ marginBottom: 21 }}>Host-controlled call-in</Caption>
      <KineticHeadline progress={snap(t, 30)} size={104}>From backstage<br />to on air.</KineticHeadline>
      <div style={{ display: 'grid', gap: 14, marginTop: 39 }}>
        {events.map(({ actor, action }, i) => <div key={action} style={{ padding: '14px 20px', borderRadius: 13,
          color: selected === i ? C.dark : C.cream, background: selected === i ? C.lilac : '#4a315c', opacity: selected >= i ? 1 : 0.46 }}>
          <div style={{ font: `700 22px ${mono}`, textTransform: 'uppercase', letterSpacing: 1.1 }}>{actor}</div>
          <div style={{ font: `600 31px/1.3 ${sans}` }}>{action}</div>
        </div>)}
      </div>
    </div>
    <div style={{ opacity: joined, transform: `translateY(${mix(18, 0, joined)}px)` }}>
      <BackstageSeat t={t - 30} live={selected === 2} />
    </div>
    <IllustrationLabel light />
  </SafeArea>;
}

export function Exchange({ t }) {
  const show = snap(t, 36.08);
  return <SafeArea>
    <Caption style={{ marginBottom: 21 }}>One caller on air</Caption>
    <KineticHeadline progress={snap(t, 36)} size={99}>
      One question.{' '}<em style={{ color: C.apricot, marginLeft: '0.06em' }}>A real exchange.</em>
    </KineticHeadline>
    <div style={{ marginTop: 41, opacity: show, transform: `translateY(${mix(14, 0, show)}px)` }}>
      <OnAirSplit t={t - 36} />
    </div>
    <div style={{ display: 'flex', justifyContent: 'center', marginTop: 23 }}>
      <QuestionCard text={prompt} width={960} type="video" featured progress={snap(t, 36.42)} />
    </div>
    <IllustrationLabel light />
  </SafeArea>;
}

export function Together({ t }) {
  return <SafeArea style={{ display: 'flex', flexDirection: 'column', justifyContent: 'center', gap: 14 }}>
    <KineticHeadline size={143} progress={snap(t, at.together)} color={C.dark}>Your channel.</KineticHeadline>
    <KineticHeadline size={143} progress={snap(t, cue('together', 'audience') - 0.15)} color={C.dark}>Your audience.</KineticHeadline>
    <KineticHeadline size={143} progress={snap(t, cue('together', 'show') - 0.19)} color={C.wine}><em>A show together.</em></KineticHeadline>
  </SafeArea>;
}

export function Brand({ t }) {
  return <AbsoluteFill style={{ ...center, background: 'radial-gradient(ellipse at 50% 48%,#4e2b5b,#211329 71%)' }}>
    <EndCard progress={snap(t, 44, 0.38)} />
  </AbsoluteFill>;
}
