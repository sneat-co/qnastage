import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const partial = readFileSync(new URL('./partials/analytics.html', import.meta.url), 'utf8');
const scripts = [...partial.matchAll(/<script([^>]*)>([\s\S]*?)<\/script>/g)];
const code = scripts[0][2];
const GA_SRC = 'https://www.googletagmanager.com/gtag/js?id=GA_MEASUREMENT_ID';
const GA_DISABLE = 'ga-disable-GA_MEASUREMENT_ID';

// Runs the partial against a fake page. Every way the page could reach Google or
// anyone else (a script element, fetch, XHR, an image beacon, sendBeacon) is
// recorded, so a test can prove nothing was requested before Accept.
function fixture({ choice, storageFailures = [] } = {}) {
  const window = {};
  const storage = new Map(choice === undefined ? [] : [['ga-consent', choice]]);
  const actions = new Map();
  const linkParent = { hidden: true };
  const cookieWrites = [];
  const requests = [];
  const button = (name) => ({
    addEventListener(event, fn) { actions.set(`${name}:${event}`, fn); },
    focus() {},
  });
  const link = { ...button('settings'), closest() { return linkParent; } };
  let banner = null;
  let cookie = '_ga=fixture; _ga_stream=fixture; other=x';
  const check = (operation) => {
    if (storageFailures.includes(operation)) throw new Error(`synthetic ${operation} failure`);
  };
  const document = {
    getElementById(id) { return id === 'ga-consent-banner' ? banner : null; },
    contains(target) { return target === link; },
    querySelector(selector) { return selector === '[data-cookie-settings]' ? link : null; },
    createElement(tag) {
      if (tag === 'script') return { tag };
      if (tag === 'img') return { set src(v) { requests.push(`img ${v}`); } };
      return {
        setAttribute() {},
        querySelector(selector) { return button(selector === 'button' ? '.ga-decline' : selector); },
        remove() { banner = null; },
      };
    },
    head: { appendChild(el) { requests.push(`script ${el.src}`); assert.equal(el.async, true); } },
    body: { appendChild(el) { banner = el; } },
    addEventListener(ev, fn) { actions.set(ev, fn); },
    get cookie() { return cookie; },
    set cookie(value) { cookieWrites.push(value); cookie = value; },
  };
  const context = {
    window, document, location: { hostname: 'askstage.test' },
    navigator: { sendBeacon(url) { requests.push(`beacon ${url}`); return true; } },
    fetch(url) { requests.push(`fetch ${url}`); return new Promise(() => {}); },
    XMLHttpRequest: function () { this.open = (m, url) => requests.push(`xhr ${url}`); this.send = () => {}; },
    Image: function () { return document.createElement('img'); },
    localStorage: {
      getItem(key) { check('getItem'); return storage.get(key) ?? null; },
      setItem(key, value) { check('setItem'); storage.set(key, value); },
      removeItem(key) { check('removeItem'); storage.delete(key); },
    },
  };
  runInNewContext(code, context, { timeout: 500 });
  actions.get('DOMContentLoaded')();
  assert.equal(linkParent.hidden, false);
  const commands = () => JSON.parse(JSON.stringify(window.dataLayer.map((a) => Array.from(a))));
  const sequence = () => commands()
    .filter(([command]) => command !== 'js')
    .map(([command, action, settings]) => command === 'config' ? 'config' : `${action}:${settings.analytics_storage}`);
  assert.deepEqual(commands()[0], ['consent', 'default', {
    analytics_storage: 'denied', ad_storage: 'denied', ad_user_data: 'denied', ad_personalization: 'denied',
  }]);
  return {
    window, storage, cookieWrites, requests, commands, sequence,
    showing: () => Boolean(banner),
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

test('the partial has no static Google tag and no country lookup', () => {
  assert.equal(scripts.length, 1);
  assert.equal(scripts[0][1], '');
  assert.ok(!/<script[^>]+src=/.test(partial));
  assert.ok(!partial.includes('/cdn-cgi/trace'));
  assert.ok(!partial.includes('GATED'));
});

test('sends no request and sets no cookie before the visitor accepts', () => {
  const f = fixture();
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
  assert.deepEqual(f.requests, [`script ${GA_SRC}`]);
  assert.deepEqual(f.sequence(), ['default:denied', 'update:granted', 'config']);
  const config = f.commands().find(([c]) => c === 'config')[2];
  assert.equal(config.allow_google_signals, false);
  assert.equal(config.allow_ad_personalization_signals, false);
  assert.equal(f.window[GA_DISABLE], false);
  f.reopen();
  f.click('accept');
  assert.deepEqual(f.requests, [`script ${GA_SRC}`]);
});

test('Decline sends nothing, stores the choice and deletes analytics cookies', () => {
  const f = fixture();
  f.click('decline');
  assert.equal(f.storage.get('ga-consent'), 'denied');
  assert.equal(f.showing(), false);
  assert.deepEqual(f.requests, []);
  assert.equal(f.window[GA_DISABLE], true);
  assertAnalyticsCookiesExpired(f.cookieWrites);
});

test('a saved granted choice loads the tag without asking', () => {
  const f = fixture({ choice: 'granted' });
  assert.equal(f.showing(), false);
  assert.deepEqual(f.requests, [`script ${GA_SRC}`]);
  assert.deepEqual(f.sequence(), ['default:denied', 'update:granted', 'config']);
});

for (const choice of ['denied', 'maybe', '']) {
  test(`a saved "${choice}" choice sends nothing`, () => {
    const f = fixture({ choice });
    assert.equal(f.showing(), choice !== 'denied');
    assert.deepEqual(f.requests, []);
  });
}

test('an unreadable saved choice asks and sends nothing', () => {
  const f = fixture({ choice: 'granted', storageFailures: ['getItem'] });
  assert.equal(f.showing(), true);
  assert.deepEqual(f.requests, []);
});

test('Cookie settings after accepting disables the tag and asks again', () => {
  const f = fixture({ choice: 'granted' });
  f.reopen();
  assert.equal(f.showing(), true);
  assert.equal(f.storage.has('ga-consent'), false);
  assert.equal(f.window[GA_DISABLE], true);
  assert.equal(f.sequence().at(-1), 'update:denied');
  f.click('decline');
  assert.equal(f.storage.get('ga-consent'), 'denied');
  assert.deepEqual(f.requests, [`script ${GA_SRC}`]);
  assertAnalyticsCookiesExpired(f.cookieWrites);
});

test('a decline applies on this page even when the choice cannot be saved', () => {
  const f = fixture({ choice: 'granted', storageFailures: ['removeItem', 'setItem'] });
  f.reopen();
  f.click('decline');
  assert.equal(f.showing(), false);
  assert.equal(f.window[GA_DISABLE], true);
  assertAnalyticsCookiesExpired(f.cookieWrites);
  assert.equal(f.storage.get('ga-consent'), 'granted');
});
