import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const siteJs = readFileSync(new URL('./public/assets/site.js', import.meta.url), 'utf8');
const flush = async () => {
  for (let i = 0; i < 4; i++) await new Promise((resolve) => setImmediate(resolve));
};

function createElement(tag) {
  const listeners = new Map();
  const children = [];
  const attrs = new Map();
  let text = '';
  const el = {
    tagName: tag.toUpperCase(),
    hidden: false,
    open: false,
    focused: false,
    children,
    attrs,
    get textContent() { return text; },
    set textContent(v) { text = String(v); if (!v) children.length = 0; },
    append(...nodes) { children.push(...nodes); },
    setAttribute(name, value) { attrs.set(name, String(value)); },
    getAttribute(name) { return attrs.get(name) ?? null; },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    dispatch(type, event) {
      for (const fn of listeners.get(type) ?? []) fn(event);
    },
    contains(target) { return target === el || children.includes(target); },
    focus() { el.focused = true; },
  };
  return el;
}

function runSiteAccount({ local = {}, idbDatabases, idbRows, idbExists = true, translations = {} } = {}) {
  const signIn = createElement('a');
  const menu = createElement('details');
  menu.hidden = true;
  const summary = createElement('summary');
  const avatar = createElement('span');
  const name = createElement('span');
  const identity = createElement('li');
  identity.hidden = true;
  menu.children.push(summary, avatar, name, identity);
  menu.querySelector = (sel) => ({
    summary,
    '.site-user-avatar': avatar,
    '.site-user-name': name,
    '.site-user-identity': identity,
  }[sel] ?? null);

  const root = {
    querySelector(sel) {
      return { '.site-sign-in': signIn, '.site-user-menu': menu }[sel] ?? null;
    },
  };

  const docListeners = new Map();
  const document = {
    documentElement: { dataset: {} },
    getElementById() { return null; },
    querySelector(sel) { return sel === '[data-site-account]' ? root : null; },
    querySelectorAll() { return []; },
    createElement(tag) { return createElement(tag); },
    addEventListener(type, fn) {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
    dispatch(type, event) {
      for (const fn of docListeners.get(type) ?? []) fn(event);
    },
  };

  const localStorage = {
    get length() { return Object.keys(local).length; },
    key(i) { return Object.keys(local)[i] ?? null; },
    getItem(k) { return Object.hasOwn(local, k) ? local[k] : null; },
    setItem() {},
  };

  let idbOpenCalls = 0;
  let idbAborted = false;
  let idbClosed = false;
  const indexedDB = {
    databases: idbDatabases !== undefined ? async () => idbDatabases : undefined,
    open(dbName) {
      idbOpenCalls++;
      assert.equal(dbName, 'firebaseLocalStorageDb');
      const req = {
        transaction: { abort() { idbAborted = true; } },
      };
      setImmediate(() => {
        if (!idbExists) {
          req.onupgradeneeded?.();
          req.onerror?.();
          return;
        }
        req.result = {
          objectStoreNames: { contains: (s) => s === 'firebaseLocalStorage' },
          close() { idbClosed = true; },
          transaction(store, mode) {
            assert.equal(store, 'firebaseLocalStorage');
            assert.equal(mode, 'readonly');
            return {
              objectStore() {
                return {
                  getAll() {
                    const getReq = {};
                    setImmediate(() => {
                      getReq.result = idbRows ?? [];
                      getReq.onsuccess?.();
                    });
                    return getReq;
                  },
                };
              },
            };
          },
        };
        req.onsuccess?.();
      });
      return req;
    },
  };

  const windowListeners = new Map();
  const window = {
    QNASTAGE_T: translations,
    addEventListener(type, fn) {
      if (!windowListeners.has(type)) windowListeners.set(type, []);
      windowListeners.get(type).push(fn);
    },
    dispatch(type, event) {
      for (const fn of windowListeners.get(type) ?? []) fn(event);
    },
  };
  const context = {
    window,
    document,
    location: { search: '', href: 'https://askstage.tv/' },
    localStorage,
    indexedDB,
    URL,
    URLSearchParams,
    matchMedia: () => ({ matches: false, addEventListener() {} }),
  };
  runInNewContext(siteJs, context);

  return {
    signIn,
    menu,
    summary,
    avatar,
    name,
    identity,
    document,
    window,
    local,
    setIdbRows(rows) { idbRows = rows; },
    get idbOpenCalls() { return idbOpenCalls; },
    get idbAborted() { return idbAborted; },
    get idbClosed() { return idbClosed; },
  };
}

test('keeps Sign in visible and never opens IndexedDB when firebaseLocalStorageDb does not exist', async () => {
  const ctx = runSiteAccount({ idbDatabases: [] });
  await flush();
  assert.equal(ctx.signIn.hidden, false);
  assert.equal(ctx.menu.hidden, true);
  assert.equal(ctx.idbOpenCalls, 0);
});

test('aborts upgrade when indexedDB.databases() is unavailable and DB does not exist', async () => {
  const ctx = runSiteAccount({ idbDatabases: undefined, idbExists: false });
  await flush();
  assert.equal(ctx.idbOpenCalls, 1);
  assert.equal(ctx.idbAborted, true);
  assert.equal(ctx.signIn.hidden, false);
  assert.equal(ctx.menu.hidden, true);
});

test('ignores anonymous Firebase sessions and keeps Sign in visible', async () => {
  const ctx = runSiteAccount({
    idbDatabases: [{ name: 'firebaseLocalStorageDb', version: 1 }],
    idbRows: [
      { fbase_key: 'firebase:authUser:AIzaTest:[DEFAULT]', value: { uid: 'anon1', isAnonymous: true } },
    ],
  });
  await flush();
  assert.equal(ctx.idbClosed, true);
  assert.equal(ctx.signIn.hidden, false);
  assert.equal(ctx.menu.hidden, true);
});

test('upgrades to signed-in user menu from IndexedDB Firebase session and supports Escape + outside click', async () => {
  const ctx = runSiteAccount({
    idbDatabases: [{ name: 'firebaseLocalStorageDb', version: 1 }],
    idbRows: [
      {
        fbase_key: 'firebase:authUser:AIzaTest:[DEFAULT]',
        value: { uid: 'u1', displayName: 'Alex Smith', email: 'alex@example.com', isAnonymous: false },
      },
    ],
  });
  await flush();
  assert.equal(ctx.idbClosed, true);
  assert.equal(ctx.signIn.hidden, true);
  assert.equal(ctx.menu.hidden, false);
  assert.equal(ctx.avatar.textContent, 'A');
  assert.equal(ctx.name.textContent, 'Alex');
  assert.equal(ctx.summary.getAttribute('aria-label'), 'Account menu: Alex Smith');
  assert.equal(ctx.identity.hidden, false);
  assert.equal(ctx.identity.children.map((c) => `${c.tagName}:${c.textContent}`).join('|'), 'STRONG:Alex Smith|SMALL:alex@example.com');

  ctx.menu.open = true;
  let prevented = false;
  ctx.menu.dispatch('keydown', { key: 'Escape', preventDefault() { prevented = true; } });
  assert.equal(prevented, true);
  assert.equal(ctx.menu.open, false);
  assert.equal(ctx.summary.focused, true);

  ctx.menu.open = true;
  ctx.document.dispatch('click', { target: createElement('div') });
  assert.equal(ctx.menu.open, false);
});

test('falls back to email local part and localStorage Firebase session', async () => {
  const ctx = runSiteAccount({
    local: {
      'firebase:authUser:broken:[DEFAULT]': '{not-json',
      'firebase:authUser:AIzaTest:[DEFAULT]': JSON.stringify({
        uid: 'u2',
        email: 'maya@askstage.tv',
        isAnonymous: false,
      }),
    },
    translations: { 'Account menu': 'Menú de cuenta' },
  });
  await flush();
  assert.equal(ctx.idbOpenCalls, 0);
  assert.equal(ctx.signIn.hidden, true);
  assert.equal(ctx.menu.hidden, false);
  assert.equal(ctx.avatar.textContent, 'M');
  assert.equal(ctx.name.textContent, 'maya');
  assert.equal(ctx.summary.getAttribute('aria-label'), 'Menú de cuenta: maya@askstage.tv');

  // Restoring from bfcache after signing out reverts the header to Sign in.
  delete ctx.local['firebase:authUser:AIzaTest:[DEFAULT]'];
  ctx.menu.open = true;
  ctx.window.dispatch('pageshow', { persisted: true });
  await flush();
  assert.equal(ctx.menu.open, false);
  assert.equal(ctx.menu.hidden, true);
  assert.equal(ctx.signIn.hidden, false);
});
