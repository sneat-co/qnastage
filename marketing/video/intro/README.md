# QnAStage.tv intro film

English creator-facing film. A question travels from the audience, through the
vote ranking and host selection, into one opted-in caller’s on-air exchange.
Viewers continue watching on the creator’s channel. The cards illustrate the
product flow. The source package includes the approved script, cue-aligned
narration for the narrator-only and caller-dialogue cuts, original score, artwork, and fonts. See [script.md](script.md) for the complete timecoded film script.

## Backlog for the next video edit

- [ ] After the on-air exchange, show the caller receiving the host’s thank-you and choosing **Join private follow-up**. Cut back to the host taking the next question while the assigned organizer joins the caller off air. Keep the audience hearing the show throughout. Batch this beat with the next script, narration and caption edit after the private-room journey passes its broadcast and recording checks. [Private follow-up rooms](../../../spec/features/private-follow-up-rooms/README.md)

## Render

Use Node 22 or later, npm, FFmpeg, FFprobe, and cwebp. Install the pinned npm
dependencies from this directory. After installation, the composition renders
from local media. Remotion may provision its renderer browser if a browser is
unavailable. Its command uses a temporary local listener during each render.

```sh
npm ci
npm run render -- out/preview --scale 1 --concurrency 3
npm run review -- out/preview.mp4
node scripts/transitions.mjs out/preview.mp4
npm run render -- out/qnastage-intro-en --scale 2 --concurrency 3
```

The full render produces an H.264 MP4, English SRT, and WebP poster. Scale 1 is
1920×1080, scale 2 is native 3840×2160, and both are 30 fps. FFmpeg finishes the
audio with two-pass loudness normalization targeting −16 LUFS, a −2 dBTP
pre-encode ceiling, and 48 kHz stereo AAC. Review exports fifteen stills, a contact
sheet, two motion excerpts, and a muted local HTML video index. The transition
script samples the encoded MP4 around the five principal handoffs. Open `review.html`
with its sibling MP4 and SRT in the same directory.

- `npm run render -- out/quick --scale 0.5 --excerpt barrier` previews the call-in sequence.
- Use `--excerpt share` to review the live panel, single card flight, and audience-link flyout.
- Use `--excerpt faces` to review the caller’s recorded question and guest reactions.
- Use `--excerpt backstage` to preview the private caller checks and tile expansion.
- Add `--baseline` to render the narrator-only comparison. Use `--excerpt voice` for either cut's dialogue comparison. Pass `--baseline` to the review and transition scripts when reading the baseline cut.
- `npm run render -- out/draft --stills` renders review stills directly from Remotion.
- `npm run studio` opens interactive Remotion Studio.
- `npm run score` rebuilds both sound mixes after cue or narration edits.
- `node scripts/script.mjs` regenerates the timecoded working script for both cuts.
- `npm run narration -- --only stage --transcribe` regenerates and transcribes a single line using the configured ElevenLabs account. Use this only when you intend to call the paid API. Rendering needs no ElevenLabs key.

## Reuse the animation kit

Import from `src/kit.js` in a React/Remotion composition. Copy `src/fonts`
alongside it and put the images from `public/art` under the new project's
Remotion public directory for `Art`, `BackstageSeat`, and `BrandLockup`. `OnAirConversation` uses the camera-facing caller and guest
plates by default and accepts replacement asset paths. Pass a `face` pose
from `conversationFace(t, timing)` to animate the included plates. Replacement
portraits stay static unless given their own landmark geometry. Add the clean plate and separate transparent walker if using
`WalkingSprite` or the full illustrated stage. The kit imports its own font stylesheet. Position components in the frame with
`SafeArea`, and use `snap` to turn a cue in seconds into an eased progress
value.

```jsx
import { useCurrentFrame, useVideoConfig } from 'remotion';
import { QuestionCard, SafeArea, snap } from './src/kit.js';

export function QuestionBeat() {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  return (
    <SafeArea>
      <QuestionCard text="What would you do differently?" type="video" votes={32}
        featured progress={snap(frame / fps, 0.5)} />
    </SafeArea>
  );
}
```

`BrandLockup`, `KineticHeadline`, `QuestionCard`, `VoteCounter`,
`RankedQuestionList`, `StreamFrame`, `StatusBadge`, `BackstageSeat`,
`OnAirSplit`, `SceneTransition`, `EndCard`, `Caption` and `SafeArea` are
independent of this film’s narration. The film schedule and art direction live
in `src/Film.jsx` and `src/scenes.jsx`. Editable copy and gap lengths live in
`data/script.json`. The frame-aligned scheduler, `src/timeline.mjs`, uses word
timings in `src/narration.json` to build the picture, captions and script.
`CardSweep`, `DirectionalReveal` and `PanelMatch` can carry a question or panel
between scenes. `QuestionHandoff`, `VelvetBarrier` and `WalkingSprite` take explicit
coordinates and progress inside a matching SVG stage view box. For example,
`<WalkingSprite pose={walkingPose(seconds, start, stop)} />` preserves each
foot’s planted position between the two main steps and a short closing step.
The gate draws behind the walker, swings to the right, and clears the path
before the card travels to the guest’s hand. In the private backstage,
`PanelMatch` expands the selected portrait into `OnAirConversation` on the host’s cue.
`LiveCrowd` renders the stream artwork and its gesture and card movement;
`SharedStream` pairs that animation with a cue-driven audience-link flyout.

## Media provenance

- Site artwork and wordmark use QnAStage.tv's existing `hero.png`,
  `mark.svg`, and `guides/bring-viewers-on-air-live-ama.webp` from
  `sneat-co/sneat-sites` checkout
  `09b1086a4681a5485d4e2892421c8b328b1eaf02`, under
  `websites/qnastage.tv/public/assets/`. The film mark preserves those paths and adds
  room in the viewBox for the rotated badge. The supplied illustrations are 1200×800. The finished type, transitions, and composition render at
  the requested output resolution.
- `public/art/stream-crowd-clean.png` is a 1536×1024 OpenAI ImageGen removal
  edit of the existing hero illustration. It removes the baked flying card,
  its trail, and the one card to be animated. The remotion SVG uses a single
  cubic Bézier for both the glowing stroke and the animated card position,
  while the source hero used by the opening and AMA scenes stays original.
- In the live stream panel, `crowd-expanded-clean.png` is the cumulative
  ImageGen edit with the moving foreground limbs, cards, and two foreground heads removed.
  `crowd-pilot-actor.png` and `crowd-pilot-cap-arm.png` provide the original
  pilot woman's cutout and the cap viewer's release arm. The other arms and heads
  are clipped from `crowd-pilot-cap-clean.png`. `CrowdSpriteRig` rotates
  the parts at their joints with independent phases. The cap viewer waits
  until the card is in flight, then lowers his hand behind his silhouette.
- The animated artwork was created with OpenAI ImageGen on 2026-11-16
  using the existing `backstage.webp` as the visual reference. The clean
  plate takes out the foreground walker and her card and preserves the lit
  path, stage, recipient and curtain. The separate transparent walker is a
  full-body painted pose without the card. The source outputs are
  `public/art/backstage-clean.png` (1536×1024) and
  `public/art/backstage-walker.png` (1024×1536). The runtime SVG rig softens
  the walker’s residual alpha halo and assembles her animated legs, gold
  question and rotating velvet gate.
- The 1672×941 camera-facing caller, guest, and co-host plates were produced
  with OpenAI ImageGen on 2026-11-16. They are direct-gaze edits of illustrated
  studies informed by the original film’s on-air still and the painted
  backstage art. The production plates are unmirrored, retain original
  microphone and headset placement, and depict fictional participants.
  Backstage checks, co-host briefing and going live are illustrative scenes.
  The on-air animation uses fixed-boundary meshes to move pixels from those
  same caller and guest portraits. The caller lip rig uses recorded word
  timings and hand-staged in-word shapes. The caller leans in and the
  guest blinks, nods and smiles as the question ends. The larger guest inset
  and leftward caller framing preserve both faces. The performance uses the original question audio.
- Inter, Instrument Serif, and IBM Plex Mono are vendored Latin WOFF2 files
  from Fontsource 5.3.0 distributions with their license files in
  `src/fonts`.
- English voice is ElevenLabs public library voice “Jon - Warm & Grounded
  Storyteller” using `eleven_v4` at 1.1×. ElevenLabs Scribe returned “Turn your
  next stream into a live ask me anything” and “QnAStage.tv. Now you can make
  the show together” for the stage and closing lines.
  The 7.60-second submission and vote line, and 8.32-second private
  backstage line, were rerecorded at the same settings for the polish cut.
  Scribe transcribed both approved texts, allowing for punctuation.
  English SRT captions split these takes at the actual sentence cues.
  The one caller line uses public library voice “Alexandra - Conversational and Natural”
  with `eleven_v4` at 1.0×. Scribe returned “What would you do differently?”
- The original 116 BPM score in `scripts/score.mjs` uses synthesized
  plucks, kicks, claps, shaker, bass, and a sustained chord bed. The music
  holds its attenuation across short speech gaps. The existing short-decay notes taper under the closing narration. Music
  gain never rises in the closing scene, and the final hold is quiet. Narration and export tooling follows the CommittedMe intro in
  `sneat-co/commitius` checkout
  `31011c25611c2b7a27ec05164bcb4ccca4e01f1e`, under
  `marketing/video/intro/`.

Full renders scan every decoded frame for near-flat single-color output. A
failed scan retries once with one render worker before mastering audio.
