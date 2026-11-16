# AskStage.tv intro film

English creator-facing film. A question travels from the audience, through the
vote ranking and host selection, into one opted-in caller’s on-air exchange.
Viewers continue watching on the creator’s channel. The cards illustrate the
product flow. The source package includes the approved script, cue-aligned
narration, original score, artwork, and fonts.

## Render

Use Node 22 or later, npm, FFmpeg, FFprobe, and cwebp. Install the pinned npm
dependencies from this directory. After installation, the composition renders
from local media. Remotion may provision its renderer browser if a browser is
unavailable. Its command uses a temporary local listener during each render.

```sh
npm ci
npm run render -- out/preview --scale 1 --concurrency 3
npm run review -- out/preview.mp4
npm run render -- out/askstage-intro-en --scale 2 --concurrency 3
```

The full render produces an H.264 MP4, English SRT, and WebP poster. Scale 1 is
1920×1080, scale 2 is native 3840×2160, and both are 30 fps. FFmpeg finishes the
audio with two-pass loudness normalization targeting −16 LUFS, a −2 dBTP
pre-encode ceiling, and 48 kHz stereo AAC. Review exports ten stills, a contact
sheet, two motion excerpts, and a local HTML video index. Open `review.html`
with its sibling MP4 and SRT in the same directory.

- `npm run render -- out/quick --scale 0.5 --frames 900-1184` previews only the call-in sequence.
- `npm run render -- out/draft --stills` renders review stills directly from Remotion.
- `npm run studio` opens interactive Remotion Studio.
- `npm run score` rebuilds the score after cue or narration edits.
- `npm run narration -- --only stage --transcribe` regenerates and transcribes a single line using the configured ElevenLabs account. Use this only when you intend to call the paid API. Rendering needs no ElevenLabs key.

## Reuse the animation kit

Import from `src/kit.js` in a React/Remotion composition. Copy `src/fonts`
alongside it and put the images from `public/art` under the new project's
Remotion public directory for `Art`, `BackstageSeat`, and `BrandLockup`. The
kit imports its own font stylesheet. Position components in the frame with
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
in `src/Film.jsx` and `src/scenes.jsx`. Editable copy and clip starts live in
`data/script.json`. Word timings in `src/narration.json` drive the effect cues.

## Media provenance

- Site artwork and wordmark use AskStage.tv's existing `hero.png`,
  `mark.svg`, and `guides/bring-viewers-on-air-live-ama.webp` from
  `sneat-co/sneat-sites` checkout
  `09b1086a4681a5485d4e2892421c8b328b1eaf02`, under
  `websites/askstage.tv/public/assets/`. The supplied illustration sources
  are 1200×800. The finished type, transitions, and composition render at
  the requested output resolution.
- Split-screen portraits and question overlays are original illustrations for
  this film. They depict example participants using the product.
- Inter, Instrument Serif, and IBM Plex Mono are vendored Latin WOFF2 files
  from Fontsource 5.3.0 distributions with their license files in
  `src/fonts`.
- English voice is ElevenLabs public library voice “Jon - Warm & Grounded
  Storyteller” using `eleven_v4` at 1.1×. The revised stage line and the
  final brand line were checked with ElevenLabs Scribe. Scribe returned
  “Turn your next stream into a live ask me anything” and “Askstage.tv”.
- The original 116 BPM score in `scripts/score.mjs` uses synthesized
  plucks, kicks, claps, shaker, bass, and a voice ducking envelope. It uses
  no samples. Narration and export tooling follows the CommittedMe intro in
  `sneat-co/commitius` checkout
  `31011c25611c2b7a27ec05164bcb4ccca4e01f1e`, under
  `marketing/video/intro/`.
