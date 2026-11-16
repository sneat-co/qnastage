import { execFileSync } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { basename, dirname, resolve } from 'node:path';
import { FPS } from '../src/timeline.mjs';
import { timing } from './timing.mjs';

if (process.argv.length < 3 || !process.argv[2].endsWith('.mp4')) {
  throw new Error('Usage: node scripts/transitions.mjs /path/to/preview.mp4 [--baseline]');
}
const input = resolve(process.argv[2]);
const { scene } = timing(process.argv.includes('--baseline') ? false : undefined);
const output = resolve(dirname(input), `${basename(input, '.mp4')}-transitions`);
const beats = [
  ['1-stage-into-stream', scene.stream],
  ['2-page-into-queue', scene.questions],
  ['3-chosen-card-into-walk', scene.walk],
  ['4-stage-into-backstage', scene.backstage],
  ['5-up-next-into-live', scene.exchange],
];
const ffmpeg = (...args) => execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', ...args], { stdio: 'inherit' });
const offsets = [-0.2, -0.06, 0.07, 0.20, 0.36, 0.60];
mkdirSync(output, { recursive: true });

for (const [name, start] of beats) {
  const folder = resolve(output, name);
  mkdirSync(folder, { recursive: true });
  for (const [i, offset] of offsets.entries()) {
    const time = Math.round((start + offset) * FPS) / FPS;
    ffmpeg('-ss', String(time), '-i', input, '-frames:v', '1', '-vf', 'scale=640:360',
      resolve(folder, `${i + 1}-${time.toFixed(2)}s.png`));
  }
  ffmpeg('-pattern_type', 'glob', '-i', `${folder}/*.png`, '-vf', 'scale=480:270,tile=3x2',
    '-frames:v', '1', resolve(output, `${name}.png`));
}
