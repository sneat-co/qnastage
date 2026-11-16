import { readFileSync } from 'node:fs';

const script = JSON.parse(readFileSync(new URL('../data/script.json', import.meta.url)));
const narration = JSON.parse(readFileSync(new URL('../src/narration.json', import.meta.url)));
const timestamp = (seconds) => new Date(Math.round(seconds * 1000)).toISOString().slice(11, 23).replace('.', ',');

export function srt() {
  return script.lines.map(({ id, at, text }, i) => {
    const next = script.lines[i + 1]?.at ?? script.duration;
    const end = Math.min(next - 0.05, at + narration.lines[id].length + 0.23);
    return `${i + 1}\n${timestamp(at)} --> ${timestamp(end)}\n${text}\n`;
  }).join('\n');
}
