import { timing } from './timing.mjs';

const timestamp = (seconds) => new Date(Math.round(seconds * 1000)).toISOString().slice(11, 23).replace('.', ',');
const clean = (word) => word.toLowerCase().replace(/[^a-z]/g, '');
const splitClips = new Set(['vote', 'approve']);

function wrap(text, limit = 44) {
  const rows = [];
  for (const word of text.split(/\s+/)) {
    const tail = rows.at(-1);
    if (tail && tail.length + word.length + 1 <= limit) rows[rows.length - 1] += ' ' + word;
    else rows.push(word);
  }
  return rows.join('\n');
}

function captionStarts(line) {
  if (line.id === 'brand') {
    const tagline = line.clip.words.find(({ w }) => clean(w) === 'now');
    if (!tagline) throw new Error('Missing closing tagline timing');
    return [{ at: line.at, text: 'AMAStage.tv.' },
      { at: line.at + tagline.t, text: line.text.slice('AMAStage.tv. '.length) }];
  }
  if (!splitClips.has(line.id)) {
    return [{ at: line.at, text: line.speaker === 'Caller' ? `[Caller] ${line.text}` : line.text }];
  }
  let after = 0;
  return line.text.match(/[^.!?]+[.!?]+|[^.!?]+$/g).map((sentence, index) => {
    const text = sentence.trim();
    const first = clean(text.split(/\s+/)[0]);
    const word = line.clip.words.findIndex(({ w }, position) => position >= after && clean(w) === first);
    if (word < 0) throw new Error(`Missing caption cue in ${line.id}: ${first}`);
    after = word + 1;
    return { at: index === 0 ? line.at : line.at + line.clip.words[word].t, text };
  });
}

export function srt(audience) {
  const { lines, duration } = timing(audience);
  const captions = lines.flatMap((line, i) => {
    const next = lines[i + 1]?.at ?? duration;
    const starts = captionStarts(line);
    return starts.map(({ text, at }, j) => ({
      text, at, end: starts[j + 1] ? starts[j + 1].at - 0.03 : Math.min(next - 0.03, line.end + 0.13),
    }));
  });
  return captions.map(({ text, at, end }, i) => `${i + 1}\n${timestamp(at)} --> ${timestamp(end)}\n${wrap(text)}\n`).join('\n');
}
