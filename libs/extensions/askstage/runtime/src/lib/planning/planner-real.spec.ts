// The planning screens against the REAL ASKSTAGE_PLANNER factory (review
// findings 2 and 3): only the user-state and auth services are stand-ins,
// fed the shapes SneatUserService emits.

import type { Type } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { SneatAuthStateService, SneatUserService } from '@sneat/auth-core';
import { BehaviorSubject, of } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MyShowsPageComponent } from './my-shows-page.component';
import { NewShowPageComponent } from './new-show-page.component';
import {
  ASKSTAGE_DEVICE_STORE,
  ASKSTAGE_SPACE_CREATOR,
  ASKSTAGE_TAB_STORE,
} from './organiser-space';
import { ASKSTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { ASKSTAGE_PLANNING_API } from './planning-api';
import {
  el,
  FakePlanningApi,
  FakeDialogs,
  has,
  memoryStore,
  settle,
  typeInto,
} from './planning-fakes.testing';

interface UserState {
  record?: unknown;
  userRecordStatus?: 'loading' | 'ready' | 'failed';
}

let userState: BehaviorSubject<UserState>;
let retries: number;
let api: FakePlanningApi;
let creates: unknown[];

const ready = (spaces: Record<string, unknown>): UserState => ({
  userRecordStatus: 'ready',
  record: { title: 'Ada Organiser', spaces },
});

function setup<T>(component: Type<T>) {
  TestBed.configureTestingModule({
    imports: [component],
    providers: [
      provideRouter([]),
      {
        provide: SneatAuthStateService,
        useValue: {
          authStatus: of('authenticated'),
          authUser: of({ uid: 'uid-a' }),
        },
      },
      {
        provide: SneatUserService,
        useValue: {
          userState,
          retryUserRecordInitialization: () => retries++,
        },
      },
      { provide: ASKSTAGE_PLANNING_API, useValue: api },
      { provide: ASKSTAGE_PLANNING_DIALOGS, useValue: new FakeDialogs() },
      {
        provide: ASKSTAGE_SPACE_CREATOR,
        useValue: {
          registerSpace: async (body: { title: string }) => {
            creates.push(body);
            const id = 'grp_new';
            userState.next(
              ready({
                ...((userState.value.record as { spaces?: object })?.spaces ??
                  {}),
                [id]: {
                  title: body.title,
                  type: 'company', // askstageext.SpaceRegistrationProfile
                  roles: ['member', 'creator', 'owner', 'contributor'],
                },
              }),
            );
            return id;
          },
        },
      },
      { provide: ASKSTAGE_DEVICE_STORE, useValue: memoryStore() },
      { provide: ASKSTAGE_TAB_STORE, useValue: memoryStore() },
    ],
  });
  vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
  return TestBed.createComponent(component);
}

beforeEach(() => {
  retries = 0;
  creates = [];
  api = new FakePlanningApi();
});

afterEach(() => TestBed.resetTestingModule());

describe('the real planner: a user record that could not be read', () => {
  for (const [name, state] of [
    ['a failed load', { userRecordStatus: 'failed' }],
    ['a null record', { record: null }],
    ['a null record marked ready', { userRecordStatus: 'ready', record: null }],
  ] as const) {
    it(`${name}: "could not load your account", Retry, and never register_space`, async () => {
      userState = new BehaviorSubject<UserState>(state as UserState);
      const fixture = setup(NewShowPageComponent);
      const text = await settle(fixture);
      expect(has(fixture, 'account-failed')).toBe(true);
      expect(text).toContain('We could not load your account');
      expect(has(fixture, 'create')).toBe(false);
      el(fixture, 'account-retry').click();
      expect(retries).toBe(1);
      expect(creates).toEqual([]);
      expect(api.creates).toEqual([]);
    });
  }

  it('the list page says the same and never offers "Plan a show"', async () => {
    userState = new BehaviorSubject<UserState>({ userRecordStatus: 'failed' });
    const fixture = setup(MyShowsPageComponent);
    await settle(fixture);
    expect(has(fixture, 'account-failed')).toBe(true);
    expect(has(fixture, 'plan-a-show')).toBe(false);
    expect(api.listCalls).toEqual([]);
  });

  it('a record still loading shows neither the form actions nor a create', async () => {
    userState = new BehaviorSubject<UserState>({ userRecordStatus: 'loading' });
    const fixture = setup(NewShowPageComponent);
    await settle(fixture);
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(creates).toEqual([]);
    expect(api.creates).toEqual([]);
  });
});

describe('the real planner: who plans where (only team Spaces count)', () => {
  it('an invited member of a group without owner or admin: "Ask your team\'s owner", never register_space', async () => {
    userState = new BehaviorSubject(
      ready({ g1: { title: 'Crew', type: 'group', roles: ['member'] } }),
    );
    const fixture = setup(NewShowPageComponent);
    const text = await settle(fixture);
    expect(has(fixture, 'ask-owner')).toBe(true);
    expect(text).toContain('Ask the owner to make you an admin.');
    expect(has(fixture, 'create')).toBe(false);
    expect(creates).toEqual([]);
  });

  it('an owner of only family and personal Spaces gets the organiser group made, never "ask the owner"', async () => {
    userState = new BehaviorSubject(
      ready({
        fam: { title: 'Family', type: 'family', roles: ['owner'] },
        me: { title: 'Personal', type: 'personal', roles: ['owner'] },
      }),
    );
    const fixture = setup(NewShowPageComponent);
    await settle(fixture);
    expect(has(fixture, 'ask-owner')).toBe(false);
    expect(has(fixture, 'plan-for')).toBe(false);
    typeInto(fixture, 'title', 'First show');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(creates).toEqual([
      {
        extensionID: 'askstage',
        title: 'Ada Organiser',
        requestID: 'askstage-organiser-space',
      },
    ]);
    expect(api.creates.map((c) => c.spaceID)).toEqual(['grp_new']);
  });

  it('only a member of someone else\'s family also gets the organiser group, not "ask the owner"', async () => {
    userState = new BehaviorSubject(
      ready({ fam: { title: 'Family', type: 'family', roles: ['member'] } }),
    );
    const fixture = setup(NewShowPageComponent);
    await settle(fixture);
    expect(has(fixture, 'ask-owner')).toBe(false);
    typeInto(fixture, 'title', 'First show');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(creates).toHaveLength(1);
  });

  it('a group owner plans in that group, with no register_space', async () => {
    userState = new BehaviorSubject(
      ready({
        g: { title: 'My crew', type: 'group', roles: ['owner'] },
        fam: { title: 'Family', type: 'family', roles: ['owner'] },
      }),
    );
    const fixture = setup(NewShowPageComponent);
    await settle(fixture);
    expect(has(fixture, 'plan-for')).toBe(false); // the family does not count
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(creates).toEqual([]);
    expect(api.creates.map((c) => c.spaceID)).toEqual(['g']);
  });
});

describe('the real planner: an AskStage team Space (company, O-24)', () => {
  it('an owner of a company Space plans in it: no second Space is registered', async () => {
    userState = new BehaviorSubject(
      ready({ t: { title: 'Studio', type: 'company', roles: ['owner'] } }),
    );
    const fixture = setup(NewShowPageComponent);
    await settle(fixture);
    expect(has(fixture, 'plan-for')).toBe(false);
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(creates).toEqual([]);
    expect(api.creates.map((c) => c.spaceID)).toEqual(['t']);
  });

  it('a company and a group the user runs: asks once "Plan for", no registration', async () => {
    userState = new BehaviorSubject(
      ready({
        t: { title: 'Studio', type: 'company', roles: ['admin'] },
        g: { title: 'Crew', type: 'group', roles: ['owner'] },
      }),
    );
    const fixture = setup(NewShowPageComponent);
    await settle(fixture);
    expect(has(fixture, 'plan-for')).toBe(true);
    expect(creates).toEqual([]);
  });

  it('a member of a company without owner or admin: "Ask your team\'s owner", never register_space', async () => {
    userState = new BehaviorSubject(
      ready({ t: { title: 'Studio', type: 'company', roles: ['member'] } }),
    );
    const fixture = setup(NewShowPageComponent);
    await settle(fixture);
    expect(has(fixture, 'ask-owner')).toBe(true);
    expect(creates).toEqual([]);
  });

  it('the first Create registers one team Space, then the next plan reuses it', async () => {
    userState = new BehaviorSubject(ready({}));
    const fixture = setup(NewShowPageComponent);
    await settle(fixture);
    typeInto(fixture, 'title', 'First show');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(creates).toEqual([
      {
        extensionID: 'askstage',
        title: 'Ada Organiser',
        requestID: 'askstage-organiser-space',
      },
    ]);
    TestBed.resetTestingModule();
    const again = setup(NewShowPageComponent);
    await settle(again);
    typeInto(again, 'title', 'Second show');
    el(again, 'create').click();
    await settle(again);
    expect(creates).toHaveLength(1);
    expect(api.creates.map((c) => c.spaceID)).toEqual(['grp_new', 'grp_new']);
  });
});
