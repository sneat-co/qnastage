import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.dirname(fileURLToPath(import.meta.url));

test('qnastage.app coming-soon site files exist and link to qnastage.tv', () => {
  const html = fs.readFileSync(path.join(root, 'public', 'index.html'), 'utf8');
  const wrangler = fs.readFileSync(path.join(root, 'wrangler.jsonc'), 'utf8');

  assert.match(html, /QnAStage\.app/);
  assert.match(html, /Coming Soon/i);
  assert.match(html, /https:\/\/qnastage\.tv\//);
  assert.match(wrangler, /"name":\s*"qnastage-app-site"/);
  assert.match(wrangler, /"pattern":\s*"qnastage\.app"/);
});
