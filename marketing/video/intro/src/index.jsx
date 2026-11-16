import React from 'react';
import { Composition, registerRoot } from 'remotion';
import { Film } from './Film.jsx';
import { buildTimeline, FPS } from './timeline.mjs';
import script from '../data/script.json';
import narration from './narration.json';

function Root() {
  return [false, true].filter((audience) => !audience || narration.lines.audience).map((audience) => (
    <Composition key={String(audience)} id={audience ? 'AskStageIntro' : 'AskStageIntroBaseline'} component={Film}
      defaultProps={{ audience }} width={1920} height={1080} fps={FPS}
      durationInFrames={buildTimeline(script, narration, audience).durationFrames} />
  ));
}
registerRoot(Root);
