import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { basename, resolve, dirname } from 'node:path';

if (process.argv.length !== 3) throw new Error('Usage: npm run review -- /path/to/preview.mp4');
const input = resolve(process.argv[2]);
const dir = dirname(input);
const stem = basename(input, '.mp4');
if (!input.endsWith('.mp4')) throw new Error('Input must be an MP4');
const stills = resolve(dir, `${stem}-stills`);
mkdirSync(stills, { recursive: true });
const ffmpeg = (args) => execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', ...args], { stdio: 'inherit' });
const beats = [
  [2.8, 'Raised hand'], [6.7, 'Live Ask Me Anything'], [12.7, 'Share one link'],
  [15.9, 'Ask by video or type'], [19.5, 'Audience votes'], [23.8, 'Host picks'],
  [27.6, 'Request to join'], [32.4, 'Backstage'], [37.9, 'On-air exchange'], [45.2, 'AskStage.tv'],
];
for (const [i, [seconds]] of beats.entries()) {
  const name = `${String(i + 1).padStart(2, '0')}-${seconds}s.png`;
  ffmpeg(['-ss', String(seconds), '-i', input, '-frames:v', '1', '-vf', 'scale=960:540', resolve(stills, name)]);
}
ffmpeg(['-pattern_type', 'glob', '-i', `${stills}/*.png`, '-vf', 'scale=480:270,tile=2x5',
  '-frames:v', '1', resolve(dir, `${stem}-contact.png`)]);
for (const [name, start, length] of [['vote', 14, 10], ['on-air', 30, 9.5]]) {
  ffmpeg(['-ss', String(start), '-i', input, '-t', String(length), '-c:v', 'libx264', '-preset', 'fast', '-threads', '2', '-crf', '19',
    '-c:a', 'aac', '-b:a', '160k', '-movflags', '+faststart', resolve(dir, `${stem}-${name}.mp4`)]);
}
const file = encodeURIComponent(basename(input));
const captions = encodeURIComponent(`${stem}.srt`);
const controls = [[0, 'Start'], ...beats];
const buttons = controls.map(([time, label]) => `<button data-time="${time}">${label}</button>`).join('\n');
const page = `<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>AskStage.tv intro review</title>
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
<main><h1>AskStage.tv intro review</h1><video muted playsinline controls preload="metadata" src="${file}"></video>
<nav aria-label="Review scenes">${buttons}<button id="pause">Pause</button></nav><p><a href="${captions}">English captions</a></p></main>
<script>
const player = document.querySelector('video');
player.defaultMuted = true;
player.muted = true;
document.querySelector('#pause').addEventListener('click', () => player.pause());
document.querySelectorAll('[data-time]').forEach((button) => button.addEventListener('click', () => {
  player.currentTime = Number(button.dataset.time);
  player.play().catch(() => {});
}));
</script></html>
`;
writeFileSync(resolve(dir, 'review.html'), page);
writeFileSync(resolve(dir, `${stem}-review.html`), page);
