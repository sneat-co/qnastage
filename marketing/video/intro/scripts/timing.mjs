import { readFileSync } from 'node:fs';
import { buildTimeline, FPS } from '../src/timeline.mjs';

const script = JSON.parse(readFileSync(new URL('../data/script.json', import.meta.url)));
const narration = JSON.parse(readFileSync(new URL('../src/narration.json', import.meta.url)));
export const hasAudience = Boolean(narration.lines.audience);
export const timing = (audience = hasAudience) => buildTimeline(script, narration, audience);
export const stills = ({ scene, action }) => [
  [scene.hook + 1.18, 'Raised hands'], [scene.ama + 1.3, 'Live Ask Me Anything'], [action.streamLink + 0.68, 'Share one link'],
  [action.typed + 0.67, 'Ask by video or type'], [action.rank + 0.52, 'Audience votes'], [action.pick + 0.72, 'Host picks'],
  [action.request + 1.05, 'Walk to the stage'], [action.control + 0.55, 'Closed barrier'], [action.release + 0.47, 'Question in flight'],
  [action.arrive + 0.26, 'Question reaches the stage'], [action.mic + 0.15, 'Microphone check'],
  [action.briefing + 0.67, 'Co-host briefing'], [action.bring + 0.17, 'Host brings caller on air'],
  [scene.exchange + 1.18, 'On-air exchange'], [scene.brand + 2.35, 'QnAStage.tv'],
].map(([time, label]) => [Math.round(time * FPS) / FPS, label]);
