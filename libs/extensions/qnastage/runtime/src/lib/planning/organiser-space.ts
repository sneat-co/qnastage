// The organiser's Space, made silently on the first "Plan a show" (owner,
// 2026-11-15 13:49Z: "Their Space is created silently on the first 'Plan a
// show'. They never see the word 'Space' unless they add a team later.").
// Design approved by the VM at 13:55Z (the "qnastage#18 auto-Space note").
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
//   A replay that still differs (another device, a renamed user) answers 400
//   `request_id_reused: ...`: the Space exists, so the client re-reads the
//   user record and uses it.
// - Never for an invited member without an owner or admin role anywhere:
//   they are asked to see their team's owner instead (the callers).
//
// No new storage, route or field.

import { HttpErrorResponse } from '@angular/common/http';
import { DestroyRef, inject, Injectable, InjectionToken } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { SneatApiService } from '@sneat/api';
import {
  filter,
  firstValueFrom,
  map,
  Observable,
  ReplaySubject,
  takeUntil,
  timeout,
} from 'rxjs';
import { QNASTAGE_PLANNER, type PlanningSpace } from './planner';

/** One Space per user: the server's Space ID is derived from user ID + this. */
export const ORGANISER_SPACE_REQUEST_ID = 'qnastage-organiser-space';

/** The title when the user record has no name. */
export const ORGANISER_SPACE_FALLBACK_TITLE = 'My shows';

/**
 * The tab's memory of the title it sent, for an identical replay. Kept per
 * user (`<key>.<uid>`) and dropped when that user signs out, so another user
 * in the same tab never sends it (review finding 1).
 */
export const ORGANISER_SPACE_TITLE_KEY = 'qnastage.organiserSpaceTitle';

export function organiserTitleKey(uid: string): string {
  return `${ORGANISER_SPACE_TITLE_KEY}.${uid}`;
}

/**
 * The stable code spaceus puts first in its 400 for a request ID replayed
 * with another title (sneat-core-modules spaceus/facade4spaceus
 * create_space_refusal.go, CreateSpaceCodeRequestIDReused).
 */
export const REQUEST_ID_REUSED = 'request_id_reused: ';

/**
 * The words of that 400 on hosts older than the code (facade4spaceus
 * validateIdempotentSpaceReplay): the fallback match.
 */
export const REPLAY_WITH_OTHER_TITLE =
  'was already used for a different space creation request';

/** True for the create_space 400 that means "your Space exists, with another title". */
export function isReplayWithOtherTitle(err: unknown): boolean {
  if (!(err instanceof HttpErrorResponse) || err.status !== 400) return false;
  const body = err.error as { error?: { message?: unknown } } | string | null;
  const message = typeof body === 'string' ? body : body?.error?.message;
  if (typeof message !== 'string') return false;
  // The code first: it is the prefix of the refusal, which the HTTP layer
  // may itself prefix (e.g. "bad request: request_id_reused: ...").
  return (
    message.startsWith(REQUEST_ID_REUSED) ||
    message.includes(`: ${REQUEST_ID_REUSED}`) ||
    message.includes(REPLAY_WITH_OTHER_TITLE)
  );
}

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

export const QNASTAGE_SPACE_CREATOR = new InjectionToken<SpaceCreator>(
  'QNASTAGE_SPACE_CREATOR',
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
  remove(key: string): void;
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
    remove: (key) => {
      try {
        globalThis[which]?.removeItem(key);
      } catch {
        // Nothing stored.
      }
    },
  };
}

export const QNASTAGE_TAB_STORE = new InjectionToken<TabStore>(
  'QNASTAGE_TAB_STORE',
  { providedIn: 'root', factory: () => webStore('sessionStorage') },
);

/** This device's choice among several Spaces: a convenience, not stored data. */
export const QNASTAGE_DEVICE_STORE = new InjectionToken<TabStore>(
  'QNASTAGE_DEVICE_STORE',
  { providedIn: 'root', factory: () => webStore('localStorage') },
);

/** The Space last used for AskStage on this device. */
export const LAST_PLANNING_SPACE_KEY = 'qnastage.lastPlanningSpace';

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
  private readonly planner = inject(QNASTAGE_PLANNER);
  private readonly creator = inject(QNASTAGE_SPACE_CREATOR);
  private readonly tab = inject(QNASTAGE_TAB_STORE);
  private generation = 0;
  private inFlight?: { promise: Promise<PlanningSpace>; cancel: () => void };

  private invalidate(): void {
    this.generation++;
    this.inFlight?.cancel();
    this.inFlight = undefined;
  }

  private assertCurrent(generation: number): void {
    if (generation !== this.generation)
      throw new OrganiserSpaceError('account changed');
  }

  constructor() {
    // Sign-out or another user: forget the previous user's title.
    const destroyRef = inject(DestroyRef);
    destroyRef.onDestroy(() => this.invalidate());
    let previous: string | undefined;
    this.planner.userID
      .pipe(takeUntilDestroyed(destroyRef))
      .subscribe((uid) => {
        if (previous !== uid) this.invalidate();
        if (previous && previous !== uid)
          this.tab.remove(organiserTitleKey(previous));
        previous = uid;
      });
  }

  /**
   * The Space a first plan goes into: one the user owns or administers, made
   * now if there is none. Concurrent calls (a double click) share one run.
   */
  ensure(): Promise<PlanningSpace> {
    if (this.inFlight) return this.inFlight.promise;
    // Capture before the first readiness wait, including sign-out/sign-in to
    // the same uid. Cancellation stops waits, not an already dispatched write.
    const generation = this.generation;
    const cancelled = new ReplaySubject<void>(1);
    const invalidated = firstValueFrom(cancelled).then(() => {
      throw new OrganiserSpaceError('account changed');
    });
    const promise = Promise.race([
      this.run(generation, cancelled),
      invalidated,
    ]).finally(() => {
      cancelled.complete();
      // An old operation must not clear the next account's pending promise.
      if (this.inFlight?.promise === promise) this.inFlight = undefined;
    });
    this.inFlight = { promise, cancel: () => cancelled.next() };
    return promise;
  }

  /**
   * Creates an additional AskStage creator page (group Space) with a fresh
   * request ID and waits for the user record to confirm ownership.
   */
  async createPage(rawTitle: string, requestID?: string): Promise<PlanningSpace> {
    const title = rawTitle.trim() || ORGANISER_SPACE_FALLBACK_TITLE;
    const generation = this.generation;
    const account = await firstValueFrom(
      this.planner.account.pipe(filter((a) => a !== 'loading')),
    );
    this.assertCurrent(generation);
    if (account !== 'ready') throw new OrganiserSpaceError('account not read');
    const uid = await firstValueFrom(this.planner.userID);
    this.assertCurrent(generation);
    if (!uid) throw new OrganiserSpaceError('signed out');

    const reqID =
      requestID ||
      `qnastage-page-${globalThis.crypto?.randomUUID?.() ?? `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`}`;

    const createdID = await this.creator.createSpace({
      type: 'group',
      groupKind: 'general',
      title,
      requestID: reqID,
    });
    this.assertCurrent(generation);
    if (!createdID) throw new OrganiserSpaceError('missing space id');

    try {
      return await firstValueFrom(
        this.planner.spaces.pipe(
          map((spaces) => spaces?.find((s) => s.id === createdID)),
          filter((s): s is PlanningSpace => !!s),
          timeout(ORGANISER_SPACE_WAIT_MS),
        ),
      );
    } catch {
      this.assertCurrent(generation);
      throw new OrganiserSpaceError('not confirmed as owner');
    }
  }

  private async run(
    generation: number,
    cancelled: Observable<void>,
  ): Promise<PlanningSpace> {
    const read = async <T>(source: Observable<T>): Promise<T> => {
      const value = await firstValueFrom(source.pipe(takeUntil(cancelled)));
      this.assertCurrent(generation);
      return value;
    };
    // Only on a user record that was read: a failed or missing one could hide
    // an invited member's group (review finding 2).
    const account = await read(
      this.planner.account.pipe(filter((a) => a !== 'loading')),
    );
    if (account !== 'ready') throw new OrganiserSpaceError('account not read');
    const uid = await read(this.planner.userID);
    if (!uid) throw new OrganiserSpaceError('signed out');
    const owned = await read(
      this.planner.spaces.pipe(
        filter(
          (spaces): spaces is readonly PlanningSpace[] => spaces !== undefined,
        ),
      ),
    );
    this.assertCurrent(generation);
    if (owned.length) return owned[0];
    if (
      (await read(
        this.planner.memberSpaces.pipe(filter((n) => n !== undefined)),
      )) ??
      0
    )
      // An invited member: never made a Space of their own here.
      throw new OrganiserSpaceError('member only');

    const key = organiserTitleKey(uid);
    const title =
      this.tab.get(key) ??
      (await read(this.planner.displayName)) ??
      ORGANISER_SPACE_FALLBACK_TITLE;
    this.assertCurrent(generation);
    this.tab.set(key, title);

    let createdID: string | undefined;
    try {
      createdID = await this.creator.createSpace({
        type: 'group',
        groupKind: 'general',
        title,
        requestID: ORGANISER_SPACE_REQUEST_ID,
      });
    } catch (err) {
      this.assertCurrent(generation);
      // Only the replay-with-another-title 400 means the Space exists already.
      if (!isReplayWithOtherTitle(err)) throw err;
    }

    this.assertCurrent(generation);

    // Use it only once the user record lists it with an owner or admin role.
    try {
      return await read(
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
      this.assertCurrent(generation);
      throw new OrganiserSpaceError('not confirmed as owner');
    }
  }
}
