# Dormant app Worker: local runtime acceptance

`wrangler.jsonc` configures a separate Worker named `amastage-app`, suitable for
a future marketing Worker's service binding. It contains no public route,
custom domain, account ID, secret, or deployment workflow. Both `workers_dev`
and `preview_urls` are false. Committing this file does not activate a service.
Do not invoke deployment commands as part of this acceptance procedure.

The config deliberately makes the Worker run before assets, disables automatic
HTML rewriting/fallback, and binds only the stager's `browser/` directory.
`receipt.json` and the preserved license notice remain outside that directory.
The compatibility date matches the existing marketing baseline, `2025-01-01`;
the JavaScript handler uses standard Request/Response APIs without new platform
compatibility flags. This does not change the marketing Worker's configuration.

## Prerequisites and exact bytes

Run from this task's repository root, preferring an **already installed, pinned**
Wrangler and Node. Record the Wrangler, workerd and Node versions and the installed Wrangler
package's `config-schema.json` SHA-256. Validate this config with that actual
version. If unavailable, use an isolated pinned test-tool setup only where the
environment's resource policy permits it, without changing Cloudflare accounts
or settings. Do not silently change runtime settings to get a pass. Record a
schema or startup refusal as a validation result, not a deployment cue.

Use an unchanged immutable artifact selected and verified independently. For
the first acceptance run, the existing PR #75 artifact is:

| Identity            | Value                                                              |
| ------------------- | ------------------------------------------------------------------ |
| Reviewed head       | `24932a7c0160a022289e51eb309bce5610aca260`                         |
| Reviewed/built tree | `44735f3676099cbc18252da7c7862a73d488ea45`                         |
| Built merge commit  | `dba76a0f259bf054b40d6993b5f8e0bcb725c261`                         |
| Run / artifact      | `44071448307` / `14323840668`                                      |
| ZIP SHA-256         | `91047b123c5506453bf0f08a1f63498afd38dc4fbc7b161da927b1fde52b1e8e` |
| Payload SHA-256     | `90e7e67fa64c80bf6a56ec2935cdc55a2e16dc441653e303c8dfdc5d54bf053b` |
| Index SHA-256       | `534b640457eb274388b324ecdfa3a4d672358b1d2eb1f715f00a2f381af42a86` |

Its index already contains `<base href="/app/">`. Do not modify it, rebuild it,
or substitute the older root-base #72/#73 payload. Keep the original ZIP and
independently verified selection JSON outside the source checkout.

Stage into the config's exact directory, which is covered by the repository's
existing `dist/` ignore. The destination must be new; preserve prior acceptance
outputs instead of deleting or overwriting them to make this command succeed.

```sh
mkdir -p dist
wb run -- python3 deploy/amastage-app/stage_artifact.py \
  --archive /absolute/private/artifact.zip \
  --selection /absolute/private/selection.json \
  --destination dist/amastage-app-staged
```

The offline stager's selection remains trusted input. Its successful validation
is not an authenticated promotion decision; see the adjacent staging README.

## Start only the local runtime

Set `WRANGLER` to the existing absolute executable path and `RUNTIME_STATE` to a
new private directory outside source Git. Neither variable is a token. Confirm
the following flags in that installed version's help before starting it.

```sh
"$WRANGLER" --version
"$WRANGLER" dev --help
WRANGLER_SEND_METRICS=false wb run -- "$WRANGLER" dev \
  --local --config deploy/amastage-app/wrangler.jsonc \
  --ip 127.0.0.1 --port 8791 --local-protocol http \
  --persist-to "$RUNTIME_STATE"
```

Keep this foreground process's PID and startup output. Do not add `--remote`,
log in, create a route, provide a deployment token, or change account settings.
Stop this exact owned local process when acceptance finishes. A busy port is
not permission to stop another process: choose a free loopback port and update
the test origin consistently.

## Probe actual ASSETS/workerd behavior

After the local runtime reports ready, run this Node-only probe from a second
terminal at the same repository root. It makes HTTP requests only to loopback;
there are no browser, authentication, camera, or room-provider calls. Save its
JSON output alongside the startup log and staged receipt.

```sh
wb run -- node --input-type=module <<'JS'
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { get as httpGet } from 'node:http';

const origin = 'http://127.0.0.1:8791';
const get = (path, method = 'GET', accept = 'text/html') => fetch(origin + path, {
  method, redirect: 'manual', headers: { Accept: accept },
  signal: AbortSignal.timeout(10000),
});
const hash = (bytes) => createHash('sha256').update(bytes).digest('hex');
const index = await readFile('dist/amastage-app-staged/browser/index.html');
assert.match(index.toString(), /<base href="\/app\/">/);
const redirect = await get('/app?return=%2Fmy&x=1');
assert.equal(redirect.status, 308);
assert.equal(redirect.headers.get('location'), origin + '/app/?return=%2Fmy&x=1');

for (const path of ['/app/', '/app/studio/show/bcdf23?view=room', '/app/login', '/app/sign-in-from-email-link']) {
  const response = await get(path);
  assert.equal(response.status, 200, path);
  assert.match(response.headers.get('content-type'), /text\/html/);
  assert.equal(hash(Buffer.from(await response.arrayBuffer())), hash(index), path);
  const head = await get(path, 'HEAD');
  assert.equal(head.status, 200, path);
  assert.equal((await head.arrayBuffer()).byteLength, 0, path);
}

const script = /<script\b[^>]*\bsrc="([^"]+)"/.exec(index.toString())?.[1];
assert.ok(script, 'production index references a JavaScript bundle');
const asset = new URL(script, origin + '/app/');
assert.equal(asset.origin, origin);
assert.ok(asset.pathname.startsWith('/app/'));
const response = await get(asset.pathname, 'GET', '*/*');
assert.equal(response.status, 200);
assert.match(response.headers.get('content-type'), /javascript/);
const assetBytes = Buffer.from(await response.arrayBuffer());
const originalAsset = await readFile('dist/amastage-app-staged/browser/' + asset.pathname.slice('/app/'.length));
assert.equal(hash(assetBytes), hash(originalAsset));
const assetHead = await get(asset.pathname, 'HEAD', '*/*');
assert.equal(assetHead.status, 200);
assert.equal((await assetHead.arrayBuffer()).byteLength, 0);
assert.equal(assetHead.headers.get('etag'), response.headers.get('etag'));

for (const path of ['/', '/guides', '/bcdf23', '/v0/amastage/room_enter', '/__/auth/handler',
  '/application', '/app/missing-lazy-chunk.js', '/app/assets/missing', '/app/unknown-path',
  '/app/v0/amastage/room_enter', '/app/__/auth/handler', '/app/%']) {
  assert.equal((await get(path)).status, 404, path);
  const head = await get(path, 'HEAD');
  assert.equal(head.status, 404, path);
  assert.equal((await head.arrayBuffer()).byteLength, 0, path);
}
for (const method of ['POST', 'PUT', 'DELETE', 'OPTIONS']) {
  const response = await get('/app/studio/show/bcdf23', method);
  assert.equal(response.status, 405, method);
  assert.equal(response.headers.get('allow'), 'GET, HEAD');
}

// Use raw HTTP for browser navigation headers: fetch implementations manage
// Sec-Fetch-Mode themselves. These requests also exercise workerd's navigation
// asset preference, which an Accept-only request does not establish.
const navigate = (path) => new Promise((resolve, reject) => {
  const request = httpGet(origin + path, {
    signal: AbortSignal.timeout(10000),
    headers: { Accept: 'text/html', 'Sec-Fetch-Mode': 'navigate', 'Sec-Fetch-Dest': 'document' },
  }, (response) => {
    const chunks = [];
    response.on('data', (chunk) => chunks.push(chunk));
    response.on('error', reject);
    response.on('end', () => resolve({ status: response.statusCode, body: Buffer.concat(chunks) }));
  });
  request.on('error', reject);
});
const navigationChecks = [];
for (const [path, status] of [['/app/studio/show/bcdf23', 200], ['/app/missing-lazy-chunk.js', 404], ['/', 404]]) {
  const result = await navigate(path);
  assert.equal(result.status, status, path);
  if (status === 200) assert.equal(hash(result.body), hash(index), path);
  navigationChecks.push({ path, status: result.status });
}
console.log(JSON.stringify({ origin, indexSHA256: hash(index),
  asset: asset.pathname, assetSHA256: hash(assetBytes),
  navigationChecks,
  checks: ['redirect/query', 'registered deep navigation', 'unchanged asset/index bytes',
    'GET/HEAD', 'missing assets404', 'prefix/API/auth boundaries', 'unsupported methods405'],
}, null, 2));
JS
```

This is acceptance of the **actual configured local Worker/ASSETS runtime**,
not the fake-binding unit tests. It is still not deployed Cloudflare routing
proof or a successful end-to-end sign-in/video call. Record exact config and
worker source hashes, unchanged artifact/staged hashes, startup warnings and
the final clean source status with the result.

The next combined acceptance must add the separately authored marketing
dispatcher/service binding and canonical-root router candidate. That combination
needs a fresh exact-source browser proof. This isolated `/app/` receipt must not
be reused as proof of root show links, router overrides or provider activity.
