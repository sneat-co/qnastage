// The staff routes of a show (backend/api4askstage/plans.go): the planning
// routes (slice 5; backstage docs/askstage/SHOW_RECORD_SHEET.md, Sheet 1a,
// R1–R6), the level and Publish (slice 7; SHOW_PUBLISH_SHEET.md, Sheet 1c) and
// the organiser's Cancel before live (slice 8, docs/slice8-plan.md).
//
// Bodies and answers follow the landed contract goldens exactly
// (backend/api4askstage/testdata/contract/create_show.json, edit_show.json,
// edit_show_level.json, delete_show.json, planning_shows.json,
// show_by_code.json, publish_show.json, cancel_show.json). Every route is
// signed in. Anyone who is not an owner or admin of the show's Space gets 404
// `show_not_found`, the same answer as an unknown code.
//
// Not here: the dating routes (set_show_date, change_show_date,
// remove_show_date). Publish needs a date, so a plan without one cannot be
// published from these screens yet.

import { HttpParams } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

/** A show's level (Sheet 1c, P1): `text` is free, `video` is paid. */
export type ShowLevelKind = 'text' | 'video';

/** The level of a plan the organiser has not set: free text (Sheet 1c T-1). */
export const DEFAULT_LEVEL: ShowLevelKind = 'text';

/**
 * A show's stored state. The planning routes answer `planning`; Publish
 * answers `scheduled` (or the state a show already published is in now);
 * Cancel answers `cancelled`.
 */
export type ShowState =
  'planning' | 'scheduled' | 'live' | 'ended' | 'cancelled';

/**
 * `{show}` of the staff routes: `{id, spaceID, state, code, title,
 * description, level, createdBy, createdAt}`, plus `publishedAt` once
 * published and `start`/`durationMinutes` while the show has a date.
 */
export interface PlannedShow {
  readonly id: string;
  readonly spaceID: string;
  readonly state: ShowState;
  readonly code: string;
  readonly title: string;
  /** The agenda, plain text. May be empty. */
  readonly description: string;
  /** Changes freely while planning; fixed at Publish (Sheet 1c, P1). */
  readonly level: { readonly kind: ShowLevelKind };
  readonly createdBy: string;
  /** RFC 3339. */
  readonly createdAt: string;
  /** RFC 3339; once published. */
  readonly publishedAt?: string;
  /** RFC 3339: the start, while the show has a date (Sheet 1b, D2). */
  readonly start?: string;
  readonly durationMinutes?: number;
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
  /** Left out: text (Sheet 1c T-1). */
  readonly level?: { readonly kind: ShowLevelKind };
}

/** POST askstage/edit_show (EditShowBody): a field left out is kept. */
export interface EditShowBody {
  readonly spaceID: string;
  readonly showID: string;
  readonly title?: string;
  readonly description?: string;
  /** While planning only (edit_show_level.json). */
  readonly level?: { readonly kind: ShowLevelKind };
}

/** POST askstage/delete_show, publish_show and cancel_show (ShowRefBody). */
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
  /**
   * A dated text plan → `scheduled`, with no payment (publish_show.json). A
   * show already published answers as it is now. Refusals (409):
   * `no_calendar_entry` (no date), `start_passed`, `video_not_available`,
   * `invalid_state`.
   */
  publishShow(body: ShowRefBody): Promise<PlannedShow>;
  /**
   * A published free text show that has not gone live → `cancelled`
   * (cancel_show.json); a cancelled one answers as it is. Refusals: 409
   * `invalid_state` (a plan, live, ended, or not a free text show).
   */
  cancelShow(body: ShowRefBody): Promise<PlannedShow>;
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

  async publishShow(body: ShowRefBody): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.post<ShowAnswer>('askstage/publish_show', body),
    );
    return a.show;
  }

  async cancelShow(body: ShowRefBody): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.post<ShowAnswer>('askstage/cancel_show', body),
    );
    return a.show;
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
