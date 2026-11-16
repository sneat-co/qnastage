import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { basename, resolve, dirname } from 'node:path';
import { parseArgs } from 'node:util';
import { stills as stillList, timing } from './timing.mjs';

const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: { baseline: { type: 'boolean' }, clip: { type: 'boolean' }, title: { type: 'string' } },
});
if (positionals.length !== 1 || !positionals[0].endsWith('.mp4')) {
  throw new Error('Usage: npm run review -- /path/to/preview.mp4 [--baseline | --clip] [--title name]');
}
const input = resolve(positionals[0]);
const dir = dirname(input);
const stem = basename(input, '.mp4');
const t = timing(values.baseline ? false : undefined);
const { scene, action } = t;
const ffmpeg = (args) => execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', ...args], { stdio: 'inherit' });

const beats = values.clip ? [[0, 'Start']] : [[0, 'Start'], ...stillList(t)];
if (!values.clip) {
  const stillDir = resolve(dir, `${stem}-stills`);
  mkdirSync(stillDir, { recursive: true });
  for (const [i, [seconds]] of beats.entries()) {
    if (i === 0) continue;
    const name = `${String(i).padStart(2, '0')}-${seconds}s.png`;
    ffmpeg(['-ss', String(seconds), '-i', input, '-frames:v', '1', '-vf', 'scale=960:540', resolve(stillDir, name)]);
  }
  ffmpeg(['-pattern_type', 'glob', '-i', `${stillDir}/*.png`, '-vf', 'scale=480:270,tile=3x5',
    '-frames:v', '1', resolve(dir, `${stem}-contact.png`)]);
  for (const [name, start, end] of [['vote', scene.questions, scene.walk + 0.45], ['on-air', action.control - 0.6, scene.together + 0.3]]) {
    ffmpeg(['-ss', String(start), '-i', input, '-t', String(end - start), '-c:v', 'libx264', '-preset', 'fast', '-threads', '2',
      '-crf', '19', '-c:a', 'aac', '-b:a', '160k', '-movflags', '+faststart', resolve(dir, `${stem}-${name}.mp4`)]);
  }
}
const escape = (value) => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
const file = encodeURIComponent(basename(input));
const captions = encodeURIComponent(`${stem}.srt`);
const title = escape(values.title ?? 'AskStage.tv intro review');
const buttons = beats.map(([time, label]) => `<button data-time="${time}">${escape(label)}</button>`).join('\n');
const page = `<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>${title}</title>
<style>
body{margin:0;background:#211329;color:#fff6e9;font:17px system-ui}
main{max-width:1120px;margin:auto;padding:24px}
h1{font:400 32px Georgia,serif}
video{display:block;width:100%;max-height:72vh;background:#110b17}
nav{display:flex;flex-wrap:wrap;gap:10px;margin-top:16px}
button{font:inherit;background:#4f305f;color:#fff6e9;padding:9px 13px;border:1px solid #a579b8;border-radius:6px;cursor:pointer}
button:focus-visible{outline:2px solid #ffc78e}
a{color:#ffc78e}
</style>
<main><h1>${title}</h1><video muted playsinline controls preload="metadata" src="${file}"></video>
<nav aria-label="Review scenes">${buttons}${values.clip ? '<button data-time="0" data-rate="0.25">Slow ¼ speed</button><button data-time="0" data-loop="true">Loop normal speed</button>' : ''}<button id="pause">Pause</button></nav>
${values.clip ? '' : `<p><a href="${captions}">English captions</a></p>`}</main>
<script>
const player = document.querySelector('video');
player.defaultMuted = true;
player.muted = true;
document.querySelector('#pause').addEventListener('click', () => {
  player.pause();
  player.loop = false;
});
document.querySelectorAll('[data-time]').forEach((button) => button.addEventListener('click', () => {
  player.playbackRate = Number(button.dataset.rate ?? 1);
  player.loop = button.dataset.loop === 'true';
  player.currentTime = Number(button.dataset.time);
  player.muted = true;
  player.play().catch(() => {});
}));
</script></html>
`;
if (!values.clip) writeFileSync(resolve(dir, 'review.html'), page);
writeFileSync(resolve(dir, `${stem}-review.html`), page);
