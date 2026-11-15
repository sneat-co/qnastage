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

describe('SneatPlanningApi (slice 5 routes, contract goldens)', () => {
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
    expect(shows.map((s) => s.code)).toEqual(['rc8zf4']);
  });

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
    expect(Object.keys(show).sort()).toEqual([
      'code',
      'createdAt',
      'createdBy',
      'description',
      'id',
      'spaceID',
      'state',
      'title',
    ]);
  });
});
