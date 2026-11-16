import { writeFileSync } from 'node:fs';
import { hasAudience, timing } from './timing.mjs';

const stamp = (seconds) => `${Math.floor(seconds / 60).toString().padStart(2, '0')}:${(seconds % 60).toFixed(2).padStart(5, '0')}`;
const details = {
  hook: ['Your audience has more to say.', 'Painted crowd pushes in. A gold question card sweeps close past the lens.'],
  stage: ['Live AMA · Ask Me Anything.', 'The card sweep reveals the AMA title over the same painted stage.'],
  link: ['Share one link. · Live on your channel · Your audience question page', 'The illustrated stage shrinks to the creator’s stream frame. A line draws toward the AskStage question page.'],
  vote: ['Ask. Upvote. · Video question · Typed question', 'The question page expands into the audience queue. The gold question climbs as votes accumulate.'],
  choose: ['You pick what’s next. · Selected by host', 'The host selects the ranked question. An iris near the card reveals the painted path, and the illustrated gold token settles in the woman’s raised hand.'],
  request: ['Ask to join the conversation. · You’re in control.', 'The woman follows the lit stones with the question in her raised hand. She slows and stops on the near side of a closing velvet barrier.'],
  approve: ['Approve their question. · Host approves call-in · Caller agrees & joins · Off air', 'On approval the gate swings open. The card lifts from her hand, arcs to the guest, and settles in their open hand. The caller agrees and joins backstage; the host takes one caller on air.'],
  exchange: ['One question. A real exchange. · What would you do differently?', 'The guest area opens into the two-person live split. The selected question follows as the lower third.'],
  audience: ['One question. A real exchange. · What would you do differently?', 'The guest area opens into the two-person split. The woman asks her question after the on-air badge appears. The host listens.'],
  together: ['Your channel. Your audience. A show together.', 'The live panels compress. Three lines of type land on the narrator’s words.'],
  brand: ['AskStage.tv · A show together.', 'The AskStage mark and wordmark resolve over plum. The card and music tail hold before the cut.'],
};

function variant(title, audience) {
  const { lines, duration, action, end } = timing(audience);
  const table = lines.map(({ speaker, id, text, at, end }) => {
    const [screen, picture] = details[id];
    return `| ${stamp(at)}–${stamp(end)} | ${speaker} | ${text} | ${screen} | ${picture} |`;
  });
  const cues = [
    ['Woman requests to join', action.request], ['Gate blocks the path', action.control], ['Host approves', action.approval],
    ['Card lifts from hand', action.release], ['Guest catches card', action.arrive], ['Caller joins off air', action.join],
    ['Host takes caller on air', action.onAir],
  ].map(([label, seconds]) => `${stamp(seconds)} ${label}`).join(' · ');
  return [
    `## ${title} · ${duration.toFixed(3)} seconds`, '',
    '| Speech window | Speaker | Spoken line | On-screen text | Picture and transition |',
    '| --- | --- | --- | --- | --- |', ...table, '',
    `**The call-in sequence** · ${cues}.`, '',
    `**Brand hold** · ${stamp(end.brand)}–${stamp(duration)}.`, '',
  ];
}

const doc = [
  '# AskStage.tv intro film script', '',
  'English. 16:9 at 30 fps. Speech windows and motion cues come from the frame-aligned narration timings.',
  '“AskStage.tv” is pronounced “Ask Stage dot TV.” The illustration depicts the call-in flow.', '',
  ...(hasAudience ? variant('Caller-dialogue cut', true) : []),
  ...variant('Narrator-only comparison', false),
  '## Music', '',
  'Original synthesized music at 116 BPM. Plucked notes follow the opening card and the panel reveal. Kick, bass and shaker enter on the stream beat. The gate closure uses a lower pluck. Rising notes follow card release and arrival, with a separate on-air accent. The score ducks under both speakers and resolves under the wordmark.', '',
].join('\n');

writeFileSync(process.argv[2] ?? new URL('../script.md', import.meta.url), doc);
