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
  '../../../../../../backend/api4qnastage/testdata/contract',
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

  it('tells a full stage and a lost guest apart from other refusals', () => {
    const t = (status: number, code: string) =>
      errorText(httpError(status, { error: { code } }), 'F');
    expect(t(409, 'stage_full')).toContain('at most 6 people can be on air');
    expect(t(404, 'guest_not_found')).toContain('no longer a guest');
    expect(t(404, 'not_found')).not.toContain('guest');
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

  it('never says "space" (QnAStage never shows that word)', () => {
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

describe('every route NAME the client calls has a backend contract golden', () => {
  // Names only: this does not prove a request's shape or a response's shape.
  const roots = [
    join(__dirname, '..'),
    join(__dirname, '../../../../../../apps/qnastage-app/src'),
  ];

  const sources = (dir: string): string[] =>
    readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
      const p = join(dir, e.name);
      if (e.isDirectory()) return sources(p);
      return /\.ts$/.test(e.name) && !/\.spec\.ts$/.test(e.name) ? [p] : [];
    });

  // Template routes (`qnastage/<root>/${code}/...`): the root, and the goldens
  // that stand for it (a golden name is `<root>_*` or one of the listed ones).
  const TEMPLATE_GOLDENS: Record<string, readonly string[]> = {
    host: ['host_board_host.json'],
    ask: ['ask.json'],
    board: ['live_live.json', 'list.json', 'page.json'],
    // A10/A11 public reads (lane contract 2026-11-19, HTTP 1–3).
    channel: ['channel.json'],
    public_page: ['public_page.json', 'public_page_question.json'],
    // The platform admin's page (qnastage#158): qnastage/admin/${name}.
    admin: [
      'admin_switches.json',
      'admin_creators.json',
      'admin_purchases.json',
      'admin_discounts.json',
      'admin_problems.json',
      'admin_lookup.json',
      'admin_free_shows.json',
      'admin_disable_discount.json',
      'admin_create_free_shows.json',
      'admin_revoke_free_shows.json',
    ],
  };

  const scan = () => {
    const routes = new Set<string>();
    const templateRoots = new Set<string>();
    for (const file of roots.flatMap(sources)) {
      const text = readFileSync(file, 'utf8');
      for (const m of text.matchAll(/'qnastage\/([a-z_]+)'/g)) routes.add(m[1]);
      for (const m of text.matchAll(/`qnastage\/([a-z_]+)\/\$\{/g))
        templateRoots.add(m[1]);
    }
    return { routes, templateRoots };
  };

  it('finds no client route without a golden in backend/api4qnastage/testdata/contract', () => {
    const { routes, templateRoots } = scan();
    expect(routes.size).toBeGreaterThan(10);
    // The planning screens' date routes are plain literals in planning-api.ts.
    for (const r of ['set_show_date', 'change_show_date', 'remove_show_date'])
      expect(routes).toContain(r);
    expect([...templateRoots].sort()).toEqual([
      'admin',
      'ask',
      'board',
      'channel',
      'host',
      'public_page',
    ]);
    const goldens = readdirSync(CONTRACT);
    const missing = [
      ...[...routes].filter((r) => !goldens.includes(`${r}.json`)),
      ...[...templateRoots].flatMap((r) =>
        (TEMPLATE_GOLDENS[r] ?? [`${r}_*`]).filter((g) => !goldens.includes(g)),
      ),
    ];
    expect(missing).toEqual([]);
  });
});
