import React, { useId } from 'react';
import { AbsoluteFill, Img, interpolate, staticFile } from 'remotion';
import { Caption, KineticHeadline, SafeArea, mix, snap } from './components.jsx';
import { ImageMesh } from './facial-portrait.jsx';
import { PanelMatch, QuestionToken } from './motion.jsx';
import { C, mono, sans } from './theme.js';

const streamFrame = { x: 128, y: 342, w: 778, h: 450, r: 25 };
export const audienceFlyoutFrame = { x: 973, y: 342, w: 819, h: 450, r: 24 };

const route = [[818, 467], [985, 359], [885, 128], [610, 215]];
const path = `M${route[0].join(' ')} C${route.slice(1).map((point) => point.join(' ')).join(' ')}`;

function pointOnRoute(p) {
  const q = 1 - p;
  const weights = [q * q * q, 3 * q * q * p, 3 * q * p * p, p * p * p];
  return route.reduce(({ x, y }, [routeX, routeY], index) => ({
    x: x + weights[index] * routeX, y: y + weights[index] * routeY,
  }), { x: 0, y: 0 });
}

const arms = [
  { pivot: [13, 388], degrees: 10, speed: 1.02, phase: 0.08,
    xs: [0, 19, 43, 68, 92, 117, 144], ys: [130, 169, 205, 239, 276, 323, 377, 451] },
  { pivot: [116, 495], degrees: 9, speed: 0.79, phase: 0.31,
    xs: [91, 117, 145, 177, 212, 250, 284, 322], ys: [218, 254, 285, 321, 351, 388, 435, 484, 551] },
  { pivot: [471, 629], degrees: 10, speed: 0.91, phase: 0.72,
    xs: [302, 331, 362, 394, 429, 466, 504, 538, 569], ys: [317, 353, 385, 425, 465, 508, 554, 613, 689] },
  { pivot: [986, 615], degrees: 9, speed: 0.67, phase: 0.48,
    xs: [898, 927, 963, 1001, 1038, 1072, 1108, 1142], ys: [223, 259, 294, 333, 374, 417, 470, 521, 582, 656] },
  { pivot: [1191, 420], degrees: 6.5, speed: 1.12, phase: 0.87,
    xs: [1105, 1130, 1156, 1177, 1191, 1200], ys: [210, 242, 277, 312, 345, 385, 451] },
];

const heads = [
  { xs: [19, 50, 84, 124, 165, 213], ys: [484, 516, 554, 597, 642, 685, 737, 793], speed: 0.56, phase: 0.22 },
  { xs: [558, 598, 638, 677, 721, 767], ys: [331, 376, 414, 459, 505, 539, 581], speed: 0.74, phase: 0.57 },
  { xs: [836, 867, 896, 927, 954, 987], ys: [375, 413, 454, 490, 528, 564, 618], speed: 0.63, phase: 0.10 },
];

function envelope(position, edges, margin) {
  const blend = Math.min(1, (position - edges[0]) / margin, (edges.at(-1) - position) / margin);
  return blend * blend * (3 - 2 * blend);
}

function CrowdWave({ id, t, arm }) {
  const { pivot: [px, py], degrees, speed, phase, xs, ys } = arm;
  const angle = Math.sin((t * speed + phase) * 2 * Math.PI) * degrees * Math.PI / 180;
  return <ImageMesh imageId={id} xs={xs} ys={ys} move={(x, y) => {
    const bounds = envelope(x, xs, 29) * envelope(y, ys, 37);
    const spread = angle * bounds;
    const dx = x - px;
    const dy = y - py;
    const offsetX = dx * (Math.cos(spread) - 1) - dy * Math.sin(spread);
    const offsetY = dx * Math.sin(spread) + dy * (Math.cos(spread) - 1);
    const pinch = (offset, value, stops) => Math.max((stops[0] - value) * 0.83, Math.min((stops.at(-1) - value) * 0.83, offset));
    return { x: x + pinch(offsetX, x, xs), y: y + pinch(offsetY, y, ys) };
  }} />;
}

function CrowdReaction({ id, t, actor }) {
  const { xs, ys, speed, phase } = actor;
  const angle = (t * speed + phase) * 2 * Math.PI;
  return <ImageMesh imageId={id} xs={xs} ys={ys} move={(x, y) => {
    const weight = envelope(x, xs, 31) * envelope(y, ys, 33);
    return { x: x + 6.2 * Math.sin(angle) * weight, y: y + 4.2 * Math.cos(angle + 0.3) * weight };
  }} />;
}

export function LiveCrowd({ t, timing, opacity }) {
  const imageId = useId();
  const glow = useId();
  const { action } = timing;
  const raw = interpolate(t, [action.streamCardStart, action.streamCardEnd], [0, 1], {
    extrapolateLeft: 'clamp', extrapolateRight: 'clamp',
  });
  const progress = raw * raw * (3 - 2 * raw);
  const { x, y } = pointOnRoute(progress);
  const future = pointOnRoute(Math.min(1, progress + 0.01));
  const tangent = Math.atan2(future.y - y, future.x - x) * 180 / Math.PI;
  const active = raw > 0 && raw < 1;
  const turn = active ? 10 * Math.sin(tangent * Math.PI / 180) : raw === 0 ? -12 : 8;
  const size = mix(117, 55, progress);
  const routeAlpha = snap(t, action.streamCardStart - 0.1, 0.6);
  const lift = snap(t, action.streamCardStart, 0.42);
  const cardAnchor = mix(48 / 66, 24 / 66, lift);

  return <svg viewBox="0 0 1200 800" role="presentation" style={{
    position: 'absolute', width: '100%', height: 'auto', left: 0, top: '48%',
    display: 'block', transform: 'translateY(-48%) scale(1.06)', opacity,
  }}>
    <defs><filter id={glow}><feGaussianBlur stdDeviation="5" /></filter></defs>
    <image href={staticFile('art/stream-crowd-clean.png')} id={imageId} width="1200" height="800" />
    {heads.map((actor) => <CrowdReaction key={actor.phase} id={imageId} t={t - timing.scene.stream} actor={actor} />)}
    {arms.map((arm) => <CrowdWave key={arm.phase} id={imageId} t={t - timing.scene.stream} arm={arm} />)}
    <g opacity={routeAlpha}>
      <path d={path} pathLength="1" fill="none" stroke="#ffca78" strokeWidth="11" opacity=".63" filter={`url(#${glow})`} />
      <path d={path} pathLength="1" fill="none" stroke="#ffdf9d" strokeWidth="2.6" opacity=".66" />
      <path d={path} pathLength="1" fill="none" stroke="#fff0b8" strokeWidth="4" strokeDasharray="1" strokeDashoffset={1 - progress} opacity=".9" />
    </g>
    <g transform={`translate(${x} ${y}) rotate(${turn})`}>
      <g transform={`translate(${-size / 2} ${-size * cardAnchor})`}>
        <QuestionToken size={size} style={{ filter: 'drop-shadow(0 0 8px #ffc76ea0)' }} />
      </g>
    </g>
  </svg>;
}

function LiveIndicator({ t }) {
  const pulse = (1 + Math.sin(t * Math.PI * 1.55)) / 2;
  return <div style={{ display: 'inline-flex', alignItems: 'center', gap: 12, background: '#281a34ef', border: '1px solid #f4c3c18c',
    borderRadius: 25, color: C.cream, padding: '11px 17px', font: `700 20px ${mono}`, letterSpacing: 2 }}>
    <span style={{ width: 10, height: 10, background: '#ff626e', borderRadius: '100%',
      boxShadow: `0 0 ${mix(4, 11, pulse)}px #ff5a66`, opacity: mix(0.72, 1, pulse) }} />LIVE
  </div>;
}

function ShareControl({ open }) {
  return <div style={{ display: 'flex', gap: 11, alignItems: 'center', background: open ? C.apricot : '#fff6e9',
    color: C.dark, borderRadius: 14, padding: '11px 18px', font: `700 24px/1.1 ${sans}` }}>
    <svg viewBox="0 0 24 24" width="25" height="25" role="presentation">
      <path d="M4 12v7h16v-7M12 15V4M8 8l4-4 4 4" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
    Share
  </div>;
}

export function SharedStream({ t, timing }) {
  const { action, scene } = timing;
  const shrink = snap(t, scene.stream, 0.46);
  const leaveTitle = snap(t, scene.stream, 0.23);
  const clean = snap(t, scene.stream + 0.09, 0.33);
  const show = snap(t, action.streamLink, 0.48);
  const headings = { position: 'absolute', top: 57, width: 812 };
  return <>
    <SafeArea>
      <div style={{ ...headings, left: 0 }}>
        <KineticHeadline progress={snap(t, action.streamKeep, 0.34)} color={C.dark} size={94}>Keep streaming.</KineticHeadline>
      </div>
      <div style={{ ...headings, left: audienceFlyoutFrame.x - 128 }}>
        <KineticHeadline progress={show} color={C.dark} size={94}>Share one link.</KineticHeadline>
      </div>
      <Caption color={C.wine} style={{ position: 'absolute', right: 0, bottom: 0, fontSize: 17, letterSpacing: 2 }}>
        Illustrative sequence
      </Caption>
    </SafeArea>
    <PanelMatch progress={shrink} from={{ x: 0, y: 0, w: 1920, h: 1080, r: 0 }} to={streamFrame}>
      <AbsoluteFill style={{ background: C.dark }}>
        <Img src={staticFile('art/hero.png')} style={{ width: '100%', height: '100%', objectFit: 'cover', objectPosition: 'center 48%',
          transform: `scale(${1.12 - shrink * 0.06})`, opacity: mix(0.55, 1, shrink) }} />
      </AbsoluteFill>
      <LiveCrowd t={t} timing={timing} opacity={clean} />
      <AbsoluteFill style={{ opacity: 1 - shrink, background: 'radial-gradient(ellipse at 50% 42%,#21132935,#211329bc 64%,#211329)' }} />
      {leaveTitle < 1 && <AbsoluteFill style={{ display: 'grid', placeItems: 'center', opacity: 1 - leaveTitle }}>
        <div style={{ textAlign: 'center', marginTop: 155, transform: `scale(${1 - shrink * 0.49})` }}>
          <Caption style={{ marginBottom: 22 }}>Live AMA</Caption>
          <KineticHeadline size={150}>Ask Me{' '}<em style={{ color: C.apricot, marginLeft: '0.06em' }}>Anything.</em></KineticHeadline>
        </div>
      </AbsoluteFill>}
      <AbsoluteFill style={{ background: 'linear-gradient(0deg,#211329b5,transparent 43%)' }} />
      <div style={{ position: 'absolute', left: 24, top: 23, opacity: shrink }}><LiveIndicator t={t} /></div>
      <div style={{ position: 'absolute', bottom: 29, left: 28, font: `600 30px/1.2 ${sans}`, color: C.cream, opacity: shrink }}>Your channel</div>
      <div style={{ position: 'absolute', bottom: 22, right: 23, opacity: shrink }}><ShareControl open={show > 0.1} /></div>
    </PanelMatch>
    {show > 0 && <>
      <svg viewBox="0 0 91 86" width="91" style={{ position: 'absolute', left: 883, top: 668, opacity: show }} role="presentation">
        <path d="M3 83h32q27 0 27-31V20q0-13 25-13" fill="none" stroke="#8a517a" strokeWidth="2.6"
          strokeLinecap="round" pathLength="1" strokeDasharray="1" strokeDashoffset={1 - show} />
      </svg>
      <PanelMatch progress={show} from={{ x: 884, y: 720, w: 18, h: 45, r: 14 }} to={audienceFlyoutFrame}>
        <div style={{ width: audienceFlyoutFrame.w, height: audienceFlyoutFrame.h, border: '2px solid #bd9ac6', borderRadius: 24,
          padding: '41px 39px', background: '#e9d9f3', color: C.dark }}>
          <div style={{ font: `650 45px/1.08 ${sans}`, letterSpacing: '-0.035em' }}>Invite your audience</div>
          <div style={{ font: `520 28px/1.35 ${sans}`, marginTop: 19 }}>Send them your AskStage question page.</div>
          <Caption color={C.wine} style={{ fontSize: 18, marginTop: 32, marginBottom: 10, letterSpacing: 2 }}>Example link</Caption>
          <div style={{ display: 'flex', alignItems: 'center', gap: 17, padding: 15, borderRadius: 14, background: C.cream }}>
            <div style={{ flex: 1, minWidth: 0, font: `27px/1.1 ${mono}`, padding: '0 9px' }}>askstage.tv/your-show</div>
            <div style={{ color: C.cream, background: C.plum, borderRadius: 10, padding: '16px 19px', font: `650 23px ${sans}` }}>Copy link</div>
          </div>
          <div style={{ marginTop: 25, display: 'flex', alignItems: 'center', gap: 13, color: C.plum, font: `600 21px/1 ${sans}` }}>
            <QuestionToken size={41} /> Audience questions
          </div>
        </div>
      </PanelMatch>
    </>}
  </>;
}
