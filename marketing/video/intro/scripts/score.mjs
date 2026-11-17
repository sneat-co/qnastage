import { mkdirSync } from 'node:fs';
import { hasAudience, timing } from './timing.mjs';
import { spawnSync } from 'node:child_process';

const output = new URL('../public/audio/', import.meta.url);
mkdirSync(output, { recursive: true });

const rate = 44100;
const bpm = 116;
const beat = 60 / bpm;
for (const audience of hasAudience ? [false, true] : [false]) renderScore(audience);

function renderScore(audience) {
  const { duration, lines, scene, action, end } = timing(audience);
  const frames = Math.round(rate * duration);
  const left = new Float32Array(frames);
  const right = new Float32Array(frames);
  const tau = 2 * Math.PI;
  const hz = (note) => 440 * 2 ** ((note - 69) / 12);
  let seed = 43870025;
  function noise() {
    seed = (Math.imul(1664525, seed) + 1013904223) >>> 0;
    return 2 * seed / 4294967296 - 1;
  }

  function note(start, duration, pan, sample) {
    const base = Math.round(start * rate);
    const length = Math.min(Math.round(rate * duration), frames - base);
    for (let i = 0; i < length; i += 1) {
      const value = sample(i / rate);
      left[base + i] += value * (1 - pan * 0.4);
      right[base + i] += value * (1 + pan * 0.4);
    }
  }

  function pluck(start, pitch, gain, pan) {
    const frequency = hz(pitch);
    note(start, 1.15, pan, (t) => {
      const phase = tau * frequency * t;
      const attack = Math.min(1, 170 * t);
      const tail = Math.exp(-5.6 * t);
      return gain * attack * tail * (Math.sin(phase) + 0.23 * Math.exp(-6 * t) * Math.sin(2 * phase));
    });
  }

  function bass(start, pitch, gain) {
    note(start, beat * 0.9, 0, (t) => {
      const phase = tau * hz(pitch) * t;
      const envelope = Math.min(1, t * 70) * Math.exp(-5 * t);
      return gain * envelope * (Math.sin(phase) + 0.18 * Math.sin(2 * phase));
    });
  }

  function drum(start, kind, gain) {
    let previous = 0;
    note(start, kind === 'kick' ? 0.22 : 0.13, kind === 'shake' ? 0.4 : 0, (t) => {
      if (kind === 'kick') {
        const phase = tau * (50 * t + 1.28 * (1 - Math.exp(-38 * t)));
        return gain * Math.min(1, 250 * t) * Math.exp(-21 * t) * Math.sin(phase);
      }
      const raw = noise();
      const filtered = raw - previous;
      previous = 0.45 * raw + 0.55 * previous;
      const attack = Math.min(1, 280 * t);
      const envelope = Math.exp(-(kind === 'shake' ? 37 : 30) * t);
      return gain * filtered * envelope * attack;
    });
  }

  const harmony = [
    { bass: 45, notes: [69, 72, 76, 79] },
    { bass: 41, notes: [65, 69, 72, 76] },
    { bass: 48, notes: [67, 72, 76, 79] },
    { bass: 43, notes: [67, 71, 74, 81] },
  ];

  // Keep a low chord bed between plucks. Adjacent chords overlap gently
  // on the same beat grid, so a visual cut never changes the score's floor.
  for (let bar = 0; bar * 8 * beat < scene.brand; bar += 1) {
    const start = 0.12 + bar * 8 * beat;
    const length = Math.min(8 * beat + 0.36, scene.brand - start);
    const chord = harmony[bar % harmony.length];
    for (const [i, pitch] of chord.notes.slice(0, 3).entries()) {
      const frequency = hz(pitch - 12);
      note(start, length, (i - 1) * 0.42, (t) => {
        const attack = Math.min(1, t / 0.36);
        const release = Math.min(1, (length - t) / 0.36);
        return 0.024 * attack * release * Math.sin(tau * frequency * t);
      });
    }
  }

  const lastNote = end.brand - 1.45;
  for (let step = 0; ; step += 1) {
    const start = 0.12 + step * beat;
    if (start >= lastNote) break;
    const index = step % 4;
    const chord = harmony[Math.floor(step / 8) % harmony.length];
    const full = start >= scene.stream - 0.3;
    const closing = start >= scene.brand - 0.3;
    bass(start, chord.bass + (index === 3 ? 12 : 0), closing ? 0.05 : full ? 0.12 : 0.065);
    const pitch = chord.notes[[0, 2, 1, 3][index]] - (closing ? 12 : 0);
    pluck(start + (index === 2 ? beat / 2 : 0), pitch, closing ? 0.031 : full ? 0.095 : 0.081, index % 2 ? 0.6 : -0.56);
    if (full && !closing) {
      if (index === 0 || index === 2) drum(start, 'kick', 0.18);
      if (index === 1 || index === 3) drum(start, 'clap', 0.068);
      drum(start + beat / 2, 'shake', index % 2 ? 0.035 : 0.026);
    }
  }

  for (const [time, pitches] of [
    [scene.ama, [76, 81]], [scene.stream, [72, 79]], [action.rank, [74, 81]],
    [scene.walk, [74, 81]], [action.control, [57, 69]], [action.approval, [72, 76]],
    [action.release, [72, 76, 81]], [action.arrive, [81, 84]], [action.onAir, [76, 84]],
  ]) {
    for (const [i, pitch] of pitches.entries()) pluck(time + i * 0.075, pitch, 0.12, -0.58 + i * 0.53);
  }

  const speech = lines.map(({ at, end, speaker }) => [at - 0.08, end + 0.13, speaker === 'Caller' ? 0.29 : 0.45]);
  // Hold attenuation across short pauses, rather than recovering just
  // before the next line. Keep the caller's deeper ducking unchanged.
  for (let i = 1; i < speech.length; i += 1) {
    const previous = speech[i - 1];
    const current = speech[i];
    if (current[0] - previous[1] <= 0.12) previous[1] = Math.max(previous[1], current[0]);
  }
  const delay = Math.floor(rate * 0.119);
  const pcm = Buffer.alloc(frames * 4);
  const tailEnd = end.brand + 0.34;
  let duck = 1;
  for (let i = 0; i < frames; i += 1) {
    const t = i / rate;
    const voice = speech.find(([start, end]) => t >= start && t <= end);
    const closing = t >= scene.brand;
    const target = closing ? Math.min(duck, 0.45) : voice ? voice[2] : 1;
    duck += (target - duck) * (voice || closing ? 0.00040 : 0.00011);
    const tail = Math.max(0, Math.min(1, (tailEnd - t) / (tailEnd - scene.brand)));
    const fade = Math.min(1, t * 10) * tail;
    const spreadLeft = i >= delay ? right[i - delay] * 0.16 : 0;
    const spreadRight = i >= delay ? left[i - delay] * 0.16 : 0;
    pcm.writeInt16LE(Math.round(Math.tanh((left[i] + spreadLeft) * duck * fade) * 32767), i * 4);
    pcm.writeInt16LE(Math.round(Math.tanh((right[i] + spreadRight) * duck * fade) * 32767), i * 4 + 2);
  }

  const convert = spawnSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y',
    '-f', 's16le', '-ar', String(rate), '-ac', '2', '-i', '-', '-b:a', '192k', new URL(audience ? 'score-ensemble.mp3' : 'score.mp3', output).pathname], {
    input: pcm, stdio: ['pipe', 'inherit', 'inherit'],
  });
  if (convert.error) throw convert.error;
  if (convert.status !== 0) process.exit(convert.status ?? 1);
}
