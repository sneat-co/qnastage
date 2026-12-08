import { HttpParams } from '@angular/common/http';
import { QnastageDiscountLinks } from './discount-links';
import { Injector } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { firstValueFrom, of, Subject } from 'rxjs';
import { describe, expect, it } from 'vitest';
import {
  SneatPlanningApi,
  channelExternalUrl,
  parsePageChannelInput,
} from './planning-api';
import {
  QNASTAGE_REFERRAL_CONFIG,
  type QnastageReferralConfig,
} from './referral-client';

// Vitest runs from the workspace root (the bundled spec's __dirname is not its source folder).
const CONTRACT = join(process.cwd(), 'backend/api4qnastage/testdata/contract');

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

/** The discount links this device holds (discount-links.ts). */
let heldDiscounts: { code: string; at: string }[] = [];

function setup(answer: unknown, referrals?: QnastageReferralConfig) {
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
      {
        provide: QnastageDiscountLinks,
        useValue: { referralObservations: () => heldDiscounts },
      },
      ...(referrals
        ? [{ provide: QNASTAGE_REFERRAL_CONFIG, useValue: referrals }]
        : []),
    ],
  });
  return { api: injector.get(SneatPlanningApi), calls };
}

describe('SneatPlanningApi (staff routes, contract goldens)', () => {
  it('POST qnastage/create_show: answers {show}', async () => {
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
      { method: 'post', path: 'qnastage/create_show', body },
    ]);
    expect(calls[0].body).toBe(body);
    expect(show).toEqual((golden('create_show') as { show: unknown }).show);
    expect(show.code).toBe('rc8zf4');
    expect(show.state).toBe('planning');
  });

  it('POST qnastage/create_show adds referralCodes only to an explicitly eligible first request', async () => {
    const code = 'mi_00000000000000000000000000000001';
    const observation = { code, at: '2026-11-16T20:00:00.000Z' };
    const requestID = 'abcdefghij0123456789';
    const { api, calls } = setup(golden('create_show'), {
      serverAcceptsReferralCodes: true,
      landing: new URL('https://qnastage.example/approved-referral'),
      isFirstNewShowRequest: (id) => id === requestID,
      store: {
        isReferralCode: (value): value is string => value === code,
        captureReferralFromUrl: () => false,
        readReferralCodes: () => [observation],
      },
    });
    const first = {
      spaceID: 'spacezulu7q',
      requestID,
      title: 'AMA: home studios',
      settings: { callerSeconds: 120, counters: 10 as const },
    };
    const later = { ...first, requestID: 'later-request-0123456789' };
    await api.createShow(first);
    await api.createShow(first);
    await api.createShow(later);
    expect(calls).toEqual([
      {
        method: 'post',
        path: 'qnastage/create_show',
        body: { ...first, referralCodes: [observation] },
      },
      {
        method: 'post',
        path: 'qnastage/create_show',
        body: { ...first, referralCodes: [observation] },
      },
      { method: 'post', path: 'qnastage/create_show', body: later },
    ]);
    expect(calls[2].body).toBe(later);
  });

  it('POST qnastage/create_show adds held discount IDs to an eligible first request only', async () => {
    const code = 'mi_00000000000000000000000000000001';
    const observation = { code, at: '2026-11-16T20:00:00.000Z' };
    const voucher = { code: 'V7K2QX9MPA', at: '2026-11-17T20:00:00.000Z' };
    heldDiscounts = [voucher];
    try {
      const requestID = 'abcdefghij0123456789';
      const { api, calls } = setup(golden('create_show'), {
        serverAcceptsReferralCodes: true,
        landing: new URL('https://qnastage.example/approved-referral'),
        isFirstNewShowRequest: (id) => id === requestID,
        store: {
          isReferralCode: (value): value is string => value === code,
          captureReferralFromUrl: () => false,
          readReferralCodes: () => [observation],
        },
      });
      const first = {
        spaceID: 'spacezulu7q',
        requestID,
        title: 'AMA: home studios',
        settings: { callerSeconds: 120, counters: 10 as const },
      };
      const later = { ...first, requestID: 'later-request-0123456789' };
      await api.createShow(first);
      await api.createShow(later);
      expect(calls.map((c) => c.body)).toEqual([
        { ...first, referralCodes: [observation, voucher] },
        later,
      ]);
      // Without the referral contract nothing local is forwarded.
      const plain = setup(golden('create_show'));
      await plain.api.createShow(first);
      expect(plain.calls[0].body).toBe(first);
    } finally {
      heldDiscounts = [];
    }
  });

  it('waits for the signed first recording and never forwards unowned local hints', async () => {
    const gate = new Subject<void>();
    const { api, calls } = setup(golden('create_show'), {
      serverAcceptsReferralCodes: true,
      accountRecordingEnabled: true,
      beforeNewShow: () => firstValueFrom(gate),
      landing: new URL('https://qnastage.test/app'),
      isFirstNewShowRequest: () => true,
      store: {
        isReferralCode: (v): v is string => typeof v === 'string',
        captureReferralFromUrl: () => true,
        readReferralCodes: () => {
          throw new Error('unowned hints accessed');
        },
      },
    });
    const body = {
      spaceID: 'spacezulu7q',
      requestID: 'abcdefghij0123456789',
      title: 'A show',
      description: 'A description',
      settings: { callerSeconds: 120, counters: 10 as const },
    };
    const made = api.createShow(body);
    expect(calls).toEqual([]);
    gate.next();
    await made;
    expect(calls[0].body).toBe(body);
  });

  it('POST qnastage/edit_show: answers the edited {show}', async () => {
    const { api, calls } = setup(golden('edit_show'));
    const body = {
      spaceID: 'spacezulu7q',
      showID: 'sh_w2rh6vxyqudu7ui7ptux',
      title: 'AMA: small rooms',
    };
    const show = await api.editShow(body);
    expect(calls).toEqual([
      { method: 'post', path: 'qnastage/edit_show', body },
    ]);
    expect(show.title).toBe('AMA: small rooms');
  });

  it('sends a draft channel change and reads the native organizer response', async () => {
    const { api, calls } = setup(golden('edit_show_channel'));
    const channel = { platform: 'youtube', handle: '@second' };
    const body = {
      spaceID: 'spacezulu7q',
      showID: 'sh_m4pduajye6masxnjnl3z',
      channel,
    };
    expect((await api.editShow(body)).channel).toEqual(channel);
    expect(calls).toEqual([
      { method: 'post', path: 'qnastage/edit_show', body },
    ]);
  });

  it('POST qnastage/set_show_visibility: answers {show} with its visibility', async () => {
    // Shape from the A10/A11 lane contract (HTTP 4); swap for the golden
    // set_show_visibility.json once the backend lane lands it.
    const { api, calls } = setup({
      show: {
        ...(golden('edit_show') as { show: object }).show,
        visibility: 'public',
      },
    });
    const body = {
      spaceID: 'spacezulu7q',
      showID: 'sh_w2rh6vxyqudu7ui7ptux',
      visibility: 'public' as const,
    };
    expect((await api.setShowVisibility(body)).visibility).toBe('public');
    expect(calls).toEqual([
      { method: 'post', path: 'qnastage/set_show_visibility', body },
    ]);
  });

  it('POST qnastage/delete_show: answers {}', async () => {
    const { api, calls } = setup(golden('delete_show'));
    const body = { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' };
    await expect(api.deleteShow(body)).resolves.toBeUndefined();
    expect(calls).toEqual([
      { method: 'post', path: 'qnastage/delete_show', body },
    ]);
  });

  it('GET qnastage/planning_shows?spaceID=: answers {shows}', async () => {
    const { api, calls } = setup(golden('planning_shows'));
    const shows = await api.planningShows('spacezulu7q');
    expect(calls).toEqual([
      {
        method: 'get',
        path: 'qnastage/planning_shows',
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

  it('GET qnastage/planning_shows: a mixed list (planning_shows_mixed.json)', async () => {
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
    'GET qnastage/show_by_code: a published show (%s)',
    async (name, state, minutes) => {
      const { api } = setup(golden(name));
      const show = await api.showByCode('any');
      expect(show.state).toBe(state);
      expect(show.publishedAt).toBeDefined();
      expect(show.durationMinutes).toBe(minutes);
      expect(show.start !== undefined).toBe(minutes !== undefined); // a cancelled show has no date
    },
  );

  it('GET qnastage/planning_shows: an answer without shows is an empty list', async () => {
    const { api } = setup({});
    expect(await api.planningShows('s')).toEqual([]);
  });

  it('GET qnastage/show_by_code?code=: answers {show}', async () => {
    const { api, calls } = setup(golden('show_by_code'));
    const show = await api.showByCode('rc8zf4');
    expect(calls).toEqual([
      {
        method: 'get',
        path: 'qnastage/show_by_code',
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
      'level',
      'slug',
      'spaceID',
      'state',
      'title',
      // AP-6d: PlannedShow gains its visibility (A10/A11 lane contract, HTTP 4).
      'visibility',
    ]);
  });

  it('POST qnastage/create_show sends the level', async () => {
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

  it('POST qnastage/edit_show changes the level (edit_show_level.json)', async () => {
    const { api, calls } = setup(golden('edit_show_level'));
    const body = {
      spaceID: 'spacezulu7q',
      showID: 'sh_m4pduajye6masxnjnl3z',
      level: { kind: 'video' as const },
    };
    const show = await api.editShow(body);
    expect(calls).toEqual([
      { method: 'post', path: 'qnastage/edit_show', body },
    ]);
    expect(show.level).toEqual({ kind: 'video' });
  });

  it('POST qnastage/publish_show: answers the scheduled {show} with its date', async () => {
    const { api, calls } = setup(golden('publish_show'));
    const body = { spaceID: 'spacezulu7q', showID: 'sh_m4pduajye6masxnjnl3z' };
    const show = await api.publishShow(body);
    expect(calls).toEqual([
      { method: 'post', path: 'qnastage/publish_show', body },
    ]);
    expect(show).toEqual((golden('publish_show') as { show: unknown }).show);
    expect(show.state).toBe('scheduled');
    expect(show.publishedAt).toBe('2026-11-20T18:00:07.7Z');
    expect(show.start).toBe('2026-11-21T18:00:00Z');
  });

  it('POST qnastage/cancel_show {spaceID, showID}: answers the cancelled {show}', async () => {
    const { api, calls } = setup(golden('cancel_show'));
    const body = { spaceID: 'spacezulu7q', showID: 'sh_oi3l7zqqu4l7ffupjkh3' };
    const show = await api.cancelShow(body);
    expect(calls).toEqual([
      { method: 'post', path: 'qnastage/cancel_show', body },
    ]);
    expect(show.state).toBe('cancelled');
    expect(show.start).toBeUndefined();
  });

  it('GET qnastage/space_ask_page?spaceID=: answers null or {handle, publishedAt}', async () => {
    const empty = setup({ askPage: null });
    expect(await empty.api.getAskPage('spacezulu7q')).toBeNull();
    expect(empty.calls).toEqual([
      {
        method: 'get',
        path: 'qnastage/space_ask_page',
        params: { spaceID: 'spacezulu7q' },
      },
    ]);

    const { api } = setup({
      askPage: { handle: 'alex', publishedAt: '2026-12-07T17:00:00Z' },
    });
    expect(await api.getAskPage('spacezulu7q')).toEqual({
      handle: 'alex',
      publishedAt: '2026-12-07T17:00:00Z',
    });
  });

  it('POST qnastage/claim_ask_page: answers {askPage}', async () => {
    const { api, calls } = setup({
      askPage: { handle: 'alex', publishedAt: '2026-12-07T17:00:00Z' },
    });
    const saved = await api.claimAskPage('spacezulu7q', 'alex');
    expect(calls).toEqual([
      {
        method: 'post',
        path: 'qnastage/claim_ask_page',
        body: { spaceID: 'spacezulu7q', handle: 'alex' },
      },
    ]);
    expect(saved.handle).toBe('alex');
  });

  it('GET qnastage/space_ask_page?spaceID=: answers {askPage, channels} (space_ask_page.json)', async () => {
    const { api } = setup(golden('space_ask_page'));
    const state = await api.getSpaceAskPageState('spacezulu7q');
    expect(state.askPage?.handle).toBe('alex');
    expect(state.channels).toEqual([
      {
        platform: 'youtube',
        handle: '@AlexGotQuestions',
        url: 'https://www.youtube.com/@AlexGotQuestions',
      },
      {
        platform: 'twitch',
        handle: 'alexlive',
        url: 'https://www.twitch.tv/alexlive',
      },
    ]);
  });

  it('POST qnastage/set_space_channels: persists channels (set_space_channels.json)', async () => {
    const { api, calls } = setup(golden('set_space_channels'));
    const channels = [
      {
        platform: 'youtube' as const,
        handle: '@AlexGotQuestions',
        url: 'https://www.youtube.com/@AlexGotQuestions',
      },
      {
        platform: 'twitch' as const,
        handle: 'alexlive',
        url: 'https://www.twitch.tv/alexlive',
      },
    ];
    const saved = await api.setSpaceChannels('spacezulu7q', channels);
    expect(calls).toEqual([
      {
        method: 'post',
        path: 'qnastage/set_space_channels',
        body: { spaceID: 'spacezulu7q', channels },
      },
    ]);
    expect(saved).toEqual(channels);
  });

  it('parsePageChannelInput detects platforms from URLs and formats bare handles', () => {
    expect(
      parsePageChannelInput('https://twitch.tv/alexgaming', 'youtube').channel,
    ).toEqual({
      platform: 'twitch',
      handle: 'alexgaming',
      url: 'https://twitch.tv/alexgaming',
    });
    expect(
      parsePageChannelInput('youtube.com/@AlexGotQuestions', 'twitch').channel,
    ).toEqual({
      platform: 'youtube',
      handle: '@AlexGotQuestions',
      url: 'https://youtube.com/@AlexGotQuestions',
    });
    expect(parsePageChannelInput('alex', 'youtube').channel).toEqual({
      platform: 'youtube',
      handle: '@alex',
      url: 'https://www.youtube.com/@alex',
    });
    expect(parsePageChannelInput('   ', 'youtube').problem).toBeTruthy();
    expect(
      parsePageChannelInput('javascript:alert(1)', 'youtube').problem,
    ).toContain('http://');
    expect(parsePageChannelInput('ftp://example.com/a', 'youtube').problem).toContain(
      'http://',
    );
    expect(
      parsePageChannelInput('HTTPS://youtube.com/@Alex', 'twitch').channel,
    ).toEqual({
      platform: 'youtube',
      handle: '@Alex',
      url: 'https://youtube.com/@Alex',
    });
    expect(
      parsePageChannelInput('a'.repeat(80), 'youtube').problem,
    ).toContain('80 bytes');
    expect(
      parsePageChannelInput(`https://youtube.com/@${'a'.repeat(250)}`, 'youtube')
        .problem,
    ).toContain('256 bytes');
    expect(
      channelExternalUrl({
        platform: 'youtube',
        handle: '@alex',
        url: 'javascript:alert(1)',
      }),
    ).toBeUndefined();
    expect(
      channelExternalUrl({ platform: 'kick', handle: 'alexkick' }),
    ).toBe('https://kick.com/alexkick');
  });
});
