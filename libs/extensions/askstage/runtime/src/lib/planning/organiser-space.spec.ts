// The organiser's Space (Tier A): owner rights, one Space per user under a
// double click or two tabs, the 400 replay, and never for an invited member.

import { HttpErrorResponse } from '@angular/common/http';
import { Injector } from '@angular/core';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  ASKSTAGE_SPACE_CREATOR,
  ASKSTAGE_TAB_STORE,
  ORGANISER_SPACE_REQUEST_ID,
  ORGANISER_SPACE_TITLE_KEY,
  ORGANISER_SPACE_WAIT_MS,
  OrganiserSpace,
  OrganiserSpaceError,
  silentSpace,
} from './organiser-space';
import {
  memberOnlySpaces,
  organiserName,
  planningSpaces,
  ASKSTAGE_PLANNER,
} from './planner';
import {
  fakePlanner,
  FakeSpaceServer,
  memoryStore,
  NO_ANSWER,
} from './planning-fakes.testing';

/** One browser tab: its own planner view of the user record and its own sessionStorage. */
function tab(
  server: FakeSpaceServer,
  planner = fakePlanner([]),
  store = memoryStore(),
) {
  server.planners.push(planner);
  const injector = Injector.create({
    providers: [
      { provide: ASKSTAGE_PLANNER, useValue: planner },
      { provide: ASKSTAGE_SPACE_CREATOR, useValue: server },
      { provide: ASKSTAGE_TAB_STORE, useValue: store },
      { provide: OrganiserSpace, useClass: OrganiserSpace },
    ],
  });
  return { organiser: injector.get(OrganiserSpace), planner, store };
}

afterEach(() => vi.useRealTimers());

describe('OrganiserSpace: the creator ends up as owner', () => {
  it('creates a group (general) Space titled with the organiser name, with the fixed request ID', async () => {
    const server = new FakeSpaceServer();
    const { organiser, store } = tab(server);
    const space = await organiser.ensure();
    expect(server.calls).toEqual([
      {
        type: 'group',
        groupKind: 'general',
        title: 'Ada Organiser',
        requestID: ORGANISER_SPACE_REQUEST_ID,
      },
    ]);
    expect(space).toEqual({
      id: 'grp_askstage-organiser-space',
      title: 'Ada Organiser',
    });
    expect(store.data[ORGANISER_SPACE_TITLE_KEY]).toBe('Ada Organiser');
  });

  it('uses the new Space only once the user record lists it with an owner or admin role', async () => {
    vi.useFakeTimers();
    const server = new FakeSpaceServer();
    server.roles = ['member', 'contributor']; // a server that did NOT make the creator owner
    const { organiser } = tab(server);
    const p = organiser.ensure().catch((e: unknown) => e);
    await vi.advanceTimersByTimeAsync(ORGANISER_SPACE_WAIT_MS);
    expect(await p).toBeInstanceOf(OrganiserSpaceError);
  });

  it('reuses a Space the user already owns or administers, without creating one', async () => {
    const server = new FakeSpaceServer();
    const { organiser } = tab(
      server,
      fakePlanner([{ id: 'mine', title: 'Mine' }]),
    );
    expect(await organiser.ensure()).toEqual({ id: 'mine', title: 'Mine' });
    expect(server.calls).toEqual([]);
  });

  it('falls back to "My shows" when the user record has no name', async () => {
    const server = new FakeSpaceServer();
    const { organiser } = tab(server, fakePlanner([], true, 0, null));
    await organiser.ensure();
    expect(server.calls[0].title).toBe('My shows');
  });
});

describe('OrganiserSpace: never a second Space', () => {
  it('a double click (two concurrent calls in one tab) sends one create_space', async () => {
    const server = new FakeSpaceServer();
    let release!: () => void;
    server.gate = new Promise((r) => (release = r));
    const { organiser } = tab(server);
    const a = organiser.ensure();
    const b = organiser.ensure();
    release();
    expect(await a).toEqual(await b);
    expect(server.calls).toHaveLength(1);
    expect(server.spaces.size).toBe(1);
  });

  it('two tabs at once reach the same Space (the server derives its ID from the request ID)', async () => {
    const server = new FakeSpaceServer();
    let release!: () => void;
    server.gate = new Promise((r) => (release = r));
    const one = tab(server);
    const two = tab(server);
    const a = one.organiser.ensure();
    const b = two.organiser.ensure();
    release();
    const [sa, sb] = await Promise.all([a, b]);
    expect(sa.id).toBe(sb.id);
    expect(server.calls).toHaveLength(2);
    expect(server.spaces.size).toBe(1);
  });

  it('a retry in the same tab resends the same title, so the replay returns the same Space', async () => {
    const server = new FakeSpaceServer();
    const first = tab(server);
    const id = (await first.organiser.ensure()).id;
    // The user record has not caught up in a new view, and the name changed meanwhile.
    const retry = tab(server, fakePlanner([], true, 0, 'Renamed'), first.store);
    server.planners.length = 0;
    setTimeout(() =>
      retry.planner.spaces.next([{ id, title: 'Ada Organiser' }]),
    );
    expect((await retry.organiser.ensure()).id).toBe(id);
    expect(server.calls[1].title).toBe('Ada Organiser');
    expect(server.spaces.size).toBe(1);
  });

  it('a replay with another title (another device) answers 400: the existing Space is read back and used, no error', async () => {
    const server = new FakeSpaceServer();
    const id = (await tab(server).organiser.ensure()).id;
    server.planners.length = 0;
    const other = tab(server, fakePlanner([], true, 0, 'Ada on a phone'));
    const p = other.organiser.ensure();
    setTimeout(() =>
      other.planner.spaces.next([{ id, title: 'Ada Organiser' }]),
    );
    expect((await p).id).toBe(id);
    expect(server.spaces.size).toBe(1);
  });

  it('passes on any other create_space failure, and the next call tries again', async () => {
    const server = new FakeSpaceServer();
    server.failNext = NO_ANSWER;
    const { organiser } = tab(server);
    await expect(organiser.ensure()).rejects.toBe(NO_ANSWER);
    expect((await organiser.ensure()).id).toBe('grp_askstage-organiser-space');
    expect(server.spaces.size).toBe(1);
  });

  it('treats only a 400 as "already exists"', async () => {
    const server = new FakeSpaceServer();
    server.failNext = new HttpErrorResponse({ status: 403 });
    const { organiser } = tab(server);
    await expect(organiser.ensure()).rejects.toBeInstanceOf(HttpErrorResponse);
  });
});

describe('OrganiserSpace: never for an invited member', () => {
  it('a member with no owner or admin role anywhere gets an error and no create_space', async () => {
    const server = new FakeSpaceServer();
    const { organiser } = tab(server, fakePlanner([], true, 1));
    await expect(organiser.ensure()).rejects.toBeInstanceOf(
      OrganiserSpaceError,
    );
    expect(server.calls).toEqual([]);
  });
});

describe('helpers', () => {
  it('counts member-only Spaces and finds the organiser name', () => {
    const spaces = {
      a: { title: 'A', roles: ['owner'] },
      b: { title: 'B', roles: ['member', 'contributor'] },
      c: { title: 'C' },
    };
    expect(planningSpaces(spaces).map((s) => s.id)).toEqual(['a']);
    expect(memberOnlySpaces(spaces)).toBe(2);
    expect(memberOnlySpaces(undefined)).toBe(0);
    expect(organiserName({ title: ' Ada ' })).toBe('Ada');
    expect(organiserName({ names: { fullName: 'Ada L' } })).toBe('Ada L');
    expect(organiserName({ names: { firstName: 'Ada' } })).toBe('Ada');
    expect(organiserName({})).toBeUndefined();
    expect(organiserName(null)).toBeUndefined();
  });

  it('picks the Space silently only when it can', () => {
    const two = [
      { id: 'a', title: 'A' },
      { id: 'b', title: 'B' },
    ];
    expect(silentSpace(two, 'b', undefined)).toBe('b');
    expect(silentSpace(two, 'x', 'a')).toBe('a');
    expect(silentSpace(two, undefined, undefined)).toBeUndefined();
    expect(silentSpace(two, undefined, 'gone')).toBeUndefined();
    expect(silentSpace([two[0]], undefined, undefined)).toBe('a');
  });
});
