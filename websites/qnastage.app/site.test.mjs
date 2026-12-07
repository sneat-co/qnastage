import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import worker from './worker.mjs';

const root = path.dirname(fileURLToPath(import.meta.url));

test('qnastage.app worker 301-redirects all GET/HEAD traffic to askstage.tv without loops', async () => {
  const wrangler = fs.readFileSync(path.join(root, 'wrangler.jsonc'), 'utf8');
  assert.match(wrangler, /"name":\s*"qnastage-app-site"/);
  assert.match(wrangler, /"main":\s*"worker\.mjs"/);
  assert.match(wrangler, /"pattern":\s*"qnastage\.app"/);

  for (const [from, want] of [
    ['https://qnastage.app/', 'https://askstage.tv/'],
    ['https://qnastage.app/shows/?lang=es', 'https://askstage.tv/shows/?lang=es'],
  ]) {
    const res = await worker.fetch(new Request(from));
    assert.equal(res.status, 301);
    assert.equal(res.headers.get('Location'), want);
    assert.ok(!want.includes('qnastage.app'));
  }

  const postRes = await worker.fetch(new Request('https://qnastage.app/', { method: 'POST' }));
  assert.equal(postRes.status, 405);
});
