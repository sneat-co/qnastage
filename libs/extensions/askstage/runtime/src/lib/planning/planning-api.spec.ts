import { HttpParams } from '@angular/common/http';
import { Injector } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { of } from 'rxjs';
import { describe, expect, it } from 'vitest';
import { SneatPlanningApi } from './planning-api';

// Vitest runs from the workspace root (the bundled spec's __dirname is not its source folder).
const CONTRACT = join(process.cwd(), 'backend/api4askstage/testdata/contract');

const golden = (name: string) =>
  (
    JSON.parse(readFileSync(join(CONTRACT, `${name}.json`), 'utf8')) as {
      body: unknown;
    }
  ).body;

interface Call {
  method: 'get' | 'post';
  path: string;
  body?: unknown;
  params?: Record<string, string>;
}

function setup(answer: unknown) {
  const calls: Call[] = [];
  const fake = {
    post: (path: string, body: unknown) => {
      calls.push({ method: 'post', path, body });
      return of(answer);
    },
    get: (path: string, params?: HttpParams) => {
      const p: Record<string, string> = {};
      for (const k of params?.keys() ?? []) p[k] = params?.get(k) ?? '';
      calls.push({ method: 'get', path, params: p });
      return of(answer);
    },
  };
  const injector = Injector.create({
    providers: [
      { provide: SneatApiService, useValue: fake },
      { provide: SneatPlanningApi, useClass: SneatPlanningApi },
    ],
  });
  return { api: injector.get(SneatPlanningApi), calls };
}

describe('SneatPlanningApi (staff routes, contract goldens)', () => {
  it('POST askstage/create_show: answers {show}', async () => {
    const { api, calls } = setup(golden('create_show'));
    const body = {
      spaceID: 'spacezulu7q',
      requestID: 'abcdefghij0123456789',
      title: 'AMA: home studios',
      description: 'We talk about home studios.',
      settings: {
        visibility: 'unlisted',
        callerSeconds: 120,
        counters: 10 as const,
      },
    };
    const show = await api.createShow(body);
    expect(calls).toEqual([
      { method: 'post', path: 'askstage/create_show', body },
    ]);
    expect(show).toEqual((golden('create_show') as { show: unknown }).show);
    expect(show.code).toBe('rc8zf4');
    expect(show.state).toBe('planning');
  });

  it('POST askstage/edit_show: answers the edited {show}', async () => {
    const { api, calls } = setup(golden('edit_show'));
    const body = {
      spaceID: 'spacezulu7q',
      showID: 'sh_w2rh6vxyqudu7ui7ptux',
      title: 'AMA: small rooms',
    };
    const show = await api.editShow(body);
    expect(calls).toEqual([
      { method: 'post', path: 'askstage/edit_show', body },
    ]);
    expect(show.title).toBe('AMA: small rooms');
  });

  it('POST askstage/delete_show: answers {}', async () => {
    const { api, calls } = setup(golden('delete_show'));
    const body = { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' };
    await expect(api.deleteShow(body)).resolves.toBeUndefined();
    expect(calls).toEqual([
      { method: 'post', path: 'askstage/delete_show', body },
    ]);
  });

  it('GET askstage/planning_shows?spaceID=: answers {shows}', async () => {
    const { api, calls } = setup(golden('planning_shows'));
    const shows = await api.planningShows('spacezulu7q');
    expect(calls).toEqual([
      {
        method: 'get',
        path: 'askstage/planning_shows',
        params: { spaceID: 'spacezulu7q' },
      },
    ]);
    // The plan, then the published show (slice 9): one list, told apart by state.
    expect(shows.map((s) => s.code)).toEqual(['rc8zf4', 'xjgcx2']);
    expect(shows[0].state).toBe('planning');
    expect(shows[1].state).toBe('scheduled');
    expect(shows[1].publishedAt).toBe('2026-11-20T18:00:00Z');
    expect(shows[1].start).toBe('2026-11-20T20:00:00Z');
    expect(shows[1].durationMinutes).toBe(60);
  });

  it('GET askstage/planning_shows: a mixed list (planning_shows_mixed.json)', async () => {
    const { api } = setup(golden('planning_shows_mixed'));
    const shows = await api.planningShows('spacezulu7q');
    expect(shows.map((s) => s.state)).toEqual([
      'planning',
      'planning',
      'scheduled',
      'live',
    ]);
    expect(shows[0].start).toBe('2026-11-21T18:00:00Z');
    expect(shows[1].start).toBeUndefined();
    expect(shows[2].durationMinutes).toBe(45);
    expect(shows[2].publishedAt).toBeDefined();
    expect(shows[3].publishedAt).toBeDefined();
    expect(shows[3].durationMinutes).toBe(60); // live
  });

  it.each([
    ['show_by_code_scheduled', 'scheduled', 45],
    ['show_by_code_live', 'live', 60],
    ['show_by_code_cancelled', 'cancelled', undefined],
  ])(
    'GET askstage/show_by_code: a published show (%s)',
    async (name, state, minutes) => {
      const { api } = setup(golden(name));
      const show = await api.showByCode('any');
      expect(show.state).toBe(state);
      expect(show.publishedAt).toBeDefined();
      expect(show.durationMinutes).toBe(minutes);
      expect(show.start !== undefined).toBe(minutes !== undefined); // a cancelled show has no date
    },
  );

  it('GET askstage/planning_shows: an answer without shows is an empty list', async () => {
    const { api } = setup({});
    expect(await api.planningShows('s')).toEqual([]);
  });

  it('GET askstage/show_by_code?code=: answers {show}', async () => {
    const { api, calls } = setup(golden('show_by_code'));
    const show = await api.showByCode('rc8zf4');
    expect(calls).toEqual([
      {
        method: 'get',
        path: 'askstage/show_by_code',
        params: { code: 'rc8zf4' },
      },
    ]);
    expect(show.state).toBe('planning');
    expect(show.level).toEqual({ kind: 'text' });
    expect(Object.keys(show).sort()).toEqual([
      'code',
      'createdAt',
      'createdBy',
      'description',
      'id',
      'languages',
      'level',
      'spaceID',
      'state',
      'title',
    ]);
  });

  it('POST askstage/create_show sends the level', async () => {
    const { api, calls } = setup(golden('create_show'));
    const body = {
      spaceID: 'spacezulu7q',
      requestID: 'abcdefghij0123456789',
      title: 'AMA: home studios',
      settings: { callerSeconds: 120, counters: 10 as const },
      level: { kind: 'video' as const },
    };
    await api.createShow(body);
    expect(calls[0].body).toEqual(body);
  });

  it('POST askstage/edit_show changes the level (edit_show_level.json)', async () => {
    const { api, calls } = setup(golden('edit_show_level'));
    const body = {
      spaceID: 'spacezulu7q',
      showID: 'sh_m4pduajye6masxnjnl3z',
      level: { kind: 'video' as const },
    };
    const show = await api.editShow(body);
    expect(calls).toEqual([
      { method: 'post', path: 'askstage/edit_show', body },
    ]);
    expect(show.level).toEqual({ kind: 'video' });
  });

  it('POST askstage/publish_show: answers the scheduled {show} with its date', async () => {
    const { api, calls } = setup(golden('publish_show'));
    const body = { spaceID: 'spacezulu7q', showID: 'sh_m4pduajye6masxnjnl3z' };
    const show = await api.publishShow(body);
    expect(calls).toEqual([
      { method: 'post', path: 'askstage/publish_show', body },
    ]);
    expect(show).toEqual((golden('publish_show') as { show: unknown }).show);
    expect(show.state).toBe('scheduled');
    expect(show.publishedAt).toBe('2026-11-20T18:00:07.7Z');
    expect(show.start).toBe('2026-11-21T18:00:00Z');
  });

  it('POST askstage/cancel_show {spaceID, showID}: answers the cancelled {show}', async () => {
    const { api, calls } = setup(golden('cancel_show'));
    const body = { spaceID: 'spacezulu7q', showID: 'sh_oi3l7zqqu4l7ffupjkh3' };
    const show = await api.cancelShow(body);
    expect(calls).toEqual([
      { method: 'post', path: 'askstage/cancel_show', body },
    ]);
    expect(show.state).toBe('cancelled');
    expect(show.start).toBeUndefined();
  });

  it('POST askstage/create_show: sends languages in order and answers them (create_show_languages.json)', async () => {
    const { api, calls } = setup(golden('create_show_languages'));
    const body = {
      spaceID: 'spacezulu7q',
      requestID: 'abcdefghij0123456789',
      title: 'AMA: home studios',
      settings: { callerSeconds: 120, counters: 10 as const },
      languages: ['de', 'en'],
    };
    const show = await api.createShow(body);
    expect(calls[0].body).toEqual(body);
    expect(show.languages).toEqual(['de', 'en']);
  });

  it('POST askstage/edit_show: sends the new languages (edit_show_languages.json)', async () => {
    const { api, calls } = setup(golden('edit_show_languages'));
    const body = {
      spaceID: 'spacezulu7q',
      showID: 'sh_w2rh6vxyqudu7ui7ptux',
      languages: ['pt'],
    };
    const show = await api.editShow(body);
    expect(calls[0].body).toEqual(body);
    expect(show.languages.length).toBeGreaterThan(0);
  });

  it('GET askstage/planning_shows?language=: sends the code and answers the matching shows (planning_shows_language.json)', async () => {
    const { api, calls } = setup(golden('planning_shows_language'));
    const shows = await api.planningShows('spacezulu7q', 'de');
    expect(calls[0].params).toEqual({ spaceID: 'spacezulu7q', language: 'de' });
    expect(shows.length).toBeGreaterThan(0);
    for (const s of shows) expect(s.languages).toContain('de');
  });

  it('GET askstage/planning_shows?language= with no match answers an empty list (planning_shows_language_none.json)', async () => {
    const { api } = setup(golden('planning_shows_language_none'));
    expect(await api.planningShows('spacezulu7q', 'ja')).toEqual([]);
  });

  it('GET askstage/planning_shows without a language sends no language parameter', async () => {
    const { api, calls } = setup(golden('planning_shows'));
    await api.planningShows('spacezulu7q');
    expect(calls[0].params).toEqual({ spaceID: 'spacezulu7q' });
  });

  it('every show of the goldens carries languages (an array, never missing)', () => {
    for (const name of ['create_show', 'planning_shows', 'show_by_code']) {
      const b = golden(name) as {
        show?: { languages: unknown };
        shows?: { languages: unknown }[];
      };
      for (const s of b.shows ?? [b.show])
        expect(Array.isArray(s?.languages)).toBe(true);
    }
  });
});
