// Fail-closed network guard (2026-11-19: specs reached the production API
// through a real SneatApiService). No spec may use the network: every fetch
// and XMLHttpRequest is refused before it leaves the process, and a test
// that tried one fails with the URL, even when the caller swallowed the
// error (an unhandled rejection is ignored by this config). Requests to the
// jsdom page's own origin (http://localhost, Ionic's icon loader) and data:
// URLs are refused too but do not fail the test. Provide a fake source.
import { afterEach } from 'vitest';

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

const urlOf = (input: unknown): string =>
  typeof input === 'string'
    ? input
    : input instanceof URL
      ? input.href
      : String((input as { url?: unknown })?.url ?? input);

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

afterEach(() => {
  if (leaks.length) {
    const urls = leaks.splice(0);
    throw new Error(`the test tried the network: ${urls.join(', ')}`);
  }
});
