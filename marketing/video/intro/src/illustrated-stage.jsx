import React from 'react';
import { AbsoluteFill, Img, interpolate, staticFile } from 'remotion';
import { Caption, KineticHeadline, SafeArea, StatusBadge, mix, snap } from './components.jsx';
import { C } from './theme.js';
import { QuestionHandoff, QuestionToken, VelvetBarrier, WalkingSprite } from './motion.jsx';

const steps = [
  {x: 428, y: 524}, {x: 486, y: 487}, {x: 534, y: 452}, {x: 562, y: 420},
];
const hand = { x: 800, y: 170 };
const atFoot = (p) => {
  const section = Math.min(Math.floor(p * (steps.length - 1)), steps.length - 2);
  const blend = p * (steps.length - 1) - section;
  return { x: mix(steps[section].x, steps[section + 1].x, blend), y: mix(steps[section].y, steps[section + 1].y, blend) };
};

export function IllustratedStage({ t, timing }) {
  const { action, scene } = timing;
  const firstStep = action.request - 0.55;
  const p = interpolate(t, [firstStep, action.control - 0.22], [0, 1], { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' });
  const foot = atFoot(p);
  const pace = Math.sin(p * Math.PI * 8) * Math.min(1, p * 10, (1 - p) * 10);
  const size = mix(0.99, 0.68, p);
  const lift = Math.abs(pace);
  const raised = { x: foot.x + (58 + 2 * pace) * size, y: foot.y - (183 + lift * 4) * size };
  const gate = snap(t, action.control - 0.49, 0.48);
  const open = snap(t, action.approval + 0.11, 0.52);
  const emphasis = t >= action.approval ? 'approve' : t >= action.control ? 'control' : 'request';
  const onAir = t >= action.onAir;
  const approved = t >= action.join;
  const camera = snap(t, action.release, 1.38);
  const intro = snap(t, scene.walk, 0.46);
  const incoming = {x: mix(733, raised.x, intro), y: mix(315, raised.y, intro)};
  const cardHome = t < firstStep ? incoming : raised;
  const focusText = {
    request: <>Ask to join<br />the conversation.</>,
    control: <>You’re in<br /><em style={{ color: C.apricot }}>control.</em></>,
    approve: <>Approve their<br /><em style={{ color: C.apricot }}>question.</em></>,
  }[emphasis];

  return <AbsoluteFill style={{ overflow: 'hidden', background: C.dark }}>
    <AbsoluteFill style={{ transformOrigin: '67% 29%', transform: `scale(${1.032 + 0.23 * camera})` }}>
      <Img src={staticFile('art/backstage-clean.png')} style={{ position: 'absolute', top: -95, left: 0, width: 1920, height: 1280 }} />
      <svg viewBox="0 0 1200 800" role="presentation" style={{ position: 'absolute', width: 1920, height: 1280, top: -95, left: 0 }}>
        <WalkingSprite {...foot} size={size} stride={pace} lift={lift} />
        <VelvetBarrier closed={gate} open={open} opacity={gate} />
        <QuestionHandoff t={t} start={action.release} end={action.arrive} from={cardHome} to={hand}
          arch={94} scale={mix(size, 1.03, snap(t, action.release, 0.7))} />
      </svg>
    </AbsoluteFill>
    <AbsoluteFill style={{ background: 'linear-gradient(90deg,#24152cf1 3%,#23132ac7 23%,#21132955 44%,transparent 61%)' }} />
    <SafeArea>
      <div key={emphasis} style={{ position: 'absolute', top: 241, width: 665 }}>
        <Caption style={{ marginBottom: 32 }}>{emphasis === 'request' ? 'Optional call-in' : 'Host-controlled call-in'}</Caption>
        <KineticHeadline size={emphasis === 'request' ? 77 : 97}
          progress={snap(t, emphasis === 'request' ? scene.walk + 0.18 : action[emphasis === 'control' ? 'control' : 'approval'], 0.26)}>{focusText}</KineticHeadline>
        <div style={{ minHeight: 53, marginTop: 42 }}>
          {onAir ? <StatusBadge live>ONE CALLER · ON AIR</StatusBadge>
            : approved ? <StatusBadge>CALLER AGREES &amp; JOINS · OFF AIR</StatusBadge>
            : t >= action.approval ? <StatusBadge>HOST APPROVES CALL-IN</StatusBadge>
            : t >= action.request ? <StatusBadge>CALL-IN REQUEST SENT</StatusBadge> : null}
        </div>
      </div>
      <Caption style={{ position: 'absolute', right: 0, bottom: 0, fontSize: 17, letterSpacing: 2, color: C.cream }}>Illustrative sequence</Caption>
    </SafeArea>
  </AbsoluteFill>;
}
