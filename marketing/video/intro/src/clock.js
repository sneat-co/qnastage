import script from '../data/script.json';
import narration from './narration.json';

export const FPS = 30;
export const duration = script.duration;
export const lines = script.lines.map((line) => ({ ...line, clip: narration.lines[line.id] }));
export const at = Object.fromEntries(lines.map((line) => [line.id, line.at]));

export function cue(id, word, occurrence = 0) {
  const line = lines.find((item) => item.id === id);
  const clean = (value) => value.toLowerCase().replace(/[^a-z]/g, '');
  const match = line.clip.words.filter((entry) => clean(entry.w) === clean(word))[occurrence];
  if (!match) throw new Error(`Missing narration cue: ${id} / ${word}`);
  return line.at + match.t;
}
