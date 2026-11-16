const clamp = (value) => Math.max(0, Math.min(1, value));
const smooth = (value) => {
  const p = clamp(value);
  return p * p * (3 - 2 * p);
};

const mouth = {
  original: { spread: 1, drop: 0 },
  rest: { spread: 0.95, drop: -0.96 },
  rounded: { spread: 0.66, drop: -0.21 },
  open: { spread: 1.01, drop: 0.53 },
  narrow: { spread: 0.82, drop: -0.57 },
  wide: { spread: 1.12, drop: -0.16 },
  lipBite: { spread: 0.98, drop: -0.68 },
};

// These bounds are from the shipped MP3, measured without changing its scheduled slot.
export const questionSpeech = { start: 0.081, end: 1.636 };

const wordGestures = [
  [[0, 'rounded'], [0.36, 'open'], [0.84, 'narrow']],
  [[0.16, 'rounded'], [0.69, 'narrow']],
  [[0.12, 'wide'], [0.52, 'rounded']],
  [[0.12, 'narrow'], [0.59, 'rounded']],
  [[0.03, 'narrow'], [0.17, 'wide'], [0.35, 'lipBite'], [0.51, 'open'], [0.65, 'narrow'], [0.79, 'wide'], [0.97, 'rest']],
];

export function questionVisemes(line) {
  if (!line) return [];
  const { clip } = line;
  if (clip.words.length !== wordGestures.length) throw new Error('The on-air question needs five word timings');
  return [
    { at: questionSpeech.start - 0.035, shape: 'rest' },
    ...clip.words.flatMap(({ t }, index) => {
      const start = index === 0 ? questionSpeech.start : t;
      const end = clip.words[index + 1]?.t ?? Math.min(clip.length, questionSpeech.end);
      return wordGestures[index].map(([progress, shape]) => ({ at: start + (end - start) * progress, shape }));
    }),
    { at: questionSpeech.end, shape: 'rest' },
  ];
}

function lerpMouth(from, to, progress) {
  return {
    spread: from.spread + (to.spread - from.spread) * progress,
    drop: from.drop + (to.drop - from.drop) * progress,
  };
}

function pulse(t, from, peak, to) {
  if (t <= from || t >= to) return 0;
  return t <= peak ? smooth((t - from) / (peak - from)) : 1 - smooth((t - peak) / (to - peak));
}

export function conversationFace(t, timing) {
  const line = timing.lines.find(({ id }) => id === 'audience');
  const elapsed = t - timing.scene.exchange;
  const speech = line ? t - line.at : -1;
  const reaction = line ? speech : elapsed - 0.85;
  let caller = lerpMouth(mouth.original, mouth.rest, smooth((elapsed - 0.18) / 0.26));
  if (line && speech >= 0 && speech <= line.clip.length) {
    const cues = questionVisemes(line);
    const last = Math.max(0, cues.findLastIndex(({ at }) => at <= speech));
    const current = cues[last];
    const upcoming = cues[last + 1];
    caller = upcoming
      ? lerpMouth(mouth[current.shape], mouth[upcoming.shape], smooth((speech - current.at) / (upcoming.at - current.at)))
      : mouth[current.shape];
  }

  return {
    caller: {
      ...caller,
      lean: line ? pulse(speech, -0.2, 0.38, 2.12) : 0,
      tilt: line ? pulse(speech, 0.02, 0.82, 2.15) : 0,
      brow: line ? pulse(speech, 0.04, 0.24, 0.56) : 0,
    },
    listener: {
      blink: pulse(reaction, 0.38, 0.46, 0.56),
      nod: pulse(reaction, 1.18, 1.63, 2.36),
      breath: 0.5 - 0.5 * Math.cos(Math.max(0, elapsed) * 2.3),
      smile: line ? smooth((reaction - 1.44) / 0.44) : 0,
    },
  };
}
