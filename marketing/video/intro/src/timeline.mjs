export const FPS = 30;

export function buildTimeline(script, narration, includeAudience = false) {
  let next = Math.round((script.lead ?? 0.15) * FPS);
  const lines = script.lines
    .filter(({ only }) => !only || only === (includeAudience ? 'audience' : 'baseline'))
    .map((line) => {
      const clip = narration.lines[line.id];
      if (!clip) throw new Error(`Missing narration clip: ${line.id}`);
      const startFrame = next;
      const frames = Math.ceil(clip.length * FPS);
      const gap = line.gap ?? script.gap ?? 0.2;
      next += frames + Math.round(gap * FPS);
      const end = (startFrame + frames) / FPS;
      return { ...line, at: startFrame / FPS, end, startFrame, frames, clip };
    });

  const last = lines.at(-1);
  const durationFrames = Math.round(last.end * FPS) + Math.round((script.hold ?? 1.95) * FPS);
  const at = Object.fromEntries(lines.map((line) => [line.id, line.at]));
  const end = Object.fromEntries(lines.map((line) => [line.id, line.end]));
  const clean = (value) => value.toLowerCase().replace(/[^a-z]/g, '');

  const cue = (id, word, occurrence = 0) => {
    const line = lines.find((item) => item.id === id);
    const match = line?.clip.words.filter((entry) => clean(entry.w) === clean(word))[occurrence];
    if (!match) throw new Error(`Missing narration cue: ${id} / ${word}`);
    return line.at + match.t;
  };

  const scene = {
    hook: 0,
    ama: at.stage - 0.18,
    stream: at.link - 0.16,
    questions: at.vote - 0.22,
    choose: at.choose - 0.07,
    walk: at.request - 0.18,
    backstage: cue('approve', 'backstage') + 0.34,
    exchange: cue('approve', 'air') + 0.05,
    together: at.together - 0.10,
    brand: at.brand - 0.13,
  };

  const action = {
    streamKeep: cue('link', 'keep'),
    streamLink: cue('link', 'share'),
    streamCardStart: at.link + 0.42,
    streamCardEnd: cue('link', 'link') + 0.21,
    video: cue('vote', 'video') - 0.23,
    typed: cue('vote', 'text') - 0.06,
    vote: cue('vote', 'vote') - 0.07,
    rank: cue('vote', 'hear') - 0.56,
    pick: cue('choose', 'choose') + 0.04,
    request: cue('request', 'join') - 0.04,
    control: cue('request', 'control') - 0.32,
    approval: at.approve + 0.05,
    release: cue('approve', 'request') + 0.04,
    arrive: cue('approve', 'backstage') - 0.47,
    join: cue('approve', 'backstage') - 0.12,
    mic: cue('approve', 'mic'),
    camera: cue('approve', 'camera'),
    briefing: cue('approve', 'co-host'),
    bring: cue('approve', 'bring') + 0.08,
    onAir: cue('approve', 'air') + 0.05,
  };

  return { lines, duration: durationFrames / FPS, durationFrames, at, end, cue, scene, action };
}
