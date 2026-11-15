// Who is planning: signed in or not, the Spaces they may plan in, and the
// Spaces they only belong to.
//
// Only a Space's owner or admin may plan its shows (Sheet 1a, R5). The roles
// come from the user record's Space briefs; they only choose which Spaces the
// screens offer. The server checks the roles again on every call.
//
// AskStage never says "Space" (owner, 2026-11-15 13:49Z): an organiser with
// none gets one made on their first "Plan a show" (organiser-space.ts).

import { inject, InjectionToken } from '@angular/core';
import { SneatAuthStateService, SneatUserService } from '@sneat/auth-core';
import { map, type Observable } from 'rxjs';

export interface PlanningSpace {
  readonly id: string;
  readonly title: string;
}

export interface Planner {
  /** `undefined` while sign-in is still being decided. */
  readonly signedIn: Observable<boolean | undefined>;
  /** Spaces where the user is an owner or admin. `undefined` while the user record loads. */
  readonly spaces: Observable<readonly PlanningSpace[] | undefined>;
  /**
   * How many Spaces the user belongs to WITHOUT an owner or admin role, e.g.
   * a team they were invited to. `undefined` while the user record loads.
   */
  readonly memberSpaces: Observable<number | undefined>;
  /** The name a new organiser Space is given (never shown in AskStage). */
  readonly displayName: Observable<string | undefined>;
}

/** The roles that may plan (backend facade4askstage SpaceRoleOwner, SpaceRoleAdmin). */
export const PLANNING_ROLES: readonly string[] = ['owner', 'admin'];

interface SpaceBrief {
  readonly title?: string;
  readonly roles?: readonly string[];
}

const plans = (b: SpaceBrief | undefined) =>
  !!b?.roles?.some((r) => PLANNING_ROLES.includes(r));

/** The Spaces whose brief carries an owner or admin role, by title. */
export function planningSpaces(
  spaces: Readonly<Record<string, SpaceBrief>> | undefined,
): PlanningSpace[] {
  return Object.entries(spaces ?? {})
    .filter(([, b]) => plans(b))
    .map(([id, b]) => ({ id, title: b.title || id }))
    .sort((a, b) => a.title.localeCompare(b.title) || a.id.localeCompare(b.id));
}

/** How many Spaces the user is in without an owner or admin role. */
export function memberOnlySpaces(
  spaces: Readonly<Record<string, SpaceBrief>> | undefined,
): number {
  return Object.values(spaces ?? {}).filter((b) => !plans(b)).length;
}

interface UserRecordLike {
  readonly title?: string;
  readonly names?: { readonly firstName?: string; readonly fullName?: string };
  readonly spaces?: Readonly<Record<string, SpaceBrief>>;
}

/** The organiser's name for a new Space: display name, else first name. */
export function organiserName(
  record: UserRecordLike | null | undefined,
): string | undefined {
  const n =
    record?.title?.trim() ||
    record?.names?.fullName?.trim() ||
    record?.names?.firstName?.trim();
  return n || undefined;
}

export const ASKSTAGE_PLANNER = new InjectionToken<Planner>(
  'ASKSTAGE_PLANNER',
  {
    providedIn: 'root',
    factory: () => {
      const auth = inject(SneatAuthStateService);
      const user = inject(SneatUserService);
      const settled = <T>(
        read: (r: UserRecordLike | undefined) => T,
        none: T,
      ) =>
        user.userState.pipe(
          map((s) =>
            s.record
              ? read(s.record as UserRecordLike)
              : s.record === null || s.userRecordStatus === 'failed'
                ? none
                : undefined,
          ),
        );
      return {
        signedIn: auth.authStatus.pipe(
          map((s) =>
            s === 'authenticating' ? undefined : s === 'authenticated',
          ),
        ),
        spaces: settled((r) => planningSpaces(r?.spaces), []),
        memberSpaces: settled((r) => memberOnlySpaces(r?.spaces), 0),
        displayName: user.userState.pipe(
          map((s) => organiserName(s.record as UserRecordLike | undefined)),
        ),
      };
    },
  },
);
