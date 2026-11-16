// Finds the ElevenLabs key without ever printing it (adapted from datatug/backstage
// marketing/video-series/_engine/key.mjs). The SDK reads ELEVENLABS_API_KEY from the environment;
// this loads it from a stable file OUTSIDE any worktree (worktree cleanups delete ignored files):
//
//   ~/.config/elevenlabs/api.env   one line, ELEVENLABS_API_KEY=..., mode 0600  (primary)
//   .env.local (this folder)       same format, git-ignored                      (fallback)
//
// An ELEVENLABS_API_KEY already in the environment wins. Never commit, paste or echo the value.
import { existsSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

export const KEY_FILE = join(homedir(), '.config', 'elevenlabs', 'api.env');
const FALLBACK = join(dirname(fileURLToPath(import.meta.url)), '..', '.env.local');

/** True when a key is available; loads it into process.env first. Says how to fix it otherwise. */
export function requireKey({ quiet = false } = {}) {
  if (!process.env.ELEVENLABS_API_KEY) {
    for (const file of [KEY_FILE, FALLBACK]) {
      if (existsSync(file)) {
        try { process.loadEnvFile(file); } catch { /* unreadable: try the next one */ }
        if (process.env.ELEVENLABS_API_KEY) break;
      }
    }
  }
  if (process.env.ELEVENLABS_API_KEY) return true;
  if (!quiet) console.error(`missing ELEVENLABS_API_KEY: create ${KEY_FILE} (mode 0600) with one line ELEVENLABS_API_KEY=<key>.`);
  return false;
}
