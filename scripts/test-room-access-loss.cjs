// From the repo root, build askstage-app:build:production --stats-json,
// then run node scripts/test-room-access-loss.cjs with Chromium installed.
const assert = require('node:assert/strict');
const { createHash } = require('node:crypto');
const { readFile } = require('node:fs/promises');
const { createServer } = require('node:http');
const path = require('node:path');
const { pathToFileURL } = require('node:url');
const { chromium, expect } = require('@playwright/test');
const {
  transferFromStage,
} = require('./private-output-rehearsal/participant-journey.cjs');

const build = path.resolve('dist/apps/askstage-app');
const browserRoot = path.join(build, 'browser');
const contracts = path.resolve('backend/api4askstage/testdata/contract');
const apiOrigin = 'https://sneat-api.dev.localhost:4300';
const authOrigin = 'http://127.0.0.1:9099';
const uid = 'fixture-host';
const token = 'fixture-room-token';
const roomURL = 'https://askstage-fixture.daily.co/local-browser-test';
const mime = new Map([
  ['.html', 'text/html'],
  ['.js', 'text/javascript'],
  ['.css', 'text/css'],
  ['.json', 'application/json'],
  ['.svg', 'image/svg+xml'],
  ['.woff2', 'font/woff2'],
]);

// Serve the real Daily adapter with a local SDK test double. A browser-generated
// track is live until the adapter destroys its call, with no physical devices.
const dailyFixture = `
  let instance;
  export default {
    supportedBrowser() { return { supported: true }; },
    getCallInstance() { return instance; },
    createCallObject() {
      const canvas = document.createElement('canvas');
      const track = canvas.captureStream().getVideoTracks()[0];
      const calls = window.fixtureCalls ??= [];
      const state = { track, joined: false, destroyed: false };
      calls.push(state);
      instance = {
        on() {},
        off() {},
        async join(options) {
          if (options.token !== ${JSON.stringify(token)} || options.url !== ${JSON.stringify(roomURL)}) {
            throw new Error('fixture received the wrong room credential');
          }
          state.joined = true;
        },
        participants() { return {}; },
        participantCounts() { return { present: 0 }; },
        async enumerateDevices() { return { devices: [] }; },
        async getInputDevices() { return {}; },
        async destroy() {
          track.stop();
          state.destroyed = true;
          instance = undefined;
        },
      };
      return instance;
    },
  };
`;

async function contract(name) {
  return JSON.parse(
    await readFile(path.join(contracts, name + '.json'), 'utf8'),
  ).body;
}

async function withinDeadline(operation, label) {
  let timer;
  try {
    return await Promise.race([
      operation,
      new Promise((_, reject) => {
        timer = setTimeout(
          () => reject(new Error(label + ' timed out')),
          15_000,
        );
      }),
    ]);
  } finally {
    clearTimeout(timer);
  }
}

async function seedAuth(page) {
  const now = Math.floor(Date.now() / 1000);
  const encode = (v) => Buffer.from(JSON.stringify(v)).toString('base64url');
  const accessToken = [
    encode({ alg: 'none', typ: 'JWT' }),
    encode({
      sub: uid,
      user_id: uid,
      iat: now,
      exp: now + 3600,
      auth_time: now,
      firebase: { sign_in_provider: 'password' },
    }),
    '',
  ].join('.');
  const user = {
    uid,
    email: 'fixture-host@example.invalid',
    emailVerified: true,
    isAnonymous: false,
    providerData: [],
    stsTokenManager: {
      accessToken,
      refreshToken: 'fixture-refresh',
      expirationTime: (now + 3600) * 1000,
    },
    apiKey: 'emulator-does-not-need-api-key',
    appName: '[DEFAULT]',
  };
  await withinDeadline(
    page.evaluate(
      (user) =>
        new Promise((resolve, reject) => {
          const request = indexedDB.open('firebaseLocalStorageDb', 1);
          request.onupgradeneeded = () => {
            request.result.createObjectStore('firebaseLocalStorage', {
              keyPath: 'fbase_key',
            });
          };
          request.onerror = () => reject(request.error);
          request.onblocked = () =>
            reject(new Error('fixture auth database is blocked'));
          request.onsuccess = () => {
            const db = request.result;
            const tx = db.transaction('firebaseLocalStorage', 'readwrite');
            tx.objectStore('firebaseLocalStorage').put({
              fbase_key:
                'firebase:authUser:' + user.apiKey + ':' + user.appName,
              value: user,
            });
            tx.oncomplete = () => {
              db.close();
              resolve();
            };
            tx.onabort = () => {
              db.close();
              reject(tx.error);
            };
          };
        }),
      user,
    ),
    'seed synthetic authentication',
  );
}

async function run() {
  const { default: appWorker } =
    await import('../deploy/askstage-app/worker.mjs');
  const [host, denied, live, list, stats, index] = await Promise.all([
    contract('host_board_host'),
    contract('error_forbidden'),
    contract('live_live'),
    contract('list'),
    readFile(path.join(build, 'browser-stats.json'), 'utf8'),
    readFile(path.join(browserRoot, 'index.html')),
  ]);
  const code = host.header.code;
  const boardPath = '/v0/askstage/host/' + code + '/board';
  const admissionPath = '/v0/askstage/room_enter';
  const outputs = Object.entries(JSON.parse(stats).outputs).filter(
    ([, output]) =>
      /\/@daily-co\/daily-js\/dist\/daily-esm\.js$/.test(
        output.entryPoint ?? '',
      ),
  );
  assert.equal(outputs.length, 1, 'expected exactly one lazy Daily SDK bundle');
  const sdkFile = path.basename(outputs[0][0]);
  assert.match(
    index.toString(),
    /<base href="\/app\/">/,
    'build must use the production /app/ base',
  );
  const assets = {
    async fetch(request) {
      const pathname = decodeURIComponent(new URL(request.url).pathname);
      const file = path.resolve(browserRoot, '.' + pathname);
      if (!file.startsWith(browserRoot + path.sep))
        return new Response(null, { status: 404 });
      try {
        const content =
          path.basename(file) === sdkFile ? dailyFixture : await readFile(file);
        return new Response(content, {
          headers: {
            'Content-Type':
              mime.get(path.extname(file)) || 'application/octet-stream',
          },
        });
      } catch (error) {
        if (error.code === 'ENOENT' || error.code === 'EISDIR')
          return new Response(null, { status: 404 });
        throw error;
      }
    },
  };
  // An owning-site checkout can supply the exact public dispatcher for a
  // two-Worker rehearsal, while the app-only fixture remains self-contained.
  const publicWorker = process.env.ASKSTAGE_TEST_PUBLIC_WORKER
    ? (
        await import(
          pathToFileURL(path.resolve(process.env.ASKSTAGE_TEST_PUBLIC_WORKER))
            .href
        )
      ).default
    : undefined;
  const server = createServer(async (request, response) => {
    try {
      const url = new URL(
        request.url,
        'http://127.0.0.1:' + server.address().port,
      );
      if (url.pathname === '/fixture-auth') {
        response
          .writeHead(200, { 'Content-Type': 'text/html' })
          .end('<!doctype html>');
      } else {
        // The public Worker forwards canonical documents to this binding under
        // /app. Angular canonicalizes a prefixed document before a reload.
        if (
          !publicWorker &&
          ['/host/' + code, '/follow-up/' + code, '/' + code].includes(
            url.pathname,
          )
        )
          url.pathname = '/app' + url.pathname;
        const incoming = new Request(url, {
          method: request.method,
          headers: request.headers,
        });
        const appBinding = {
          fetch: (req) => appWorker.fetch(req, { ASSETS: assets }),
        };
        const result = publicWorker
          ? await publicWorker.fetch(incoming, {
              ASKSTAGE_APP: appBinding,
              MARKETING_ASSETS: {
                fetch: () => new Response('Marketing fixture', { status: 404 }),
              },
            })
          : await appBinding.fetch(incoming);
        response
          .writeHead(result.status, Object.fromEntries(result.headers))
          .end(Buffer.from(await result.arrayBuffer()));
      }
    } catch {
      response.writeHead(404).end();
    }
  });

  let browser;
  try {
    await new Promise((resolve, reject) => {
      server.once('error', reject);
      server.listen(0, '127.0.0.1', resolve);
    });
    const origin = 'http://127.0.0.1:' + server.address().port;
    const redirect = await fetch(origin + '/app?return=%2Fmy', {
      redirect: 'manual',
    });
    assert.equal(redirect.status, 308);
    assert.equal(
      redirect.headers.get('location'),
      origin + '/app/?return=%2Fmy',
    );
    const missing = await fetch(origin + '/app/missing-lazy-chunk.js', {
      headers: { Accept: 'text/html' },
    });
    assert.equal(missing.status, 404);
    const deep = await fetch(origin + '/app/host/' + code, {
      headers: { Accept: 'text/html' },
    });
    assert.equal(deep.status, 200);
    assert.deepEqual(Buffer.from(await deep.arrayBuffer()), index);
    browser = await chromium.launch({
      args: [
        '--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE localhost, EXCLUDE 127.0.0.1',
      ],
    });
    const context = await browser.newContext({ serviceWorkers: 'block' });
    await context.routeWebSocket('**/*', (socket) => socket.close());
    let boardStatus = 200;
    const greenID = 'a'.repeat(32);
    const amberID = 'b'.repeat(32);
    const amber = { id: amberID, name: 'Amber room', invitedCount: 1 };
    const followUp = {
      canTransfer: true,
      canFollowUp: true,
      canEditThanks: true,
      stageVersion: 4,
      placementVersion: 0,
      onAir: [
        { id: 'first', name: 'Ali' },
        { id: 'second', name: 'Bea' },
        { id: 'third', name: 'Cam' },
      ],
      rooms: [amber],
      thankYouMessage: 'Thank you for joining the show!',
    };
    const privateEntries = [];
    let pendingPrivateMedia = false;
    const entries = [];
    const blocked = new Set();
    await context.route('**/*', async (route) => {
      const req = route.request();
      const url = new URL(req.url());
      if (url.origin === origin) return route.continue();
      const headers = {
        'access-control-allow-origin': origin,
        'access-control-allow-methods': 'GET, POST, OPTIONS',
        'access-control-allow-headers':
          req.headers()['access-control-request-headers'] ||
          'authorization,content-type',
      };
      if (
        [authOrigin, apiOrigin].includes(url.origin) &&
        req.method() === 'OPTIONS'
      ) {
        return route.fulfill({ status: 204, headers });
      }
      const reply = (status, json) => route.fulfill({ status, headers, json });
      if (
        url.origin === authOrigin &&
        url.pathname.endsWith('/accounts:lookup')
      ) {
        return reply(200, {
          users: [
            {
              localId: uid,
              email: 'fixture-host@example.invalid',
              emailVerified: true,
              passwordHash: 'fixture',
              providerUserInfo: [],
            },
          ],
        });
      }
      if (url.origin === apiOrigin) {
        if (url.pathname.startsWith('/v0/askstage/follow_up_')) {
          assert.match(req.headers().authorization ?? '', /^Bearer /);
          if (url.pathname.endsWith('/follow_up_status')) {
            assert.equal(url.searchParams.get('code'), code);
            return reply(200, followUp);
          }
          const body = req.postDataJSON();
          assert.equal(body.code, code);
          if (url.pathname.endsWith('/follow_up_transfer')) {
            assert.match(body.requestID, /^[a-zA-Z0-9_-]{16,64}$/);
            assert.equal(body.stageVersion, followUp.stageVersion);
            if (body.roomID === amberID) {
              assert.deepEqual(body.participantIDs, ['third']);
              assert.equal(body.newRoomName, undefined);
              assert.deepEqual(
                followUp.onAir.map((p) => p.id),
                ['third'],
              );
              followUp.onAir = [];
              followUp.stageVersion++;
              amber.invitedCount++;
              return reply(200, { roomID: amberID });
            }
            if (body.roomID !== undefined) return reply(404, {});
            assert.equal(body.stageVersion, 4);
            assert.deepEqual(body.participantIDs, ['first', 'second']);
            assert.equal(body.newRoomName, 'Green room');
            assert.equal(body.roomID, undefined);
            followUp.stageVersion++;
            followUp.onAir = followUp.onAir.filter((p) => p.id === 'third');
            followUp.rooms.push({
              id: greenID,
              name: 'Green room',
              invitedCount: 2,
            });
            return reply(200, { roomID: greenID });
          }
          if (url.pathname.endsWith('/follow_up_enter')) {
            assert.equal(body.roomID, greenID);
            assert.ok(body.deviceID);
            assert.equal(body.placementVersion, followUp.placementVersion);
            followUp.placementVersion++;
            followUp.invitation = {
              roomID: greenID,
              name: 'Green room',
              entryRequestID: body.deviceID,
            };
            privateEntries.push('enter');
            if (pendingPrivateMedia)
              return reply(200, { outcome: 'pending', retryAfter: 1 });
            return reply(200, {
              outcome: 'admitted',
              roomURL,
              token,
              expiresAt: new Date(Date.now() + 60_000).toISOString(),
            });
          }
          if (url.pathname.endsWith('/follow_up_leave')) {
            assert.equal(body.roomID, greenID);
            assert.equal(body.placementVersion, followUp.placementVersion);
            followUp.placementVersion++;
            delete followUp.invitation;
            privateEntries.push('leave');
            return reply(200, { ok: true });
          }
          if (url.pathname.endsWith('/follow_up_thanks')) {
            followUp.thankYouMessage = body.message;
            return reply(200, { ok: true });
          }
        }
        if (url.pathname === boardPath) {
          assert.match(req.headers().authorization ?? '', /^Bearer /);
          if (boardStatus === 403) return reply(403, denied);
          if (boardStatus === 503)
            return reply(503, { error: { code: 'unavailable' } });
          return reply(200, { ...host, state: 'live' });
        }
        if (url.pathname === admissionPath) {
          assert.equal(req.method(), 'POST');
          assert.match(req.headers().authorization ?? '', /^Bearer /);
          const entry = req.postDataJSON();
          assert.equal(entry.code, code);
          assert.match(entry.requestID, /^[A-Za-z0-9_-]{16,64}$/);
          entries.push(entry.requestID);
          return reply(200, {
            outcome: 'admitted',
            roomURL,
            token,
            expiresAt: new Date(Date.now() + 60_000).toISOString(),
          });
        }
        if (url.pathname.endsWith('/live')) return reply(200, live);
        if (url.pathname.includes('/list/')) return reply(200, list);
        if (url.pathname === '/v0/users/askstage/init_user_record')
          return reply(200, {});
      }
      blocked.add(url.origin);
      return route.abort();
    });
    const page = await context.newPage();
    page.setDefaultTimeout(15_000);
    const pageErrors = [];
    const browserWarnings = [];
    page.on('pageerror', (error) => pageErrors.push(String(error)));
    page.on('console', (message) => {
      if (message.type() === 'error' || message.type() === 'warning')
        browserWarnings.push(message.text());
    });
    const observeBoard = (status) =>
      page.waitForResponse(
        (response) =>
          response.url() === apiOrigin + boardPath &&
          response.request().method() === 'GET' &&
          response.status() === status,
        { timeout: 12_000 },
      );
    const changeBoard = async (status) => {
      const observed = observeBoard(status);
      boardStatus = status;
      await observed;
    };
    await page.goto(origin + '/fixture-auth');
    await seedAuth(page);
    await Promise.all([
      observeBoard(200),
      page.goto(origin + '/app/host/' + code),
    ]);
    await Promise.all([observeBoard(200), page.reload()]);
    assert.equal(new URL(page.url()).pathname, '/host/' + code);

    const open = page.getByText('Open video room', { exact: true });
    const room = page.locator('sneat-meeting-room');
    const join = room.getByRole('button', { name: 'Join', exact: true });
    const callState = () =>
      withinDeadline(
        page.evaluate(() =>
          (window.fixtureCalls ?? []).map(({ joined, destroyed, track }) => ({
            joined,
            destroyed,
            track: track.readyState,
          })),
        ),
        'read synthetic room state',
      );
    const active = { joined: true, destroyed: false, track: 'live' };
    const closed = { joined: true, destroyed: true, track: 'ended' };

    await open.click();
    assert.equal(entries.length, 0);
    await join.click();
    try {
      await expect.poll(callState).toEqual([active]);
    } catch (error) {
      console.error({
        entries: entries.length,
        roomText: await room.textContent(),
        blocked: [...blocked],
        pageErrors,
        browserWarnings,
      });
      throw error;
    }
    assert.equal(entries.length, 1);

    await changeBoard(503);
    await expect(
      page.getByText('Connection lost. Reconnecting…', { exact: true }),
    ).toBeVisible({ timeout: 12_000 });
    await expect(room).toBeVisible();
    assert.deepEqual(await callState(), [active]);
    assert.equal(entries.length, 1);

    await changeBoard(403);
    await expect(
      page.getByText("You are not on this show's team", { exact: true }),
    ).toBeVisible({ timeout: 12_000 });
    await expect(room).toHaveCount(0);
    await expect.poll(callState).toEqual([closed]);
    assert.equal(entries.length, 1);

    await changeBoard(200);
    await expect(open).toBeVisible({ timeout: 12_000 });
    // Observe a further successful poll before touching the recovered page.
    await observeBoard(200);
    await expect(room).toHaveCount(0);
    assert.deepEqual(await callState(), [closed]);
    assert.equal(entries.length, 1);

    await open.click();
    await expect(join).toBeVisible();
    assert.equal(entries.length, 1);
    await join.click();
    await expect.poll(callState).toEqual([closed, active]);
    assert.equal(entries.length, 2);
    assert.notEqual(entries[0], entries[1]);
    await page.getByText('Private follow-up', { exact: true }).click();
    await expect(
      page.getByRole('heading', { name: 'Move callers into follow-up' }),
    ).toBeVisible();
    const followUpReload = await page.reload();
    assert.equal(followUpReload.status(), 200);
    assert.equal(new URL(page.url()).pathname, '/follow-up/' + code);
    const scope = { code, apiOrigin };
    await assert.rejects(
      transferFromStage(page, scope, [{ id: 'third', name: 'Ali' }], {
        roomID: amberID,
      }),
      /selected name and participant ID must match/,
    );
    await assert.rejects(
      transferFromStage(page, scope, [{ id: 'third', name: 'Cam' }], {
        roomID: 'c'.repeat(32),
      }),
      /expected destination on the organizer board/,
    );
    assert.equal(followUp.stageVersion, 4);
    const greenRoom = page
      .getByRole('listitem')
      .filter({ has: page.getByText('Green room', { exact: true }) });
    const amberRoom = page
      .getByRole('listitem')
      .filter({ has: page.getByText('Amber room', { exact: true }) });
    assert.equal(
      await transferFromStage(
        page,
        scope,
        [
          { id: 'first', name: 'Ali' },
          { id: 'second', name: 'Bea' },
        ],
        'Green room',
      ),
      greenID,
    );
    await expect(
      greenRoom.getByText('2 invited', { exact: true }),
    ).toBeVisible();
    assert.equal(
      await transferFromStage(page, scope, [{ id: 'third', name: 'Cam' }], {
        roomID: amberID,
      }),
      amberID,
    );
    await expect(
      amberRoom.getByText('2 invited', { exact: true }),
    ).toBeVisible();
    await expect(
      greenRoom.getByText('2 invited', { exact: true }),
    ).toBeVisible();
    await page.setViewportSize({ width: 390, height: 844 });
    assert.equal(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
      true,
    );
    const message = page.getByLabel('Message after a caller’s turn');
    await message.fill('Thank you for sharing your story.');
    await page.getByText('Save message', { exact: true }).click();
    await expect(
      page.getByText('Thank-you message saved.', { exact: true }),
    ).toBeVisible();
    assert.equal(followUp.thankYouMessage, 'Thank you for sharing your story.');
    await greenRoom.getByText('Open room', { exact: true }).click();
    await expect(join).toBeVisible();
    assert.deepEqual(privateEntries, []);
    await join.click();
    await expect.poll(callState).toEqual([active]);
    await page.getByText('Leave private follow-up', { exact: true }).click();
    await expect(
      page.getByText('You left private follow-up.', { exact: true }),
    ).toBeVisible();
    assert.deepEqual(privateEntries, ['enter', 'leave']);
    await expect.poll(callState).toEqual([closed]);
    pendingPrivateMedia = true;
    await greenRoom.getByText('Open room', { exact: true }).click();
    await join.click();
    await expect.poll(() => privateEntries.length).toBe(3);
    await page.getByText('Leave private follow-up', { exact: true }).click();
    await expect
      .poll(() => privateEntries)
      .toEqual(['enter', 'leave', 'enter', 'leave']);
    await expect(
      page.getByText('You left private follow-up.', { exact: true }),
    ).toBeVisible();
    assert.equal(followUp.placementVersion, 4);
    assert.deepEqual(await callState(), [closed]);
    assert.deepEqual(pageErrors, []);
    const sha256 = (content) =>
      createHash('sha256').update(content).digest('hex');
    console.log(
      JSON.stringify(
        {
          chromium: browser.version(),
          servedPrefix: '/app/',
          indexSHA256: sha256(index),
          statsSHA256: sha256(stats),
          sdkFile,
          blockedOrigins: [...blocked].sort(),
          entries: entries.length,
          checks: [
            '/app redirect retains query and loopback port',
            'missing lazy asset returns 404',
            'deep navigation serves unchanged index and reloads',
            '503 retained active room and track',
            '403 removed room and destroyed track',
            'restored access did not reopen or readmit',
            'explicit reopen and join readmitted',
            'two callers transferred to a new room, a third to the existing room, and thank-you saved',
            'private room uses a distinct explicit admission and destroys media on leave',
            'staff leaving a provider-pending room releases the exact committed claim',
          ],
        },
        null,
        2,
      ),
    );
  } finally {
    try {
      if (browser) await withinDeadline(browser.close(), 'close Chromium');
    } finally {
      if (server.listening) {
        const closed = new Promise((resolve, reject) => {
          server.close((error) => (error ? reject(error) : resolve()));
        });
        server.closeAllConnections();
        await withinDeadline(closed, 'close loopback server');
      }
    }
  }
}

run().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
