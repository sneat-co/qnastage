// The organiser's team Space, registered silently on the first "Plan a show"
// (owner, 2026-11-15 13:49Z: "Their Space is created silently on the first
// 'Plan a show'. They never see the word 'Space' unless they add a team
// later."; O-24, 2026-11-16: the first "New show" creates the creator's team
// Space automatically, "Yes.").
//
// - Through the platform's unified space registration (sneat-specs decision
//   0006): POST spaces/register_space {extensionID: "askstage", title,
//   requestID}. The type is not sent: it comes from AskStage's registration
//   profile (backend askstageext.SpaceRegistrationProfile, `company`: the team
//   are members, the audience is not). The server makes the creator member,
//   creator, OWNER and contributor, and writes "askstage" into the Space's
//   modules (sneat-core-modules spaceus/facade4spaceus/register_space.go). The
//   client still uses the Space only once the user record lists it with an
//   owner or admin role, so a Space without one is never planned in.
// - Creating the Space and writing its module marker are two transactions on
//   the server (register_space's own "Atomicity" note: a Space worker cannot
//   read a Space before it exists); a replay with the same request ID re-runs
//   the second and converges.
// - Titled with the organiser's name. It shows in other Sneat apps as a team
//   with that name.
// - One Space per user: a FIXED request ID. The server derives the Space ID
//   from the user ID and the request ID, so a double click, a second tab or a
//   retry after create_show failed all reach the same Space. A replay must
//   carry the same title; the tab keeps the title it sent (sessionStorage).
//   A replay that still differs (another device, a renamed user) answers 400
//   `request_id_reused: ...`: the Space exists, so the client re-reads the
//   user record and uses it.
// - A creator who already owns or administers a team Space gets no second
//   one: it is used instead (planner.ts, which Spaces count).
// - Never for an invited member without an owner or admin role anywhere:
//   they are asked to see their team's owner instead (the callers).
//
// No new storage, route or field.

import { HttpErrorResponse } from '@angular/common/http';
import { DestroyRef, inject, Injectable, InjectionToken } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { SneatApiService } from '@sneat/api';
import { filter, firstValueFrom, map, timeout } from 'rxjs';
import { ASKSTAGE_PLANNER, type PlanningSpace } from './planner';

/** One Space per user: the server's Space ID is derived from user ID + this. */
export const ORGANISER_SPACE_REQUEST_ID = 'askstage-organiser-space';

/** The title when the user record has no name. */
export const ORGANISER_SPACE_FALLBACK_TITLE = 'My shows';

/**
 * The tab's memory of the title it sent, for an identical replay. Kept per
 * user (`<key>.<uid>`) and dropped when that user signs out, so another user
 * in the same tab never sends it (review finding 1).
 */
export const ORGANISER_SPACE_TITLE_KEY = 'askstage.organiserSpaceTitle';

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

/** True for the register_space (create-space) 400 that means "your Space exists, with another title". */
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

/** The extension the organiser's Space is registered for (const4askstage.ExtensionID). */
export const ASKSTAGE_EXTENSION_ID = 'askstage';

/** The unified space-registration route (sneat-core-modules api4spaceus). */
export const REGISTER_SPACE_PATH = 'spaces/register_space';

/** POST spaces/register_space's body (dto4spaceus.RegisterSpaceRequest). */
export interface RegisterSpaceBody {
  readonly extensionID: typeof ASKSTAGE_EXTENSION_ID;
  readonly title: string;
  readonly requestID: string;
}

export interface SpaceCreator {
  /** The new (or replayed) Space's ID. */
  registerSpace(body: RegisterSpaceBody): Promise<string>;
}

export const ASKSTAGE_SPACE_CREATOR = new InjectionToken<SpaceCreator>(
  'ASKSTAGE_SPACE_CREATOR',
  {
    providedIn: 'root',
    factory: () => {
      const api = inject(SneatApiService);
      return {
        registerSpace: async (body) => {
          // dto4spaceus.RegisterSpaceResponse: {spaceID, modules, publicSlug?}.
          const a = await firstValueFrom(
            api.post<{ spaceID?: string }>(REGISTER_SPACE_PATH, body),
          );
          return a?.spaceID ?? '';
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

  constructor() {
    // Sign-out or another user: forget the previous user's title.
    let previous: string | undefined;
    this.planner.userID
      .pipe(takeUntilDestroyed(inject(DestroyRef)))
      .subscribe((uid) => {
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
    // Only on a user record that was read: a failed or missing one could hide
    // an invited member's group (review finding 2).
    const account = await firstValueFrom(
      this.planner.account.pipe(filter((a) => a !== 'loading')),
    );
    if (account !== 'ready') throw new OrganiserSpaceError('account not read');
    const uid = await firstValueFrom(this.planner.userID);
    if (!uid) throw new OrganiserSpaceError('signed out');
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

    const key = organiserTitleKey(uid);
    const title =
      this.tab.get(key) ??
      (await firstValueFrom(this.planner.displayName)) ??
      ORGANISER_SPACE_FALLBACK_TITLE;
    this.tab.set(key, title);

    let createdID: string | undefined;
    try {
      createdID = await this.creator.registerSpace({
        extensionID: ASKSTAGE_EXTENSION_ID,
        title,
        requestID: ORGANISER_SPACE_REQUEST_ID,
      });
    } catch (err) {
      // Only the replay-with-another-title 400 means the Space exists already.
      if (!isReplayWithOtherTitle(err)) throw err;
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
