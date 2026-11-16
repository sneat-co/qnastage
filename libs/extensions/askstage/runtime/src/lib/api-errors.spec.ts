// @vitest-environment node
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
  errorCode,
  errorText,
  isTryAgain,
  tryAgainDelayMs,
} from './api-errors';

/** An Angular HttpErrorResponse as far as the page reads it. */
const httpError = (
  status: number,
  body: unknown,
  headers: Record<string, string> = {},
) => ({
  status,
  error: body,
  headers: { get: (n: string) => headers[n] ?? null },
});

const CONTRACT = join(
  __dirname,
  '../../../../../../backend/api4askstage/testdata/contract',
);

describe('N2: refusals are translated by code', () => {
  it('knows every code of the contract goldens and never shows the server message', () => {
    const goldens = readdirSync(CONTRACT).filter((f) => f.startsWith('error_'));
    expect(goldens.length).toBeGreaterThan(5);
    for (const f of goldens) {
      const g = JSON.parse(readFileSync(join(CONTRACT, f), 'utf8')) as {
        status: number;
        headers: Record<string, string>;
        body: { error: { code: string; message: string } };
      };
      const err = httpError(g.status, g.body, g.headers);
      expect(errorCode(err), f).toBe(g.body.error.code);
      expect(errorText(err, 'FALLBACK'), f).not.toBe('FALLBACK');
    }
  });

  it('knows the publish refusals (slice 7)', () => {
    const text = (code: string) =>
      errorText(httpError(409, { error: { code } }), 'F');
    expect(text('video_not_available')).toContain('video shows');
    expect(text('start_passed')).toContain('later time');
    expect(text('no_calendar_entry')).toContain('no date');
  });

  it('limit_reached says which limit', () => {
    const lim = (limit?: string) =>
      errorText(
        httpError(409, { error: { code: 'limit_reached', limit } }),
        'F',
      );
    expect(lim('notStarted')).toContain('20 shows that have not started');
    expect(lim('perDay')).toContain('50 shows today');
    expect(lim('moves')).toContain('start time');
    expect(lim('other')).toBe('You have reached the limit of shows.');
    expect(lim()).toBe('You have reached the limit of shows.');
  });

  it('never says "space" (AskStage never shows that word)', () => {
    const codes = readdirSync(CONTRACT)
      .filter((f) => f.startsWith('error_'))
      .map(
        (f) =>
          (
            JSON.parse(readFileSync(join(CONTRACT, f), 'utf8')) as {
              body: { error: { code: string } };
            }
          ).body.error.code,
      );
    for (const code of codes) {
      const t = errorText(httpError(409, { error: { code } }), 'F');
      expect(t, code).not.toMatch(/space/i);
    }
    for (const limit of ['notStarted', 'perDay', 'moves', undefined]) {
      const t = errorText(
        httpError(409, { error: { code: 'limit_reached', limit } }),
        'F',
      );
      expect(t, String(limit)).not.toMatch(/space/i);
    }
  });

  it('reads err.error.error.code, not err.error.message', () => {
    const tooMany = httpError(409, {
      error: { code: 'too_many_waiting', message: 'server text' },
    });
    expect(errorText(tooMany, 'F')).toContain('3 questions waiting');
    expect(errorText(httpError(409, { message: 'x' }), 'F')).toBe('F');
    expect(
      errorText(httpError(409, { error: { code: 'brand_new' } }), 'F'),
    ).toBe('F');
    expect(errorText(new Error('lost'), 'F')).toBe('F');
    expect(errorText(undefined, 'F')).toBe('F');
  });

  it('repeats too_fast and try_again, and a bare 429/503; not unavailable or a refusal', () => {
    const t = (status: number, code?: string) =>
      isTryAgain(httpError(status, code ? { error: { code } } : null));
    expect(t(429, 'too_fast')).toBe(true);
    expect(t(503, 'try_again')).toBe(true);
    expect(t(503, 'unavailable')).toBe(false);
    expect(t(409, 'show_ended')).toBe(false);
    expect(t(429)).toBe(true);
    expect(t(503)).toBe(true);
    expect(t(409)).toBe(false);
    expect(isTryAgain(new Error('x'))).toBe(false);
    expect(isTryAgain(undefined)).toBe(false);
  });

  it('waits the server Retry-After, else 1–3 s', () => {
    const ra = (v: string) =>
      tryAgainDelayMs(httpError(429, null, { 'Retry-After': v }), () => 0.5);
    expect(ra('1')).toBe(1000);
    expect(ra('2')).toBe(2000);
    expect(ra(' 3 ')).toBe(3000);
    expect(ra('0')).toBe(1000);
    expect(ra('600')).toBe(10_000);
    expect(ra('soon')).toBe(2000);
    expect(tryAgainDelayMs({ status: 503 }, () => 0)).toBe(1000);
    expect(tryAgainDelayMs(undefined, () => 0.9999)).toBe(2999);
  });
});

describe('every route the client calls has a backend contract golden', () => {
  // Vitest runs from the workspace root.
  const roots = [
    join(process.cwd(), 'libs/extensions/askstage/runtime/src'),
    join(process.cwd(), 'apps/askstage-app/src'),
  ];

  const sources = (dir: string): string[] =>
    readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
      const p = join(dir, e.name);
      if (e.isDirectory()) return sources(p);
      return /\.ts$/.test(e.name) && !/\.spec\.ts$/.test(e.name) ? [p] : [];
    });

  it('finds no client route without a golden in backend/api4askstage/testdata/contract', () => {
    const routes = new Set<string>();
    for (const file of roots.flatMap(sources))
      for (const m of readFileSync(file, 'utf8').matchAll(
        /'askstage\/([a-z_]+)'/g,
      ))
        routes.add(m[1]);
    expect(routes.size).toBeGreaterThan(10);
    const missing = [...routes].filter(
      (r) => !readdirSync(CONTRACT).includes(`${r}.json`),
    );
    expect(missing).toEqual([]);
  });
});
