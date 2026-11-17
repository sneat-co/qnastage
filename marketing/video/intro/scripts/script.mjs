import { writeFileSync } from 'node:fs';
import { hasAudience, timing } from './timing.mjs';
import { streamHandLowerTime } from '../src/stream-flight.mjs';
import { questionSpeech, questionVisemes } from '../src/facial-cues.mjs';

const stamp = (seconds) => `${Math.floor(seconds / 60).toString().padStart(2, '0')}:${(seconds % 60).toFixed(2).padStart(5, '0')}`;
const details = {
  hook: ['Your audience has more to say.', 'Painted crowd pushes in. A gold question card sweeps close past the lens.'],
  stage: ['Live AMA · Ask Me Anything.', 'The card sweep reveals the AMA title over the same painted stage.'],
  link: ['Keep streaming. · Live · Your channel · Share one link. · Invite your audience · askstage.tv/your-show', 'The illustrated stage shrinks to the creator’s live stream frame. Nearby viewers gently move their hands, held cards, and heads at different rhythms. A gold card lifts from the cap viewer’s fingertip and follows one glowing route into the guest’s hand. The cap viewer lowers his empty hand behind his shoulder only after the whole card clears his fingertip. The Share control opens a rightward flyout with the link to the AskStage audience question page.'],
  vote: ['Ask. Upvote. · Video question · Typed question', 'The link flyout expands into the audience page, and the link row moves into the first question card slot. The narrator describes video, text and optional live invitations; the gold question climbs when votes accumulate.'],
  choose: ['You pick what’s next. · Selected by host', 'The audience titles fade into host titles while the ranked cards stay in place. The host selects the question with a gradual highlight. An iris near the card reveals the painted path, and the illustrated gold token settles in the woman’s raised hand.'],
  request: ['Ask to join the conversation. · You’re in control.', 'The woman follows the lit stones with the question in her raised hand. A brief closing step brings both feet onto the same stone. The velvet barrier blocks the next stone behind her, toward the stage.'],
  approve: ['Approve their question. · Host approves call-in · Caller agrees & joins · Off air · 01 Up next · 02 and 03 Waiting · Caller checks · Co-host briefing · Host brings on air', 'On approval the gate makes a full quarter turn around its fixed right post and parks alongside the steps. The card lifts from her hand, arcs to the guest, and settles in their open hand. The caller agrees and joins the private backstage. The illustrated queue shows the selected caller first, checking the mic and camera, with a co-host briefing her. A deliberate host cue expands her tile onto the live stage.'],
  exchange: ['One question. A real exchange. · What would you do differently?', 'The selected caller fills the live picture; the guest appears in an upper-right inset. Her submitted question is displayed inside the live picture.'],
  audience: ['One question. A real exchange. · What would you do differently?', 'The selected caller fills the live picture; the guest appears in an upper-right inset. The woman asks her submitted question after the on-air badge appears. She leans in as her mouth follows the recorded speech. The guest blinks, nods, and gives a warm smile as the question ends.'],
  brand: ['AskStage.tv · Now you can make the show together.', 'The live picture eases inward. The unclipped AskStage mark fades in, and the wordmark builds left to right just before the name is spoken. The centered tagline fades in with the spoken phrase. The resolved picture holds before the cut.'],
};

function variant(title, audience) {
  const { lines, duration, action, scene, end } = timing(audience);
  const table = lines.map(({ speaker, id, text, at, end }) => {
    const [screen, picture] = details[id];
    return `| ${stamp(at)}–${stamp(end)} | ${speaker} | ${text} | ${screen} | ${picture} |`;
  });
  const cues = [
    ['Woman requests to join', action.request], ['Gate blocks the path', action.control], ['Host approves', action.approval],
    ['Card lifts from hand', action.release], ['Guest catches card', action.arrive], ['Caller joins off air', action.join],
    ['Private queue opens', scene.backstage], ['Caller checks microphone', action.mic], ['Caller checks camera', action.camera],
    ['Co-host briefs caller', action.briefing], ['Host brings caller on air', action.bring], ['Caller tile expands on air', action.onAir],
  ].map(([label, seconds]) => `${stamp(seconds)} ${label}`).join(' · ');
  return [
    `## ${title} · ${duration.toFixed(3)} seconds`, '',
    '| Speech window | Speaker | Spoken line | On-screen text | Picture and transition |',
    '| --- | --- | --- | --- | --- |', ...table, '',
    `**The call-in sequence** · ${cues}.`, '',
    `**Share scene cues** · ${stamp(action.streamKeep)} Keep streaming. · ${stamp(action.streamCardStart)} Card leaves the viewer · ${stamp(streamHandLowerTime(action.streamCardStart, action.streamCardEnd))} Viewer lowers hand · ${stamp(action.streamLink)} Share one link and audience-link flyout · ${stamp(action.streamCardEnd)} Card arrives at the stage.`, '',
    `**Brand hold** · ${stamp(end.brand)}–${stamp(duration)}.`, '',
  ];
}

function faceNotes() {
  const { lines } = timing(true);
  const caller = lines.find(({ id }) => id === 'audience');
  const at = (seconds) => stamp(caller.at + seconds);
  const cues = questionVisemes(caller).map(({ at: time, shape }) => `${at(time)} ${shape}`).join(' · ');
  return [
    '## On-air facial motion', '',
    `The caller settles into a soft resting mouth as her tile expands. Mouth movement follows the audible portion of her existing recording, ${at(questionSpeech.start)}–${at(questionSpeech.end)}. Word-relative mouth cues are manually staged within that window. The slight head lean, tilt and brow lift ease into neutral after the question.`, '',
    `**Caller mouth cues** · ${cues}.`, '',
    `**Guest reactions** · Blink ${at(0.38)}–${at(0.56)}. Attentive nod from ${at(1.18)} with the return starting at ${at(1.63)}. Her smile and small head lift start at ${at(1.44)}, then hold as the picture fades. The painted room stays still while the portraits move.`, '',
  ];
}

const doc = [
  '# AskStage.tv intro film script', '',
  'English. 16:9 at 30 fps. Speech windows and motion cues come from the frame-aligned narration timings.',
  '“AskStage.tv” is pronounced “Ask Stage dot TV.” The illustration depicts the call-in flow.', '',
  ...(hasAudience ? variant('Caller-dialogue cut', true) : []),
  ...variant('Narrator-only comparison', false),
  ...(hasAudience ? faceNotes() : []),
  '## Music', '',
  'Original synthesized music at 116 BPM. Plucked notes follow the opening card and the stream reveal. Kick, bass and shaker enter on the stream beat. The gate closure uses a lower pluck. Rising notes follow card release and arrival, with a separate on-air accent. A sustained chord bed continues under the queue and host transitions. Ducking holds across short narration gaps. Existing short-decay notes taper away under the wordmark, with a quiet final hold.', '',
].join('\n');

writeFileSync(process.argv[2] ?? new URL('../script.md', import.meta.url), doc);
