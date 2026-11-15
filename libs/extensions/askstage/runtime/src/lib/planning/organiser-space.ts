// The organiser's Space, made silently on the first "Plan a show" (owner,
// 2026-11-15 13:49Z: "Their Space is created silently on the first 'Plan a
// show'. They never see the word 'Space' unless they add a team later.").
// Design approved by the VM at 13:55Z (the "askstage#18 auto-Space note").
//
// - Type `group`, groupKind `general`, through the existing
//   POST spaces/create_space. The server makes the creator member, creator,
//   OWNER and contributor in one transaction (sneat-core-modules
//   spaceus/facade4spaceus/create_space_test.go "group space"). The client
//   still uses the Space only once the user record lists it with an owner or
//   admin role, so a Space without one is never planned in.
// - Titled with the organiser's name. It shows in other Sneat apps as a group
//   with that name.
// - One Space per user: a FIXED request ID. The server derives the Space ID
//   from the user ID and the request ID, so a double click, a second tab or a
//   retry after create_show failed all reach the same Space. A replay must
//   carry the same title; the tab keeps the title it sent (sessionStorage).
//   A replay that still differs (another device, a renamed user) answers 400:
//   the Space exists, so the client re-reads the user record and uses it.
// - Never for an invited member without an owner or admin role anywhere:
//   they are asked to see their team's owner instead (the callers).
//
// No new storage, route or field.

import { HttpErrorResponse } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { filter, firstValueFrom, map, timeout } from 'rxjs';
import { ASKSTAGE_PLANNER, type PlanningSpace } from './planner';

/** One Space per user: the server's Space ID is derived from user ID + this. */
export const ORGANISER_SPACE_REQUEST_ID = 'askstage-organiser-space';

/** The title when the user record has no name. */
export const ORGANISER_SPACE_FALLBACK_TITLE = 'My shows';

/** The tab's memory of the title it sent, for an identical replay. */
export const ORGANISER_SPACE_TITLE_KEY = 'askstage.organiserSpaceTitle';

/** How long to wait for the user record to list the new Space as owned. */
export const ORGANISER_SPACE_WAIT_MS = 15_000;

/** POST spaces/create_space's body (dto4spaceus.CreateSpaceRequest). */
export interface CreateSpaceBody {
  readonly type: 'group';
  readonly groupKind: 'general';
  readonly title: string;
  readonly requestID: string;
}

export interface SpaceCreator {
  /** The new (or replayed) Space's ID. */
  createSpace(body: CreateSpaceBody): Promise<string>;
}

export const ASKSTAGE_SPACE_CREATOR = new InjectionToken<SpaceCreator>(
  'ASKSTAGE_SPACE_CREATOR',
  {
    providedIn: 'root',
    factory: () => {
      const api = inject(SneatApiService);
      return {
        createSpace: async (body) => {
          const a = await firstValueFrom(
            api.post<{ space?: { id?: string } }>('spaces/create_space', body),
          );
          return a?.space?.id ?? '';
        },
      };
    },
  },
);

/** sessionStorage, or nothing when the browser refuses it. */
export interface TabStore {
  get(key: string): string | undefined;
  set(key: string, value: string): void;
}

function webStore(which: 'sessionStorage' | 'localStorage'): TabStore {
  return {
    get: (key) => {
      try {
        return globalThis[which]?.getItem(key) ?? undefined;
      } catch {
        return undefined;
      }
    },
    set: (key, value) => {
      try {
        globalThis[which]?.setItem(key, value);
      } catch {
        // A private window: the replay falls back to the 400 path.
      }
    },
  };
}

export const ASKSTAGE_TAB_STORE = new InjectionToken<TabStore>(
  'ASKSTAGE_TAB_STORE',
  { providedIn: 'root', factory: () => webStore('sessionStorage') },
);

/** This device's choice among several Spaces: a convenience, not stored data. */
export const ASKSTAGE_DEVICE_STORE = new InjectionToken<TabStore>(
  'ASKSTAGE_DEVICE_STORE',
  { providedIn: 'root', factory: () => webStore('localStorage') },
);

/** The Space last used for AskStage on this device. */
export const LAST_PLANNING_SPACE_KEY = 'askstage.lastPlanningSpace';

/** The Space to plan in without asking, or undefined when the user must choose. */
export function silentSpace(
  spaces: readonly PlanningSpace[],
  asked: string | undefined,
  remembered: string | undefined,
): string | undefined {
  if (asked && spaces.some((s) => s.id === asked)) return asked;
  if (spaces.length === 1) return spaces[0].id;
  if (remembered && spaces.some((s) => s.id === remembered)) return remembered;
  return undefined;
}

/** Thrown when the organiser Space could not be made or confirmed as owned. */
export class OrganiserSpaceError extends Error {}

@Injectable({ providedIn: 'root' })
export class OrganiserSpace {
  private readonly planner = inject(ASKSTAGE_PLANNER);
  private readonly creator = inject(ASKSTAGE_SPACE_CREATOR);
  private readonly tab = inject(ASKSTAGE_TAB_STORE);
  private inFlight?: Promise<PlanningSpace>;

  /**
   * The Space a first plan goes into: one the user owns or administers, made
   * now if there is none. Concurrent calls (a double click) share one run.
   */
  ensure(): Promise<PlanningSpace> {
    this.inFlight ??= this.run().finally(() => (this.inFlight = undefined));
    return this.inFlight;
  }

  private ownedNow(): Promise<readonly PlanningSpace[]> {
    return firstValueFrom(
      this.planner.spaces.pipe(
        filter((s): s is readonly PlanningSpace[] => s !== undefined),
      ),
    );
  }

  private async run(): Promise<PlanningSpace> {
    const owned = await this.ownedNow();
    if (owned.length) return owned[0];
    if (
      (await firstValueFrom(
        this.planner.memberSpaces.pipe(filter((n) => n !== undefined)),
      )) ??
      0
    )
      // An invited member: never made a Space of their own here.
      throw new OrganiserSpaceError('member only');

    const title =
      this.tab.get(ORGANISER_SPACE_TITLE_KEY) ??
      (await firstValueFrom(this.planner.displayName)) ??
      ORGANISER_SPACE_FALLBACK_TITLE;
    this.tab.set(ORGANISER_SPACE_TITLE_KEY, title);

    let createdID: string | undefined;
    try {
      createdID = await this.creator.createSpace({
        type: 'group',
        groupKind: 'general',
        title,
        requestID: ORGANISER_SPACE_REQUEST_ID,
      });
    } catch (err) {
      // 400 on a replay with another title: the Space exists already.
      if (!(err instanceof HttpErrorResponse && err.status === 400)) throw err;
    }

    // Use it only once the user record lists it with an owner or admin role.
    try {
      return await firstValueFrom(
        this.planner.spaces.pipe(
          map((spaces) =>
            spaces?.length
              ? (spaces.find((s) => s.id === createdID) ?? spaces[0])
              : undefined,
          ),
          filter((s): s is PlanningSpace => !!s),
          timeout(ORGANISER_SPACE_WAIT_MS),
        ),
      );
    } catch {
      throw new OrganiserSpaceError('not confirmed as owner');
    }
  }
}
