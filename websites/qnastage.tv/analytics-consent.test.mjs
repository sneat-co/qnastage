import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const partial = readFileSync(new URL('./partials/analytics.html', import.meta.url), 'utf8');
const scripts = [...partial.matchAll(/<script([^>]*)>([\s\S]*?)<\/script>/g)];
const code = scripts[0][2];
const GA_SRC = 'https://www.googletagmanager.com/gtag/js?id=GA_MEASUREMENT_ID';
const GA_DISABLE = 'ga-disable-GA_MEASUREMENT_ID';
const turn = () => new Promise((resolve) => setImmediate(resolve));

// Runs the partial against a fake page. Every way the page could reach Google or
// anyone else is recorded, so a test can prove nothing was requested before
// Accept: setting a URL-bearing property on any created node (before or after it
// is attached, any tag case), markup with a URL, fetch, XHR, Image and sendBeacon.
const URL_PROPS = new Set(['src', 'href', 'srcset', 'data', 'action', 'poster']);
function fixture({ choice, storageFailures = [] } = {}) {
  let window;
  const storage = new Map(choice === undefined ? [] : [['ga-consent', choice]]);
  const actions = new Map();
  const listeners = {};
  const windowListeners = {};
  const linkParent = { hidden: true };
  const cookieWrites = [];
  const requests = [];
  const focusCalls = [];
  const button = (name) => ({
    addEventListener(event, fn) { actions.set(`${name}:${event}`, fn); },
    focus() {},
  });
  const link = { ...button('settings'), closest() { return linkParent; } };
  const main = { attrs: {}, hasAttribute(n) { return n in this.attrs; }, setAttribute(n, v) { this.attrs[n] = v; }, focus(o) { focusCalls.push(o); } };
  let banner = null;
  // A cookie jar keyed by name, so an expiry write removes only that cookie.
  const jar = new Map([['_ga', 'fixture'], ['_ga_stream', 'fixture'], ['other', 'x']]);
  const check = (operation) => {
    if (storageFailures.includes(operation)) throw new Error(`synthetic ${operation} failure`);
  };
  function node(rawTag) {
    const tag = String(rawTag).toLowerCase();
    const props = { tag };
    const base = {
      setAttribute(n, v) { proxy[n] = v; },
      querySelector(selector) { return button(selector === 'button' ? '.ga-decline' : selector); },
      remove() { if (banner === proxy) banner = null; },
    };
    const proxy = new Proxy(props, {
      get(target, key) { return key in base ? base[key] : target[key]; },
      set(target, key, value) {
        target[key] = value;
        if (URL_PROPS.has(String(key).toLowerCase())) requests.push(`${tag}.${String(key)} ${value}`);
        if (key === 'innerHTML' && /(?:src|href|srcset|data|action|poster)\s*=|url\(/i.test(String(value).replace(/href="\/(?:[a-z-]+\/)?privacy\/"/g, ''))) {
          requests.push(`${tag}.innerHTML ${value}`);
        }
        return true;
      },
    });
    return proxy;
  }
  const document = {
    getElementById(id) { return id === 'ga-consent-banner' ? banner : id === 'main' ? main : null; },
    contains(target) { return target === link; },
    querySelector(selector) { return selector === '[data-cookie-settings]' ? link : null; },
    createElement: node,
    head: { appendChild(el) { assert.equal(el.tag, 'script'); assert.equal(el.async, true); } },
    body: { appendChild(el) { if (el.id === 'ga-consent-banner') banner = el; } },
    addEventListener(ev, fn) { (listeners[ev] ??= []).push(fn); },
    get cookie() { return [...jar].map(([k, v]) => `${k}=${v}`).join('; '); },
    set cookie(value) {
      cookieWrites.push(value);
      const [pair, ...attrs] = value.split(';');
      const [name, v] = pair.split('=');
      if (attrs.some((a) => /expires=Thu, 01 Jan 1970/.test(a))) jar.delete(name.trim());
      else jar.set(name.trim(), v);
    },
  };
  const context = {
    document, location: { hostname: 'qnastage.test' },
    navigator: { sendBeacon(url) { requests.push(`beacon ${url}`); return true; } },
    fetch(url) { requests.push(`fetch ${url}`); return new Promise(() => {}); },
    XMLHttpRequest: function () { this.open = (m, url) => requests.push(`xhr ${url}`); this.send = () => {}; },
    Image: function () { return node('img'); },
    setTimeout(fn) { setImmediate(fn); return 1; },
    clearTimeout() {},
    setInterval(fn) { setImmediate(fn); return 1; },
    queueMicrotask,
    addEventListener(ev, fn) { (windowListeners[ev] ??= []).push(fn); },
    localStorage: {
      getItem(key) { check('getItem'); return storage.get(key) ?? null; },
      setItem(key, value) { check('setItem'); storage.set(key, value); },
      removeItem(key) { check('removeItem'); storage.delete(key); },
    },
  };
  context.window = window = context;
  context.self = context;
  runInNewContext(code, context, { timeout: 500 });
  for (const fn of listeners.DOMContentLoaded ?? []) fn();
  assert.equal(linkParent.hidden, false);
  const commands = () => JSON.parse(JSON.stringify(window.dataLayer.map((a) => Array.from(a))));
  const sequence = () => commands()
    .filter(([command]) => command !== 'js')
    .map(([command, action, settings]) => command === 'config' ? 'config' : `${action}:${settings.analytics_storage}`);
  assert.deepEqual(commands()[0], ['consent', 'default', {
    analytics_storage: 'denied', ad_storage: 'denied', ad_user_data: 'denied', ad_personalization: 'denied',
  }]);
  return {
    window, storage, jar, cookieWrites, requests, commands, sequence, focusCalls,
    showing: () => Boolean(banner),
    reopen() { actions.get('settings:click')({ preventDefault() {} }); },
    click(which) { actions.get(`.ga-${which}:click`)(); },
    fire(ev, e) { for (const fn of windowListeners[ev] ?? []) fn(e); },
    reset() { cookieWrites.length = 0; delete window[GA_DISABLE]; },
  };
}

function assertAnalyticsCookiesExpired(f) {
  assert.deepEqual([...f.jar.keys()], ['other']);
  const cookieWrites = f.cookieWrites;
  const expiration = 'expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/';
  assert.deepEqual([...new Set(cookieWrites)].sort(), [
    `_ga=; ${expiration}`,
    `_ga=; ${expiration}; domain=qnastage.test`,
    `_ga_stream=; ${expiration}`,
    `_ga_stream=; ${expiration}; domain=qnastage.test`,
  ].sort());
}

test('the partial has no static Google tag and no country lookup', () => {
  assert.equal(scripts.length, 1);
  assert.equal(scripts[0][1], '');
  assert.equal(partial.trim(), scripts[0][0].trim(), 'nothing outside the one inline script');
  assert.ok(!/<script[^>]+src=/.test(partial));
  assert.ok(!partial.includes('/cdn-cgi/trace'));
  assert.ok(!partial.includes('GATED'));
});

test('sends no request and sets no cookie before the visitor accepts', async () => {
  const f = fixture();
  await turn();
  await turn();
  assert.equal(f.showing(), true);
  assert.deepEqual(f.requests, []);
  assert.deepEqual(f.cookieWrites, []);
  assert.deepEqual(f.sequence(), ['default:denied']);
});

test('Accept loads the Google tag once, with signals and ad personalisation off', () => {
  const f = fixture();
  f.click('accept');
  assert.equal(f.storage.get('ga-consent'), 'granted');
  assert.equal(f.showing(), false);
  assert.deepEqual(f.requests, [`script.src ${GA_SRC}`]);
  assert.deepEqual(f.sequence(), ['default:denied', 'update:granted', 'config']);
  const config = f.commands().find(([c]) => c === 'config')[2];
  assert.equal(config.allow_google_signals, false);
  assert.equal(config.allow_ad_personalization_signals, false);
  assert.equal(f.window[GA_DISABLE], false);
  f.reopen();
  f.click('accept');
  assert.deepEqual(f.requests, [`script.src ${GA_SRC}`]);
});

test('Decline sends nothing, stores the choice and deletes analytics cookies', () => {
  const f = fixture();
  f.click('decline');
  assert.equal(f.storage.get('ga-consent'), 'denied');
  assert.equal(f.showing(), false);
  assert.deepEqual(f.requests, []);
  assert.equal(f.window[GA_DISABLE], true);
  assertAnalyticsCookiesExpired(f);
});

test('a saved granted choice loads the tag without asking', () => {
  const f = fixture({ choice: 'granted' });
  assert.equal(f.showing(), false);
  assert.deepEqual(f.requests, [`script.src ${GA_SRC}`]);
  assert.deepEqual(f.sequence(), ['default:denied', 'update:granted', 'config']);
});

for (const choice of ['denied', 'maybe', '']) {
  test(`a saved "${choice}" choice sends nothing`, async () => {
    const f = fixture({ choice });
    await turn();
    assert.equal(f.showing(), choice !== 'denied');
    assert.deepEqual(f.requests, []);
    assert.deepEqual(f.cookieWrites, []);
  });
}

test('an unreadable saved choice asks and sends nothing', async () => {
  const f = fixture({ choice: 'granted', storageFailures: ['getItem'] });
  await turn();
  assert.equal(f.showing(), true);
  assert.deepEqual(f.requests, []);
});

test('Cookie settings after accepting disables the tag, deletes cookies and asks again', () => {
  const f = fixture({ choice: 'granted' });
  f.reopen();
  assert.equal(f.showing(), true);
  assert.equal(f.storage.has('ga-consent'), false);
  assert.equal(f.window[GA_DISABLE], true);
  assert.equal(f.sequence().at(-1), 'update:denied');
  assertAnalyticsCookiesExpired(f);
  f.click('decline');
  assert.equal(f.storage.get('ga-consent'), 'denied');
  assert.deepEqual(f.requests, [`script.src ${GA_SRC}`]);
});

test('a first-visit decline applies on this page even when the choice cannot be saved', () => {
  const f = fixture({ storageFailures: ['setItem'] });
  f.click('decline');
  assert.equal(f.showing(), false);
  assert.equal(f.window[GA_DISABLE], true);
  assertAnalyticsCookiesExpired(f);
  assert.equal(f.storage.has('ga-consent'), false);
  assert.deepEqual(f.requests, []);
});

test('a decline after Cookie settings disables again even when storage fails', () => {
  const f = fixture({ choice: 'granted', storageFailures: ['removeItem', 'setItem'] });
  f.reopen();
  f.reset();
  f.click('decline');
  assert.equal(f.window[GA_DISABLE], true);
  assert.equal(f.sequence().at(-1), 'update:denied');
  assert.equal(f.storage.get('ga-consent'), 'granted');
});

test('a page restored from the back/forward cache applies a later decline', () => {
  const f = fixture({ choice: 'granted' });
  f.storage.set('ga-consent', 'denied'); // declined on another page meanwhile
  f.fire('pageshow', { persisted: false });
  assert.equal(f.window[GA_DISABLE], false);
  f.fire('pageshow', { persisted: true });
  assert.equal(f.window[GA_DISABLE], true);
  assertAnalyticsCookiesExpired(f);
  assert.equal(f.showing(), false);
});

test('another tab forgetting the choice stops this page and asks again', () => {
  const f = fixture({ choice: 'granted' });
  f.storage.delete('ga-consent');
  f.fire('storage', { key: 'other' });
  assert.equal(f.window[GA_DISABLE], false);
  f.fire('storage', { key: 'ga-consent' });
  assert.equal(f.window[GA_DISABLE], true);
  assert.equal(f.showing(), true);
  assertAnalyticsCookiesExpired(f);
  assert.deepEqual(f.requests, [`script.src ${GA_SRC}`]);
});

test('another tab accepting loads the tag here without a second copy', () => {
  const f = fixture();
  f.storage.set('ga-consent', 'granted');
  f.fire('storage', { key: 'ga-consent' });
  f.fire('storage', { key: null });
  assert.deepEqual(f.requests, [`script.src ${GA_SRC}`]);
  assert.equal(f.showing(), false, 'the open banner closes once another tab decides');
});

test('a decline in another tab closes this page\'s open banner', () => {
  const f = fixture();
  assert.equal(f.showing(), true);
  f.storage.set('ga-consent', 'denied');
  f.fire('pageshow', { persisted: true });
  assert.equal(f.showing(), false);
  assert.deepEqual(f.requests, []);
});

test('closing the first-visit banner keeps the scroll position', () => {
  const f = fixture();
  f.click('accept');
  assert.deepEqual(JSON.parse(JSON.stringify(f.focusCalls)), [{ preventScroll: true }]);
});
