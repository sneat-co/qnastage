import React from 'react';
import { Composition, registerRoot } from 'remotion';
import { Film } from './Film.jsx';
import { FPS, duration } from './clock.js';

function Root() {
  return <Composition id="AskStageIntro" component={Film} width={1920} height={1080} fps={FPS} durationInFrames={Math.round(duration * FPS)} />;
}
registerRoot(Root);
