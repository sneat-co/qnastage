// Who is planning: signed in or not, and the Spaces they may plan in.
//
// Only a Space's owner or admin may plan its shows (Sheet 1a, R5). The roles
// come from the user record's Space briefs; they only choose which Spaces the
// screens offer. The server checks the roles again on every call.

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
  /** `undefined` while the user record loads. */
  readonly spaces: Observable<readonly PlanningSpace[] | undefined>;
}

/** The roles that may plan (backend facade4askstage SpaceRoleOwner, SpaceRoleAdmin). */
export const PLANNING_ROLES: readonly string[] = ['owner', 'admin'];

interface SpaceBrief {
  readonly title?: string;
  readonly roles?: readonly string[];
}

/** The Spaces whose brief carries an owner or admin role, by title. */
export function planningSpaces(
  spaces: Readonly<Record<string, SpaceBrief>> | undefined,
): PlanningSpace[] {
  return Object.entries(spaces ?? {})
    .filter(([, b]) => b?.roles?.some((r) => PLANNING_ROLES.includes(r)))
    .map(([id, b]) => ({ id, title: b.title || id }))
    .sort((a, b) => a.title.localeCompare(b.title) || a.id.localeCompare(b.id));
}

export const ASKSTAGE_PLANNER = new InjectionToken<Planner>(
  'ASKSTAGE_PLANNER',
  {
    providedIn: 'root',
    factory: () => {
      const auth = inject(SneatAuthStateService);
      const user = inject(SneatUserService);
      return {
        signedIn: auth.authStatus.pipe(
          map((s) =>
            s === 'authenticating' ? undefined : s === 'authenticated',
          ),
        ),
        spaces: user.userState.pipe(
          map((s) =>
            s.record
              ? planningSpaces(s.record.spaces)
              : s.record === null || s.userRecordStatus === 'failed'
                ? []
                : undefined,
          ),
        ),
      };
    },
  },
);
