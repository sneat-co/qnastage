// Who is planning: signed in or not, the Spaces they may plan in, and the
// Spaces they only belong to.
//
// Only a Space's owner or admin may plan its shows (Sheet 1a, R5). The roles
// come from the user record's Space briefs; they only choose which Spaces the
// screens offer. The server checks the roles again on every call.
//
// AskStage never says "Space" (owner, 2026-11-15 13:49Z): an organiser with
// none gets one made on their first "Plan a show" (organiser-space.ts).
//
// Only TEAM Spaces count: `company` (what AskStage registers, decision 0006)
// and `group` (owner-default ruling on review finding 3, reversible; also any
// organiser Space made before register_space). Plans go into a team the user
// owns or administers, so a creator who already has one gets no second one;
// family and personal Spaces are ignored, so a user who has only those (or is
// only a family member) gets the organiser Space registered the normal way.
// "Ask your team's owner" is only for a member of a team without owner or
// admin rights there.

import { inject, InjectionToken } from '@angular/core';
import { SneatAuthStateService, SneatUserService } from '@sneat/auth-core';
import { map, type Observable } from 'rxjs';

export interface PlanningSpace {
  readonly id: string;
  readonly title: string;
}

/**
 * The user record as planning needs it: `ready` only when it was read
 * (`userRecordStatus === 'ready'` with a record); `failed` when the read
 * failed or found no record. Nothing is ever created unless `ready`.
 */
export type AccountState = 'loading' | 'ready' | 'failed';

export interface Planner {
  /** `undefined` while sign-in is still being decided. */
  readonly signedIn: Observable<boolean | undefined>;
  /** The signed-in user's ID: tab memory is kept per user. */
  readonly userID: Observable<string | undefined>;
  readonly account: Observable<AccountState>;
  /** Reads the user record again after `failed`. */
  retry(): void;
  /** Team Spaces where the user is an owner or admin. `undefined` unless the account is `ready`. */
  readonly spaces: Observable<readonly PlanningSpace[] | undefined>;
  /**
   * How many team Spaces the user belongs to without an owner or admin role
   * (a team they were invited to). `undefined` unless the account is `ready`.
   */
  readonly memberSpaces: Observable<number | undefined>;
  /** The name a new organiser Space is given (never shown in AskStage). */
  readonly displayName: Observable<string | undefined>;
}

/** The roles that may plan (backend facade4askstage SpaceRoleOwner, SpaceRoleAdmin). */
export const PLANNING_ROLES: readonly string[] = ['owner', 'admin'];

interface SpaceBrief {
  readonly title?: string;
  readonly type?: string;
  readonly roles?: readonly string[];
}

/**
 * The Space types AskStage plans in (see the header): `company` first, the
 * type AskStage's registration profile gives a new organiser Space.
 */
export const PLANNING_SPACE_TYPES: readonly string[] = ['company', 'group'];

const isTeam = (b: SpaceBrief | undefined) =>
  !!b?.type && PLANNING_SPACE_TYPES.includes(b.type);
const plans = (b: SpaceBrief | undefined) =>
  !!b?.roles?.some((r) => PLANNING_ROLES.includes(r));

/** The team Spaces whose brief carries an owner or admin role, by title. */
export function planningSpaces(
  spaces: Readonly<Record<string, SpaceBrief>> | undefined,
): PlanningSpace[] {
  return Object.entries(spaces ?? {})
    .filter(([, b]) => isTeam(b) && plans(b))
    .map(([id, b]) => ({ id, title: b.title || id }))
    .sort((a, b) => a.title.localeCompare(b.title) || a.id.localeCompare(b.id));
}

/** How many team Spaces the user is in without an owner or admin role. */
export function memberOnlySpaces(
  spaces: Readonly<Record<string, SpaceBrief>> | undefined,
): number {
  return Object.values(spaces ?? {}).filter((b) => isTeam(b) && !plans(b))
    .length;
}

interface UserRecordLike {
  readonly title?: string;
  readonly names?: { readonly firstName?: string; readonly fullName?: string };
  readonly spaces?: Readonly<Record<string, SpaceBrief>>;
}

/** The organiser's name for a new Space: display name, else full or first name. */
export function organiserName(
  record: UserRecordLike | null | undefined,
): string | undefined {
  const n =
    record?.title?.trim() ||
    record?.names?.fullName?.trim() ||
    record?.names?.firstName?.trim();
  return n || undefined;
}

interface UserStateLike {
  readonly record?: UserRecordLike | null;
  readonly userRecordStatus?: 'loading' | 'ready' | 'failed';
}

/** The account state of one user-state emission (review finding 2). */
export function accountState(s: UserStateLike): AccountState {
  if (s.userRecordStatus === 'ready' && s.record) return 'ready';
  if (s.userRecordStatus === 'failed') return 'failed';
  if (s.record === null && s.userRecordStatus !== 'loading') return 'failed';
  return 'loading';
}

export const ASKSTAGE_PLANNER = new InjectionToken<Planner>(
  'ASKSTAGE_PLANNER',
  {
    providedIn: 'root',
    factory: () => {
      const auth = inject(SneatAuthStateService);
      const user = inject(SneatUserService);
      const state = user.userState as Observable<UserStateLike>;
      const whenReady = <T>(read: (r: UserRecordLike) => T) =>
        state.pipe(
          map((s) =>
            accountState(s) === 'ready' && s.record
              ? read(s.record)
              : undefined,
          ),
        );
      return {
        signedIn: auth.authStatus.pipe(
          map((s) =>
            s === 'authenticating' ? undefined : s === 'authenticated',
          ),
        ),
        userID: auth.authUser.pipe(map((u) => u?.uid ?? undefined)),
        account: state.pipe(map(accountState)),
        retry: () => user.retryUserRecordInitialization(),
        spaces: whenReady((r) => planningSpaces(r.spaces)),
        memberSpaces: whenReady((r) => memberOnlySpaces(r.spaces)),
        displayName: state.pipe(map((s) => organiserName(s.record))),
      };
    },
  },
);
