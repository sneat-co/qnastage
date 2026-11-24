// Fail-closed network guard (2026-11-19: specs reached the production API
// through a real SneatApiService). No spec may use the network: fetch,
// XMLHttpRequest, WebSocket, EventSource, navigator.sendBeacon and Node's
// http/https request/get are refused before anything leaves the process,
// and a test that tried a non-local URL fails with the URL, even when the
// caller swallowed the error (this config ignores unhandled rejections). A
// request fired after a file's last test fails that file (afterAll).
// Requests to the jsdom page's own origin (http://localhost, Ionic's icon
// loader) and data: URLs are refused too but do not fail the test. Provide
// a fake source instead. globalThis.__qnastageNetworkGuard lets the guard's
// own spec prove it is loaded.
import http from 'node:http';
import https from 'node:https';
import { syncBuiltinESMExports } from 'node:module';
import { afterAll, afterEach } from 'vitest';

const leaks: string[] = [];

function refuse(url: string): Error {
  let local = url.startsWith('data:');
  try {
    local ||= new URL(url, 'http://localhost/').hostname === 'localhost';
  } catch {
    local = true; // not a URL anything could reach
  }
  if (!local) leaks.push(url);
  return new Error(`network access in a test: ${url}`);
}

const urlOf = (input: unknown): string => {
  if (typeof input === 'string') return input;
  if (input instanceof URL) return input.href;
  const o = input as {
    url?: unknown;
    href?: unknown;
    protocol?: string;
    hostname?: string;
    host?: string;
    path?: string;
  };
  if (typeof o?.url === 'string') return o.url;
  if (typeof o?.href === 'string') return o.href;
  if (o?.hostname || o?.host)
    return `${o.protocol ?? 'http:'}//${o.hostname ?? o.host}${o.path ?? ''}`;
  return String(input);
};

globalThis.fetch = ((input: unknown) =>
  Promise.reject(refuse(urlOf(input)))) as typeof fetch;

if (typeof XMLHttpRequest !== 'undefined') {
  XMLHttpRequest.prototype.open = function (
    this: XMLHttpRequest,
    _method: string,
    url: string | URL,
  ) {
    throw refuse(urlOf(url));
  } as typeof XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.send = function () {
    throw refuse('(XMLHttpRequest.send)');
  };
}

/** A constructor that refuses its URL (WebSocket, EventSource). */
function refusing(name: string) {
  return class {
    constructor(url: string | URL) {
      throw refuse(urlOf(url) || name);
    }
  };
}
for (const name of ['WebSocket', 'EventSource'] as const)
  Object.defineProperty(globalThis, name, {
    configurable: true,
    writable: true,
    value: refusing(name),
  });

if (typeof navigator !== 'undefined')
  Object.defineProperty(navigator, 'sendBeacon', {
    configurable: true,
    value: (url: string | URL) => {
      refuse(urlOf(url));
      return false;
    },
  });

for (const mod of [http, https]) {
  const deny = (input: unknown) => {
    throw refuse(urlOf(input));
  };
  mod.request = deny as typeof mod.request;
  mod.get = deny as typeof mod.get;
}
syncBuiltinESMExports(); // named imports of request/get see the guard too

(globalThis as { __qnastageNetworkGuard?: unknown }).__qnastageNetworkGuard = {
  leaks: () => [...leaks],
  clear: () => void leaks.splice(0),
};

function check(when: string): void {
  if (leaks.length) {
    const urls = leaks.splice(0);
    throw new Error(`the ${when} tried the network: ${urls.join(', ')}`);
  }
}
afterEach(() => check('test'));
afterAll(() => check('file (after its last test)'));
