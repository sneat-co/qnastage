import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import worker from './worker.mjs';

const root = path.dirname(fileURLToPath(import.meta.url));

test('qnastage.com worker 301-redirects all GET/HEAD traffic to askstage.tv without loops', async () => {
  const wrangler = fs.readFileSync(path.join(root, 'wrangler.jsonc'), 'utf8');
  assert.match(wrangler, /"name":\s*"qnastage-com"/);
  assert.match(wrangler, /"main":\s*"worker\.mjs"/);
  assert.match(wrangler, /"pattern":\s*"qnastage\.com"/);

  for (const [from, want] of [
    ['https://qnastage.com/', 'https://askstage.tv/'],
    ['https://qnastage.com/pricing/?ref=abc', 'https://askstage.tv/pricing/?ref=abc'],
  ]) {
    const res = await worker.fetch(new Request(from));
    assert.equal(res.status, 301);
    assert.equal(res.headers.get('Location'), want);
    assert.equal(new URL(res.headers.get('Location')).hostname, 'askstage.tv');
  }

  const postRes = await worker.fetch(new Request('https://qnastage.com/', { method: 'POST' }));
  assert.equal(postRes.status, 405);
});
