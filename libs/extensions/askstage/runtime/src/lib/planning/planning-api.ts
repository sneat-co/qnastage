// The planning routes of a show (backend slice 5, on main since 855bd164;
// backstage docs/askstage/SHOW_RECORD_SHEET.md, Sheet 1a, R1–R6).
//
// Bodies and answers follow the landed contract goldens exactly
// (backend/api4askstage/testdata/contract/create_show.json, edit_show.json,
// delete_show.json, planning_shows.json, show_by_code.json; backend
// api4askstage/plans.go). Every route is signed in. Anyone who is not an
// owner or admin of the show's Space gets 404 `show_not_found`, the same
// answer as an unknown code.
//
// Not here: the level and Publish (Sheet 1c P1–P2). Their routes are not
// built yet; see plan-publishing.ts.

import { HttpParams } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

/** `{show}` of the planning routes: `{id, spaceID, state, code, title, description, createdBy, createdAt}`. */
export interface PlannedShow {
  readonly id: string;
  readonly spaceID: string;
  /** `planning` for every show these routes answer. */
  readonly state: string;
  readonly code: string;
  readonly title: string;
  /** The agenda, plain text. May be empty. */
  readonly description: string;
  readonly createdBy: string;
  /** RFC 3339. */
  readonly createdAt: string;
}

/** The expected audience (revision 14 `settings.counters`; Sheet 1c P3: "small" by default). */
export type AudienceSize = 'small' | 'large';

export const COUNTERS_OF: Record<AudienceSize, 10 | 200> = {
  small: 10,
  large: 200,
};

/** Sheet 1c P3's example settings: unlisted, a 120-second caller turn. */
export const DEFAULT_VISIBILITY = 'unlisted';
export const DEFAULT_CALLER_SECONDS = 120;

/** POST askstage/create_show (CreateShowBody). */
export interface CreateShowBody {
  readonly spaceID: string;
  /** 16–64 characters; the show ID is derived from it, so a repeat finds the first show. */
  readonly requestID: string;
  readonly title: string;
  readonly description?: string;
  readonly settings: {
    readonly visibility?: string;
    readonly callerSeconds: number;
    readonly counters: 10 | 200;
  };
}

/** POST askstage/edit_show (EditShowBody): a field left out is kept. */
export interface EditShowBody {
  readonly spaceID: string;
  readonly showID: string;
  readonly title?: string;
  readonly description?: string;
}

/** POST askstage/delete_show (ShowRefBody). */
export interface ShowRefBody {
  readonly spaceID: string;
  readonly showID: string;
}

export interface ShowAnswer {
  readonly show: PlannedShow;
}

export interface ShowsAnswer {
  readonly shows: readonly PlannedShow[];
}

/** A Space's limit of shows not yet started: plans and published shows together (owner, Sheet 1a Q1). */
export const NOT_STARTED_LIMIT = 20;

export interface PlanningApi {
  /** 201 a new plan; 200 the show an earlier send of the same request ID made. */
  createShow(body: CreateShowBody): Promise<PlannedShow>;
  editShow(body: EditShowBody): Promise<PlannedShow>;
  /** Success also when the plan is already gone. */
  deleteShow(body: ShowRefBody): Promise<void>;
  /** The Space's plans, newest first. */
  planningShows(spaceID: string): Promise<readonly PlannedShow[]>;
  /** The planned page's data; 404 `show_not_found` to everyone but the Space's owner and admins. */
  showByCode(code: string): Promise<PlannedShow>;
}

export const ASKSTAGE_PLANNING_API = new InjectionToken<PlanningApi>(
  'ASKSTAGE_PLANNING_API',
  { providedIn: 'root', factory: () => inject(SneatPlanningApi) },
);

@Injectable({ providedIn: 'root' })
export class SneatPlanningApi implements PlanningApi {
  private readonly api = inject(SneatApiService);

  async createShow(body: CreateShowBody): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.post<ShowAnswer>('askstage/create_show', body),
    );
    return a.show;
  }

  async editShow(body: EditShowBody): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.post<ShowAnswer>('askstage/edit_show', body),
    );
    return a.show;
  }

  async deleteShow(body: ShowRefBody): Promise<void> {
    await firstValueFrom(this.api.post<object>('askstage/delete_show', body));
  }

  async planningShows(spaceID: string): Promise<readonly PlannedShow[]> {
    const a = await firstValueFrom(
      this.api.get<ShowsAnswer>(
        'askstage/planning_shows',
        new HttpParams({ fromObject: { spaceID } }),
      ),
    );
    return a.shows ?? [];
  }

  async showByCode(code: string): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.get<ShowAnswer>(
        'askstage/show_by_code',
        new HttpParams({ fromObject: { code } }),
      ),
    );
    return a.show;
  }
}
