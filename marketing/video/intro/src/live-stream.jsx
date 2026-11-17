import React, { useId } from 'react';
import { AbsoluteFill, Img, staticFile } from 'remotion';
import { Caption, KineticHeadline, SafeArea, mix, snap } from './components.jsx';
import { crowdActors, crowdHeads } from './crowd-actors.js';
import { CrowdSpriteRig } from './crowd-sprite.jsx';
import { PanelMatch, QuestionToken } from './motion.jsx';
import { streamCardPose, streamHandLowerTime, streamTrail } from './stream-flight.mjs';
import { C, mono, sans } from './theme.js';

const streamFrame = { x: 128, y: 342, w: 778, h: 450, r: 25 };
export const audienceFlyoutFrame = { x: 973, y: 342, w: 819, h: 450, r: 24 };
export const audienceLinkFrame = { x: 1014, y: 555, w: 737, h: 87, r: 14 };

const artPoint = ([x, y]) => [x * 1200 / 1536, y * 800 / 1024];
const artLayer = (...clip) => ({ clip: clip.map(artPoint) });

const pilot = {
  asset: 'art/crowd-pilot-actor.png',
  frame: { x: 0, y: 0, w: 1200, h: 800 },
  spine: artPoint([492, 1024]),
  neck: artPoint([480, 902]),
  shoulder: artPoint([566, 932]),
  elbow: artPoint([610, 813]),
  body: artLayer([233, 881], [432, 838], [513, 867], [523, 914], [607, 933], [685, 1007], [692, 1024], [229, 1024]),
  head: artLayer([226, 675], [567, 675], [570, 843], [543, 908], [532, 1024], [219, 1024]),
  upperArm: artLayer([515, 907], [573, 798], [625, 784], [669, 812], [652, 863], [622, 944], [539, 960], [511, 924]),
  forearm: artLayer([541, 557], [584, 568], [605, 618], [599, 675], [663, 799], [670, 826], [641, 854], [582, 837], [556, 766], [534, 697], [516, 635]),
  cardLayer: artLayer([440, 502], [444, 495], [455, 491], [615, 466], [626, 468], [632, 477],
    [645, 575], [645, 583], [638, 590], [466, 614], [456, 611], [451, 602]),
};

const capArm = {
  asset: 'art/crowd-pilot-cap-arm.png',
  frame: pilot.frame,
  spine: [0, 0],
  shoulder: artPoint([1053, 847]),
  elbow: artPoint([1053, 744]),
  upperArm: artLayer([1033, 728], [1054, 721], [1081, 731], [1089, 843],
    [1083, 864], [1064, 869], [1029, 869], [1013, 858], [1022, 784]),
  forearm: artLayer([1040, 596], [1054, 592], [1060, 626], [1080, 627], [1098, 647],
    [1102, 671], [1090, 696], [1077, 708], [1082, 742], [1071, 759], [1053, 766],
    [1035, 759], [1026, 743], [1034, 713], [1030, 692], [1021, 676],
    [1019, 657], [1031, 636], [1036, 619]),
};

export function LiveCrowd({ t, timing, opacity }) {
  const glow = useId();
  const capSilhouette = useId();
  const capPlate = staticFile('art/crowd-pilot-cap-clean.png');
  const crowdPlate = staticFile('art/crowd-expanded-clean.png');
  const { action } = timing;
  const elapsed = (t - action.streamCardStart) / (action.streamCardEnd - action.streamCardStart);
  const { x, y, size, turn, progress } = streamCardPose(elapsed);
  const routeAlpha = snap(t, action.streamCardStart - 0.1, 0.6);
  const lower = snap(t, streamHandLowerTime(action.streamCardStart, action.streamCardEnd), 1.18);

  return <svg viewBox="0 0 1200 800" role="presentation" style={{
    position: 'absolute', width: '100%', height: 'auto', left: 0, top: '48%',
    display: 'block', transform: 'translateY(-48%) scale(1.06)', opacity,
  }}>
    <defs>
      <filter id={glow}><feGaussianBlur stdDeviation="5" /></filter>
      <clipPath id={capSilhouette}>
        <path transform="scale(.78125)" d="M685 1024 Q711 957 842 923 L842 901 Q822 915 805 897 Q797 884 806 868 Q772 838 767 803 Q761 760 791 726 Q840 680 902 707 Q940 678 961 701 Q990 731 941 769 L943 787 Q961 789 955 807 L953 847 Q950 863 926 873 L926 910 Q1000 844 1048 843 Q1109 844 1103 909 L1064 1024 Z" />
      </clipPath>
    </defs>
    <image href={crowdPlate} width="1200" height="800" />
    {[...crowdActors, ...crowdHeads].map((actor) => <CrowdSpriteRig key={actor.id} t={t - timing.scene.stream} actor={actor} />)}
    <CrowdSpriteRig t={t - timing.scene.stream} actor={pilot} />
    <g opacity={1 - snap(lower, 0.85, 0.15)}>
      <CrowdSpriteRig t={0} actor={capArm} shoulderAngle={-145 * lower} elbowAngle={-25 * lower} />
    </g>
    <image href={capPlate} width="1200" height="800" clipPath={`url(#${capSilhouette})`} />
    <g opacity={routeAlpha}>
      <path d={streamTrail} pathLength="1" fill="none" stroke="#ffca78" strokeWidth="11" opacity=".63" filter={`url(#${glow})`} />
      <path d={streamTrail} pathLength="1" fill="none" stroke="#ffdf9d" strokeWidth="2.6" opacity=".66" />
      <path d={streamTrail} pathLength="1" fill="none" stroke="#fff0b8" strokeWidth="4" strokeDasharray="1" strokeDashoffset={1 - progress} opacity=".9" />
    </g>
    <g transform={`translate(${x} ${y}) rotate(${turn})`}>
      <g transform={`translate(${-size / 2} ${-size * 24 / 66})`}>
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

export function SharedStream({ t, timing, hideFlyout = false, headingOpacity = 1 }) {
  const { action, scene } = timing;
  const shrink = snap(t, scene.stream, 0.46);
  const leaveTitle = snap(t, scene.stream, 0.23);
  const clean = snap(t, scene.stream + 0.09, 0.33);
  const show = snap(t, action.streamLink, 0.48);
  const headings = { opacity: headingOpacity, position: 'absolute', top: 57, width: 812 };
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
      {!hideFlyout && <PanelMatch progress={show} from={{ x: 884, y: 720, w: 18, h: 45, r: 14 }} to={audienceFlyoutFrame}>
        <AudienceInvite />
      </PanelMatch>}
    </>}
  </>;
}

export function AudienceLinkControl() {
  return <div style={{ display: 'flex', alignItems: 'center', gap: 17, padding: 15, borderRadius: 14, background: C.cream, color: C.dark }}>
    <div style={{ flex: 1, minWidth: 0, font: `27px/1.1 ${mono}`, padding: '0 9px' }}>askstage.tv/your-show</div>
    <div style={{ color: C.cream, background: C.plum, borderRadius: 10, padding: '16px 19px', font: `650 23px ${sans}` }}>Copy link</div>
  </div>;
}

export function AudienceInvite({ inPanel = false }) {
  return <div style={{ width: audienceFlyoutFrame.w, height: audienceFlyoutFrame.h, padding: '41px 39px',
    border: `2px solid ${inPanel ? 'transparent' : '#bd9ac6'}`, borderRadius: 24,
    background: inPanel ? 'transparent' : '#e9d9f3', color: C.dark }}>
    <div style={{ font: `650 45px/1.08 ${sans}`, letterSpacing: '-0.035em' }}>Invite your audience</div>
    <div style={{ font: `520 28px/1.35 ${sans}`, marginTop: 19 }}>Send them your AskStage question page.</div>
    <Caption color={C.wine} style={{ fontSize: 18, marginTop: 32, marginBottom: 10, letterSpacing: 2 }}>Example link</Caption>
    {inPanel ? <div style={{ height: audienceLinkFrame.h }} /> : <AudienceLinkControl />}
    <div style={{ marginTop: 25, display: 'flex', alignItems: 'center', gap: 13, color: C.plum, font: `600 21px/1 ${sans}` }}>
      <QuestionToken size={41} /> Audience questions
    </div>
  </div>;
}
