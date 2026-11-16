import { mkdirSync, writeFileSync, existsSync } from 'node:fs';
import { execFileSync, spawnSync } from 'node:child_process';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';
import { timing, stills, hasAudience } from './timing.mjs';
import { scanFrames } from './frame-check.mjs';
import { FPS } from '../src/timeline.mjs';

const root = fileURLToPath(new URL('../', import.meta.url));
const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    scale: { type: 'string', default: '1' },
    concurrency: { type: 'string', default: '3' },
    frames: { type: 'string' },
    excerpt: { type: 'string' },
    baseline: { type: 'boolean' },
    stills: { type: 'boolean' },
    finish: { type: 'boolean' },
    bundle: { type: 'boolean', default: true },
  },
  allowNegative: true,
});
if (positionals.length !== 1 || positionals[0].endsWith('.mp4') || !['0.5', '1', '2'].includes(values.scale)
  || !/^[1-3]$/.test(values.concurrency)) throw new Error('Usage: npm run render -- <output-base> [--scale 0.5|1|2] [--concurrency 1–3] [--frames a-b | --excerpt barrier|backstage|voice|faces|share] [--baseline] [--stills]');
const audience = hasAudience && !values.baseline;
const composition = audience ? 'AskStageIntro' : 'AskStageIntroBaseline';
const timeline = timing(audience);
const { scene, action, duration } = timeline;
const frameRange = (start, end) => `${Math.round(start * FPS)}-${Math.round(end * FPS) - 1}`;
const excerpts = {
  barrier: frameRange(scene.walk - 0.25, scene.backstage - 0.03),
  backstage: frameRange(scene.backstage - 0.35, scene.exchange + 2.0),
  voice: frameRange(action.release - 0.2, scene.together + 0.34),
  faces: frameRange(scene.exchange - 0.34, scene.together + 0.36),
  share: frameRange(scene.stream - 0.18, scene.questions + 0.66),
};
if (values.excerpt && (!excerpts[values.excerpt] || values.frames)) throw new Error('Choose one valid excerpt or frame range');
const frames = values.frames ?? excerpts[values.excerpt];
if (frames && !/^\d+-\d+$/.test(frames)) throw new Error('Frame range must use start-end');
const includedFrames = frames ? Number(frames.split('-')[1]) - Number(frames.split('-')[0]) + 1 : timeline.durationFrames;
if (includedFrames < 1) throw new Error('Frame range has no frames');
const base = resolve(positionals[0]);
const temp = resolve(root, 'out');
const bundle = resolve(temp, 'bundle');
mkdirSync(temp, { recursive: true });
mkdirSync(dirname(base), { recursive: true });
const remotion = (...args) => execFileSync(resolve(root, 'node_modules/.bin/remotion'), args, { cwd: root, stdio: 'inherit' });
const browser = '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const browserFlag = existsSync(browser) ? [`--browser-executable=${browser}`, '--chrome-mode=chrome-for-testing'] : [];
if (values.bundle) remotion('bundle', 'src/index.jsx', `--out-dir=${bundle}`, '--log=error');
if (values.stills) {
  const seconds = stills(timeline).map(([time]) => time);
  const stillDir = `${base}-stills`;
  mkdirSync(stillDir, { recursive: true });
  for (const [index, time] of seconds.entries()) {
    remotion('still', bundle, composition, `${stillDir}/${String(index + 1).padStart(2, '0')}-${time}s.png`,
      `--frame=${Math.round(time * FPS)}`, '--scale=0.5', '--log=error', ...browserFlag);
  }
  process.exit(0);
}

const raw = resolve(temp, `raw-${composition}-${values.scale}-${frames ?? 'full'}.mp4`);
const { scale, concurrency } = values;
const render = (workers) => remotion('render', bundle, composition, raw, `--scale=${scale}`,
  `--concurrency=${workers}`, scale === '2' ? '--crf=14' : '--crf=18',
  ...(frames ? [`--frames=${frames}`] : []), ...browserFlag);
if (!values.finish) render(concurrency);
if (!frames) {
  let flat = scanFrames(raw, includedFrames);
  if (flat.length && !values.finish) {
    console.warn(`Flat frames ${flat.join(', ')}; retrying the render with one worker.`);
    render('1');
    flat = scanFrames(raw, includedFrames);
  }
  if (flat.length) throw new Error(`Render contains flat frames: ${flat.join(', ')}`);
}
const ffmpeg = (args, extra = {}) => execFileSync('ffmpeg', ['-hide_banner', '-nostats', ...args], extra);
const result = spawnSync('ffmpeg', ['-hide_banner', '-nostats', '-i', raw, '-af',
  'loudnorm=I=-16:TP=-2:LRA=11:print_format=json', '-f', 'null', '-'], { encoding: 'utf8' });
if (result.error) throw result.error;
if (result.status !== 0) throw new Error(result.stderr);
const report = result.stderr.match(/\{\s*"input_i"[\s\S]*?\}/);
if (!report) throw new Error('FFmpeg did not return loudness measurements');
const m = JSON.parse(report[0]);
const filter = `loudnorm=I=-16:TP=-2:LRA=11:measured_I=${m.input_i}:measured_TP=${m.input_tp}:measured_LRA=${m.input_lra}:measured_thresh=${m.input_thresh}:offset=${m.target_offset}:linear=true`;
const durationLimit = ['-t', String(frames ? includedFrames / FPS : duration)];
ffmpeg(['-loglevel', 'error', '-y', '-i', raw, ...durationLimit, '-c:v', 'copy', '-af', filter, '-ar', '48000', '-c:a', 'aac',
  '-b:a', '192k', '-movflags', '+faststart', `${base}.mp4`], { stdio: 'inherit' });

if (!frames) {
  const { srt } = await import('./srt.mjs');
  writeFileSync(`${base}.srt`, srt(audience));
  const poster = resolve(temp, 'poster.png');
  remotion('still', bundle, composition, poster, '--frame=35', '--scale=1', '--log=error', ...browserFlag);
  execFileSync('cwebp', ['-quiet', '-q', '84', '-resize', '1280', '0', poster, '-o', `${base}-poster.webp`], { stdio: 'inherit' });
}
