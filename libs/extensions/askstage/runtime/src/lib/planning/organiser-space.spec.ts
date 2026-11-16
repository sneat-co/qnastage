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
  isReplayWithOtherTitle,
  OrganiserSpace,
  REPLAY_WITH_OTHER_TITLE,
  REQUEST_ID_REUSED,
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
  replayWithOtherTitle,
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
  it('registers an askstage team Space titled with the organiser name, with the fixed request ID', async () => {
    const server = new FakeSpaceServer();
    const { organiser, store } = tab(server);
    const space = await organiser.ensure();
    expect(server.calls).toEqual([
      {
        extensionID: 'askstage',
        title: 'Ada Organiser',
        requestID: ORGANISER_SPACE_REQUEST_ID,
      },
    ]);
    expect(space).toEqual({
      id: 'grp_askstage-organiser-space',
      title: 'Ada Organiser',
    });
    expect(store.data[`${ORGANISER_SPACE_TITLE_KEY}.uid-a`]).toBe(
      'Ada Organiser',
    );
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

  it('reuses an AskStage team Space (company) the user already owns: no second one', async () => {
    const server = new FakeSpaceServer();
    const { organiser } = tab(
      server,
      fakePlanner(
        planningSpaces({
          t: { title: 'Studio', type: 'company', roles: ['owner'] },
        }),
      ),
    );
    expect(await organiser.ensure()).toEqual({ id: 't', title: 'Studio' });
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
  it('a double click (two concurrent calls in one tab) sends one register_space', async () => {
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

  it('passes on any other register_space failure, and the next call tries again', async () => {
    const server = new FakeSpaceServer();
    server.failNext = NO_ANSWER;
    const { organiser } = tab(server);
    await expect(organiser.ensure()).rejects.toBe(NO_ANSWER);
    expect((await organiser.ensure()).id).toBe('grp_askstage-organiser-space');
    expect(server.spaces.size).toBe(1);
  });

  it('treats only the replay-with-another-title 400 as "already exists"; any other 400 fails at once', async () => {
    vi.useFakeTimers();
    for (const err of [
      new HttpErrorResponse({ status: 403 }),
      new HttpErrorResponse({
        status: 400,
        error: { error: { message: 'bad request: title is required' } },
      }),
      new HttpErrorResponse({ status: 400, error: null }),
    ]) {
      const server = new FakeSpaceServer();
      server.failNext = err;
      const { organiser } = tab(server);
      // No wait for the user record: the refusal comes back at once.
      await expect(organiser.ensure()).rejects.toBe(err);
    }
    expect(vi.getTimerCount()).toBe(0);
  });

  it("recognises spaceus' replay 400 by its stable code, with any wording (review m4)", () => {
    const at400 = (message: string) =>
      isReplayWithOtherTitle(
        new HttpErrorResponse({ status: 400, error: { error: { message } } }),
      );
    expect(at400('request_id_reused: requestID "r" was reworded')).toBe(true);
    expect(at400('bad request: request_id_reused: anything')).toBe(true);
    expect(at400(`${REQUEST_ID_REUSED}x`)).toBe(true);
    expect(at400('request_id_reused_not: x')).toBe(false);
    expect(at400('the title is empty')).toBe(false);
  });

  it("recognises spaceus' replay 400 by its words on older hosts", () => {
    expect(isReplayWithOtherTitle(replayWithOtherTitle('r'))).toBe(true);
    expect(
      isReplayWithOtherTitle(
        new HttpErrorResponse({
          status: 400,
          error: `requestID "r" ${REPLAY_WITH_OTHER_TITLE}`,
        }),
      ),
    ).toBe(true);
    expect(
      isReplayWithOtherTitle(
        new HttpErrorResponse({ status: 409, error: REPLAY_WITH_OTHER_TITLE }),
      ),
    ).toBe(false);
    expect(isReplayWithOtherTitle(new Error(REPLAY_WITH_OTHER_TITLE))).toBe(
      false,
    );
  });
});

describe('OrganiserSpace: another user in the same tab (review finding 1)', () => {
  it("A plans, signs out, B signs in: B's register_space carries B's name, and A's title is gone", async () => {
    const server = new FakeSpaceServer();
    const planner = fakePlanner([], true, 0, 'Ada Organiser', 'uid-a');
    const { organiser, store } = tab(server, planner);
    await organiser.ensure();
    expect(store.data['askstage.organiserSpaceTitle.uid-a']).toBe(
      'Ada Organiser',
    );
    // A signs out: the tab forgets A's title.
    planner.userID.next(undefined);
    planner.spaces.next([]);
    expect(store.data['askstage.organiserSpaceTitle.uid-a']).toBeUndefined();
    // B signs in, in the same tab, with no Space yet.
    planner.displayName.next('Bea Booker');
    planner.userID.next('uid-b');
    server.spaces.clear(); // B's request ID maps to B's own Space on the server
    await organiser.ensure();
    expect(server.calls.map((c) => c.title)).toEqual([
      'Ada Organiser',
      'Bea Booker',
    ]);
    expect(store.data['askstage.organiserSpaceTitle.uid-b']).toBe('Bea Booker');
  });

  it("even with A's title still stored, B never sends it (titles are kept per user)", async () => {
    const server = new FakeSpaceServer();
    const store = memoryStore({
      'askstage.organiserSpaceTitle.uid-a': 'Ada Organiser',
    });
    const { organiser } = tab(
      server,
      fakePlanner([], true, 0, 'Bea Booker', 'uid-b'),
      store,
    );
    await organiser.ensure();
    expect(server.calls[0].title).toBe('Bea Booker');
  });

  it('refuses while signed out', async () => {
    const server = new FakeSpaceServer();
    const planner = fakePlanner([]);
    planner.userID.next(undefined);
    const { organiser } = tab(server, planner);
    await expect(organiser.ensure()).rejects.toBeInstanceOf(
      OrganiserSpaceError,
    );
    expect(server.calls).toEqual([]);
  });
});

describe('OrganiserSpace: only on a user record that was read (review finding 2)', () => {
  it('a failed user-record read never creates a Space', async () => {
    const server = new FakeSpaceServer();
    const planner = fakePlanner('pending');
    const { organiser } = tab(server, planner);
    const p = organiser.ensure();
    planner.account.next('failed');
    await expect(p).rejects.toBeInstanceOf(OrganiserSpaceError);
    expect(server.calls).toEqual([]);
  });
});

describe('OrganiserSpace: never for an invited member', () => {
  it('a member with no owner or admin role anywhere gets an error and no register_space', async () => {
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
      a: { title: 'A', type: 'group', roles: ['owner'] },
      b: { title: 'B', type: 'group', roles: ['member', 'contributor'] },
      c: { title: 'C', type: 'group' },
      f: { title: 'F', type: 'family', roles: ['member'] },
      t: { title: 'T', type: 'company', roles: ['admin'] },
      u: { title: 'U', type: 'company', roles: ['member'] },
      p: { title: 'P', type: 'personal', roles: ['owner'] },
      x: { title: 'X', roles: ['owner'] },
    };
    expect(planningSpaces(spaces).map((s) => s.id)).toEqual(['a', 't']);
    expect(memberOnlySpaces(spaces)).toBe(3);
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
