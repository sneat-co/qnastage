import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const partial = readFileSync(new URL('./partials/analytics.html', import.meta.url), 'utf8');
const code = partial.match(/<script>\s*([\s\S]*?)<\/script>/)[1];

const turn = () => new Promise((resolve) => setImmediate(resolve));

function fixture({ choice, hasFetch = true, storageFailures = [] } = {}) {
  const window = {};
  const timers = new Map();
  const storage = new Map(choice === undefined ? [] : [['ga-consent', choice]]);
  const actions = new Map();
  const linkParent = { hidden: true };
  const cookieWrites = [];
  const button = (name) => ({
    addEventListener(event, fn) { actions.set(`${name}:${event}`, fn); },
    focus() {},
  });
  const link = {
    ...button('settings'),
    closest() { return linkParent; },
  };
  let fetchCount = 0;
  let banner = null;
  let resolve, reject;
  let cookie = '_ga=fixture; _ga_stream=fixture; other=x';
  function checkStorage(operation) {
    if (storageFailures.includes(operation)) throw new Error(`synthetic ${operation} failure`);
  }
  const trace = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  const document = {
    getElementById(id) { return id === 'ga-consent-banner' ? banner : null; },
    contains(target) { return target === link; },
    querySelector(selector) { return selector === '[data-cookie-settings]' ? link : null; },
    createElement() {
      return {
        setAttribute() {},
        querySelector(selector) { return button(selector === 'button' ? '.ga-decline' : selector); },
        remove() { banner = null; },
      };
    },
    body: { appendChild(el) { banner = el; } },
    addEventListener(ev, fn) { actions.set(ev, fn); },
    get cookie() { return cookie; },
    set cookie(value) {
      cookieWrites.push(value);
      cookie = value;
    },
  };
  const context = {
    window, document, AbortController, location: { hostname: 'askstage.test' },
    localStorage: {
      getItem(key) {
        checkStorage('getItem');
        return storage.get(key) ?? null;
      },
      setItem(key, value) {
        checkStorage('setItem');
        storage.set(key, value);
      },
      removeItem(key) {
        checkStorage('removeItem');
        storage.delete(key);
      },
    },
    fetch(url, opts) {
      assert.equal(url, '/cdn-cgi/trace');
      assert.equal(opts.cache, 'no-store');
      assert.equal(opts.redirect, 'error');
      assert.ok(opts.signal);
      fetchCount++;
      return trace;
    },
    setTimeout(fn, ms) {
      assert.equal(ms, 500);
      timers.set(1, fn);
      return 1;
    },
    clearTimeout(id) { timers.delete(id); },
  };
  if (!hasFetch) delete context.fetch;
  runInNewContext(code, context, { timeout: 500 });
  actions.get('DOMContentLoaded')();
  assert.equal(linkParent.hidden, false);
  const commands = () => JSON.parse(JSON.stringify(window.dataLayer.map((a) => Array.from(a))));
  const consentSequence = () => commands()
    .filter(([command]) => command !== 'js')
    .map(([command, action, settings]) => command === 'config' ? 'config' : `${action}:${settings.analytics_storage}`);
  assert.deepEqual(commands()[0], ['consent', 'default', {
    analytics_storage: 'denied',
    ad_storage: 'denied',
    ad_user_data: 'denied',
    ad_personalization: 'denied',
  }]);
  return {
    storage, cookieWrites, commands, consentSequence,
    fetched: () => fetchCount, showing: () => Boolean(banner),
    reply(text, ok = true) { resolve({ ok, text: () => Promise.resolve(text) }); },
    fail() { reject(new Error('synthetic trace failure')); },
    timeout() { timers.get(1)(); },
    reopen() { actions.get('settings:click')({ preventDefault() {} }); },
    click(which) { actions.get(`.ga-${which}:click`)(); },
  };
}

function assertAnalyticsCookiesExpired(cookieWrites) {
  const expiration = 'expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/';
  assert.deepEqual([...cookieWrites].sort(), [
    `_ga=; ${expiration}`,
    `_ga=; ${expiration}; domain=askstage.test`,
    `_ga_stream=; ${expiration}`,
    `_ga_stream=; ${expiration}; domain=askstage.test`,
  ].sort());
}

test('initializes the consent queue before loading the Google tag', () => {
  const defaultConsent = partial.indexOf("gtag('consent', 'default'");
  const tag = partial.indexOf('https://www.googletagmanager.com/');
  assert.ok(defaultConsent >= 0 && tag > defaultConsent);
});

for (const country of ['DE', 'GB', 'NO', 'XX', 'T1', 'ZZ', 'QQ', 'EU', 'XA', 'XB', 'UK', 'DD', 'XK']) {
  test(`keeps analytics cookies off and prompts for ${country}`, async () => {
    const f = fixture();
    assert.deepEqual(f.consentSequence(), ['default:denied']);
    assert.equal(f.fetched(), 1);
    f.reply(`fl=mock\r\nloc=${country}\r\n`);
    await turn();
    assert.equal(f.showing(), true);
    assert.deepEqual(f.consentSequence(), ['default:denied', 'config']);
    assert.equal(f.commands().at(-1)[2].allow_google_signals, false);
    assert.equal(f.commands().at(-1)[2].allow_ad_personalization_signals, false);
  });
}

for (const [name, complete] of [
  ['missing field', (f) => f.reply('colo=SYN\n')],
  ['failed HTTP status', (f) => f.reply('loc=US\n', false)],
  ['duplicate fields', (f) => f.reply('loc=US\nloc=DE\n')],
  ['malformed first duplicate', (f) => f.reply('loc=USA\nloc=US\n')],
  ['malformed last duplicate', (f) => f.reply('loc=US\nloc=T1\n')],
  ['empty duplicate', (f) => f.reply('loc=\nloc=US\n')],
  ['malformed duplicate key', (f) => f.reply(' LOC =XX\nloc=US\n')],
  ['trailing whitespace', (f) => f.reply('loc=US \n')],
  ['lowercase country', (f) => f.reply('loc=us\n')],
  ['malformed country', (f) => f.reply('loc=USgarbage\n')],
  ['rejected request', (f) => f.fail()],
]) {
  test(`prompts under denied storage after ${name}`, async () => {
    const f = fixture();
    complete(f);
    await turn();
    assert.equal(f.showing(), true);
    assert.deepEqual(f.consentSequence(), ['default:denied', 'config']);
  });
}

test('prompts on timeout and ignores a late country grant', async () => {
  const f = fixture();
  f.timeout();
  await turn();
  assert.equal(f.showing(), true);
  assert.deepEqual(f.consentSequence(), ['default:denied', 'config']);
  f.reply('loc=US\n');
  await turn();
  assert.deepEqual(f.consentSequence(), ['default:denied', 'config']);
});

test('prompts when country lookup support is unavailable', async () => {
  const f = fixture({ hasFetch: false });
  await turn();
  assert.equal(f.fetched(), 0);
  assert.equal(f.showing(), true);
  assert.deepEqual(f.consentSequence(), ['default:denied', 'config']);
});

test('applies the verified non-gated default and lets the visitor decline', async () => {
  const f = fixture();
  f.reply('loc=US\n');
  await turn();
  assert.equal(f.showing(), false);
  assert.deepEqual(f.consentSequence(), ['default:denied', 'update:granted', 'config']);
  assert.equal(f.storage.has('ga-consent'), false);
  f.reopen();
  assert.equal(f.showing(), true);
  f.click('decline');
  assert.equal(f.storage.get('ga-consent'), 'denied');
  assert.equal(f.showing(), false);
  assert.equal(f.consentSequence().at(-1), 'update:denied');
  assertAnalyticsCookiesExpired(f.cookieWrites);
});

for (const choice of ['granted', 'denied']) {
  test(`honors a saved ${choice} choice before config and lets the visitor choose again`, () => {
    const f = fixture({ choice });
    assert.equal(f.fetched(), 0);
    assert.equal(f.showing(), false);
    assert.deepEqual(f.consentSequence(), ['default:denied', `update:${choice}`, 'config']);
    f.reopen();
    assert.ok(f.showing());
    assert.equal(f.storage.has('ga-consent'), false);
    assert.equal(f.consentSequence().at(-1), 'update:denied');
    f.click('accept');
    assert.equal(f.storage.get('ga-consent'), 'granted');
    assert.equal(f.showing(), false);
    assert.equal(f.consentSequence().at(-1), 'update:granted');
  });
}

test('reopening Cookie settings outranks a pending non-gated default', async () => {
  const f = fixture();
  f.reopen();
  f.reply('loc=US\n');
  await turn();
  assert.equal(f.showing(), true);
  assert.deepEqual(f.consentSequence(), ['default:denied', 'update:denied', 'config']);
  f.click('accept');
  assert.equal(f.consentSequence().at(-1), 'update:granted');
});

test('asks for consent when a saved choice cannot be read and the lookup is unknown', async () => {
  const f = fixture({ choice: 'granted', storageFailures: ['getItem'] });
  assert.equal(f.fetched(), 1);
  assert.deepEqual(f.consentSequence(), ['default:denied']);
  f.reply('loc=XX\n');
  await turn();
  assert.equal(f.showing(), true);
  assert.deepEqual(f.consentSequence(), ['default:denied', 'config']);
});

test('applies the current-page decline when removing or writing the saved choice fails', () => {
  const f = fixture({ choice: 'granted', storageFailures: ['removeItem', 'setItem'] });
  assert.deepEqual(f.consentSequence(), ['default:denied', 'update:granted', 'config']);

  f.reopen();
  assert.equal(f.showing(), true);
  assert.equal(f.consentSequence().at(-1), 'update:denied');
  assert.equal(f.storage.get('ga-consent'), 'granted');

  f.click('decline');
  assert.equal(f.showing(), false);
  assert.deepEqual(f.consentSequence(), [
    'default:denied', 'update:granted', 'config', 'update:denied', 'update:denied',
  ]);
  assertAnalyticsCookiesExpired(f.cookieWrites);
  assert.equal(f.storage.get('ga-consent'), 'granted');
});

test('an explicit decline outranks a later verified non-gated country', async () => {
  const f = fixture();
  f.reopen();
  f.click('decline');
  assert.equal(f.showing(), false);
  assert.equal(f.storage.get('ga-consent'), 'denied');
  assert.deepEqual(f.consentSequence(), ['default:denied', 'update:denied', 'update:denied']);

  f.reply('loc=US\n');
  await turn();
  assert.equal(f.showing(), false);
  assert.deepEqual(f.consentSequence(), ['default:denied', 'update:denied', 'update:denied', 'config']);
});
