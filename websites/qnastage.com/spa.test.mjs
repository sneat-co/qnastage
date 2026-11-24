import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.dirname(fileURLToPath(import.meta.url));

test('qnastage.com SPA files exist and promote qnastage.tv and qnastage.app', () => {
  const html = fs.readFileSync(path.join(root, 'public', 'index.html'), 'utf8');
  const app = fs.readFileSync(path.join(root, 'public', 'app.js'), 'utf8');
  const wrangler = fs.readFileSync(path.join(root, 'wrangler.jsonc'), 'utf8');

  assert.match(html, /https:\/\/qnastage\.tv\//);
  assert.match(html, /qnastage\.com/);
  assert.match(app, /QnAStage\.tv/);
  assert.match(app, /QnAStage\.app/);
  assert.match(app, /Coming soon/i);
  assert.match(wrangler, /"name":\s*"qnastage-com"/);
  assert.match(wrangler, /"pattern":\s*"qnastage\.com"/);
  assert.match(wrangler, /"single-page-application"/);
});
