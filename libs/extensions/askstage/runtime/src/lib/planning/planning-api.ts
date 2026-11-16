// The staff routes of a show (backend/api4askstage/plans.go): the planning
// routes (slice 5; backstage docs/askstage/SHOW_RECORD_SHEET.md, Sheet 1a,
// R1–R6), the level and Publish (slice 7; SHOW_PUBLISH_SHEET.md, Sheet 1c) and
// the organiser's Cancel before live (slice 8, docs/slice8-plan.md) and Go
// live (slice 10; SHOW_GO_LIVE_SHEET.md, Sheet 1d, A: start_show.json,
// start_show_repeat.json, error_start_*.json).
//
// Bodies and answers follow the landed contract goldens exactly
// (backend/api4askstage/testdata/contract/create_show.json, edit_show.json,
// edit_show_level.json, delete_show.json, planning_shows.json,
// show_by_code.json, publish_show.json, cancel_show.json) and the dating
// routes (slice 6; SHOW_DATING_SHEET.md, Sheet 1b: set_show_date.json,
// change_show_date.json, remove_show_date.json). Every route is signed in.
// Anyone who is not an owner or admin of the show's Space gets 404
// `show_not_found`, the same answer as an unknown code.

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

/** POST askstage/delete_show, publish_show, cancel_show and start_show (ShowRefBody). */
export interface ShowRefBody {
  readonly spaceID: string;
  readonly showID: string;
}

/**
 * POST askstage/set_show_date and change_show_date (ShowDateBody): the
 * calendar entry's one slot, by Calendarius's names (Sheet 1b, D1).
 */
export interface ShowDateBody extends ShowRefBody {
  /** YYYY-MM-DD, the start's local date. */
  readonly date: string;
  /** HH:MM, the start's local time. */
  readonly time: string;
  /** IANA, e.g. Europe/London. */
  readonly timeZone: string;
  /** ±HH:MM, the zone's offset at that wall time. */
  readonly utcOffset: string;
  /** 1 minute to a week. */
  readonly durationMinutes: number;
}

export interface ShowAnswer {
  readonly show: PlannedShow;
}

export interface ShowsAnswer {
  readonly shows: readonly PlannedShow[];
}

/**
 * A Space's limit of shows: plans, published and live shows together (owner,
 * Sheet 1a Q1; live shows count too since Go live, Sheet 1d C-3).
 */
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
  /**
   * Go live: a published free text show → `live` (start_show.json), from 30
   * minutes before its start until a day after it; a live show answers as it
   * is (start_show_repeat.json). Refusals: 409 `invalid_state` (too early,
   * too late, not published, cancelled, not a free text show),
   * `no_calendar_entry`; 503 `unavailable`; 404 `show_not_found`.
   */
  startShow(body: ShowRefBody): Promise<PlannedShow>;
  /**
   * A plan gets its date (set_show_date.json). Refusals: 409 `already_dated`
   * (it has one), `invalid_state` (no longer a plan); 400 `bad_request` (a
   * start not in the future, a bad slot); 503 `unavailable`.
   */
  setShowDate(body: ShowDateBody): Promise<PlannedShow>;
  /**
   * A dated plan, or a published show that has not started, gets a new date,
   * time or length (change_show_date.json). Refusals: 409 `no_calendar_entry`
   * (no date to change), `limit_reached` with limit `moves` (the start moved
   * twice since Publish), `invalid_state` (live, ended or cancelled); 400
   * `bad_request`; 503 `unavailable`.
   */
  changeShowDate(body: ShowDateBody): Promise<PlannedShow>;
  /**
   * A plan loses its date (remove_show_date.json); success also when it had
   * none. Refusals: 409 `invalid_state` (no longer a plan); 503 `unavailable`.
   */
  removeShowDate(body: ShowRefBody): Promise<PlannedShow>;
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

  async startShow(body: ShowRefBody): Promise<PlannedShow> {
    return this.postShow('askstage/start_show', body);
  }

  async setShowDate(body: ShowDateBody): Promise<PlannedShow> {
    return this.postShow('askstage/set_show_date', body);
  }

  async changeShowDate(body: ShowDateBody): Promise<PlannedShow> {
    return this.postShow('askstage/change_show_date', body);
  }

  async removeShowDate(body: ShowRefBody): Promise<PlannedShow> {
    return this.postShow('askstage/remove_show_date', body);
  }

  private async postShow(path: string, body: object): Promise<PlannedShow> {
    const a = await firstValueFrom(this.api.post<ShowAnswer>(path, body));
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
