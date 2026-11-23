import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.dirname(fileURLToPath(import.meta.url));

test('amastage.com SPA files exist and promote amastage.tv and amastage.app', () => {
  const html = fs.readFileSync(path.join(root, 'public', 'index.html'), 'utf8');
  const app = fs.readFileSync(path.join(root, 'public', 'app.js'), 'utf8');
  const wrangler = fs.readFileSync(path.join(root, 'wrangler.jsonc'), 'utf8');

  assert.match(html, /https:\/\/amastage\.tv\//);
  assert.match(html, /amastage\.com/);
  assert.match(app, /AMAStage\.tv/);
  assert.match(app, /AMAStage\.app/);
  assert.match(app, /Coming soon/i);
  assert.match(wrangler, /"name":\s*"amastage-com"/);
  assert.match(wrangler, /"pattern":\s*"amastage\.com"/);
  assert.match(wrangler, /"single-page-application"/);
});
