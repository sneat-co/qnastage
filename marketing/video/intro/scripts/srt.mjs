import { timing } from './timing.mjs';

const timestamp = (seconds) => new Date(Math.round(seconds * 1000)).toISOString().slice(11, 23).replace('.', ',');

export function srt(audience) {
  const { lines, duration } = timing(audience);
  return lines.map(({ at, end, text, speaker }, i) => {
    const next = lines[i + 1]?.at ?? duration;
    const stop = Math.min(next - 0.03, end + 0.13);
    const caption = speaker === 'Caller' ? `[Caller] ${text}` : text;
    return `${i + 1}\n${timestamp(at)} --> ${timestamp(stop)}\n${caption}\n`;
  }).join('\n');
}
