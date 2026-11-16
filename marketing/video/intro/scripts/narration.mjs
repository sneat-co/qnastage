#!/usr/bin/env node
// Generates the narration with ElevenLabs: one clip per voiced line of data/script[.ru].json, with
// character timings, into public/narration/<lang>/ plus src/narration[.ru].json (the manifest the
// film times itself from). Adapted from datatug/backstage marketing/video-series/in-30.
//
//   npm run narration [-- --lang ru] [-- --only circle,cta] [-- --transcribe]
//
// --transcribe sends each new clip back through ElevenLabs speech-to-text and prints what it heard:
// the check that "CommittedMe" and "committedme.com" are pronounced right (qa.md).
// The key is loaded by scripts/key.mjs (never printed).
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { requireKey } from './key.mjs';

if (!requireKey()) process.exit(2);
const { ElevenLabsClient } = await import('@elevenlabs/elevenlabs-js');
const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const args = process.argv.slice(2);
const lang = args.includes('--lang') ? args[args.indexOf('--lang') + 1] : 'en';
const sfx = lang === 'en' ? '' : `.${lang}`;
const script = JSON.parse(readFileSync(join(root, `data/script${sfx}.json`), 'utf8'));
const only = args.includes('--only') ? args[args.indexOf('--only') + 1].split(',') : null;
const transcribe = args.includes('--transcribe');
const spoken = (line) => line?.say ?? line?.text;

const manifestPath = join(root, `src/narration${sfx}.json`);
const previous = existsSync(manifestPath) ? JSON.parse(readFileSync(manifestPath, 'utf8')) : null;
const same = previous && previous.voiceId === script.voice.id && previous.modelId === script.voice.model;
// A new voice re-records every line: refuse a partial run that would drop the others' clips.
if (previous && !same && only) { console.error('the voice or model changed: run without --only to re-record every line'); process.exit(2); }
const manifest = { voiceId: script.voice.id, voiceName: script.voice.name, modelId: script.voice.model, lines: same ? previous.lines : {} };
const sub = `narration/${lang}`;
mkdirSync(join(root, 'public', sub), { recursive: true });
const client = new ElevenLabsClient();

const voiced = script.lines.filter((l) => l.dur === undefined);
for (const [i, line] of voiced.entries()) {
  if (only && !only.includes(line.id)) continue;
  // Neighbouring lines go in as context, so separate clips keep one continuous tone.
  const voice = line.speaker === 'Caller' ? script.audienceVoice : script.voice;
  const body = await client.textToSpeech.convertWithTimestamps(voice.id, {
    text: spoken(line),
    modelId: voice.model,
    outputFormat: 'mp3_44100_128',
    languageCode: voice.language,
    previousText: voiced[i - 1]?.speaker === line.speaker ? spoken(voiced[i - 1]) : undefined,
    nextText: voiced[i + 1]?.speaker === line.speaker ? spoken(voiced[i + 1]) : undefined,
    ...(voice.settings ? { voiceSettings: voice.settings } : {}),
  });
  const audio = Buffer.from(body.audioBase64, 'base64');
  writeFileSync(join(root, 'public', sub, `${line.id}.mp3`), audio);
  const a = body.alignment;
  const words = [];
  let word = '';
  let start = 0;
  a.characters.forEach((c, k) => {
    if (/\s/.test(c)) {
      if (word) words.push({ w: word, t: start });
      word = '';
    } else {
      if (!word) start = a.characterStartTimesSeconds[k];
      word += c;
    }
  });
  if (word) words.push({ w: word, t: start });
  manifest.lines[line.id] = { file: `${sub}/${line.id}.mp3`, text: spoken(line), voiceId: voice.id, length: a.characterEndTimesSeconds.at(-1), words };
  writeFileSync(manifestPath, `${JSON.stringify(manifest, null, 1)}\n`);
  console.log(`${line.id}: ${manifest.lines[line.id].length.toFixed(2)} s`);
  if (transcribe) {
    const heard = await client.speechToText.convert({ file: new Blob([audio], { type: 'audio/mpeg' }), modelId: 'scribe_v1', languageCode: voice.language });
    console.log(`  heard: ${heard.text}`);
  }
}
