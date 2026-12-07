// Local preview of the planning screens (localhost with ?demo-plan only): a
// signed-in planner with two invented Spaces and an in-memory planning API
// that answers like the contract goldens (publish needs a date and a text
// level; cancel takes a published text show; dates are set, changed and
// removed like set_show_date, change_show_date and remove_show_date, with
// two start moves after Publish). Loaded with a dynamic import
// (demo-planning-gate.ts), so a deployed page never downloads it.

import type { Provider } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import {
  QNASTAGE_PLANNER,
  QNASTAGE_SPACE_CREATOR,
  type PlanningSpace,
  type SpaceCreator,
  normalizeAskHandle,
  QNASTAGE_PLANNING_API,
  type AskPageInfo,
  type CreateShowBody,
  type EditShowBody,
  type PlannedShow,
  type PlanningApi,
  type ShowDateBody,
  type ShowRefBody,
  type ShowVisibilityBody,
} from '@sneat/extension-qnastage';
import { BehaviorSubject, of } from 'rxjs';

const notFound = () =>
  new HttpErrorResponse({
    status: 404,
    error: {
      error: { code: 'show_not_found', message: 'No show has this code.' },
    },
  });

const conflict = (code: string) =>
  new HttpErrorResponse({
    status: 409,
    error: { error: { code, message: 'demo refusal' } },
  });

const CODE_ALPHABET = '23456789bcdfghjkmnpqrstvwxz';

const dateOf = (b: ShowDateBody) => ({
  start: new Date(`${b.date}T${b.time}:00${b.utcOffset}`)
    .toISOString()
    .replace('.000Z', 'Z'),
  durationMinutes: b.durationMinutes,
});

export class DemoPlanningApi implements PlanningApi {
  private n = 0;
  private readonly moves = new Map<string, number>();
  readonly shows: PlannedShow[] = [
    {
      id: 'sh_demo0000000000000001',
      spaceID: 'demo-studio',
      state: 'planning',
      code: 'rc8zf4',
      title: 'AMA: home studios',
      description:
        'We talk about home studios: rooms, microphones and light.\nBring your questions.',
      level: { kind: 'text' },
      createdBy: 'demo-planner',
      createdAt: '2026-11-15T10:00:00Z',
      start: new Date(Date.now() + 3 * 86_400_000).toISOString(),
      durationMinutes: 60,
    },
    {
      id: 'sh_demo0000000000000002',
      spaceID: 'demo-studio',
      state: 'planning',
      code: 'k7f2xm',
      title: 'Mixing vocals, live',
      description: '',
      level: { kind: 'text' },
      createdBy: 'demo-planner',
      createdAt: '2026-11-14T10:00:00Z',
    },
  ];

  async createShow(body: CreateShowBody): Promise<PlannedShow> {
    const id = `sh_demo${body.requestID.slice(0, 15)}`;
    const found = this.shows.find((s) => s.id === id);
    if (found) return found;
    this.n++;
    const code = Array.from(
      { length: 6 },
      (_, i) => CODE_ALPHABET[(this.n * 7 + i * 5) % CODE_ALPHABET.length],
    ).join('');
    const show: PlannedShow = {
      id,
      spaceID: body.spaceID,
      state: 'planning',
      code,
      title: body.title,
      description: body.description ?? '',
      level: body.level ?? { kind: 'text' },
      createdBy: 'demo-planner',
      createdAt: new Date().toISOString(),
    };
    this.shows.unshift(show);
    return show;
  }

  async editShow(body: EditShowBody): Promise<PlannedShow> {
    const i = this.shows.findIndex((s) => s.id === body.showID);
    if (i < 0) throw notFound();
    this.shows[i] = {
      ...this.shows[i],
      ...(body.title !== undefined ? { title: body.title } : {}),
      ...(body.description !== undefined
        ? { description: body.description }
        : {}),
      ...(body.level !== undefined ? { level: body.level } : {}),
    };
    return this.shows[i];
  }

  async publishShow(body: ShowRefBody): Promise<PlannedShow> {
    const i = this.shows.findIndex((s) => s.id === body.showID);
    if (i < 0) throw notFound();
    const s = this.shows[i];
    if (s.level.kind !== 'text') throw conflict('video_not_available');
    if (s.state !== 'planning') return s;
    if (!s.start) throw conflict('no_calendar_entry');
    this.shows[i] = {
      ...s,
      state: 'scheduled',
      publishedAt: new Date().toISOString(),
    };
    return this.shows[i];
  }

  async cancelShow(body: ShowRefBody): Promise<PlannedShow> {
    const i = this.shows.findIndex((s) => s.id === body.showID);
    if (i < 0) throw notFound();
    const s = this.shows[i];
    if (s.state === 'cancelled') return s;
    if (s.state !== 'scheduled' || s.level.kind !== 'text')
      throw conflict('invalid_state');
    this.shows[i] = {
      ...s,
      state: 'cancelled',
      start: undefined,
      durationMinutes: undefined,
    };
    return this.shows[i];
  }

  private at(showID: string): number {
    const i = this.shows.findIndex((s) => s.id === showID);
    if (i < 0) throw notFound();
    return i;
  }

  async setShowDate(body: ShowDateBody): Promise<PlannedShow> {
    const i = this.at(body.showID);
    const s = this.shows[i];
    if (s.state !== 'planning') throw conflict('invalid_state');
    if (s.start) throw conflict('already_dated');
    this.shows[i] = { ...s, ...dateOf(body) };
    return this.shows[i];
  }

  async changeShowDate(body: ShowDateBody): Promise<PlannedShow> {
    const i = this.at(body.showID);
    const s = this.shows[i];
    if (s.state !== 'planning' && s.state !== 'scheduled')
      throw conflict('invalid_state');
    if (!s.start) throw conflict('no_calendar_entry');
    const next = dateOf(body);
    if (s.state === 'scheduled' && next.start !== s.start) {
      const n = this.moves.get(s.id) ?? 0;
      if (n >= 2)
        throw new HttpErrorResponse({
          status: 409,
          error: {
            error: {
              code: 'limit_reached',
              message: 'demo refusal',
              limit: 'moves',
            },
          },
        });
      this.moves.set(s.id, n + 1);
    }
    this.shows[i] = { ...s, ...next };
    return this.shows[i];
  }

  async removeShowDate(body: ShowRefBody): Promise<PlannedShow> {
    const i = this.at(body.showID);
    const s = this.shows[i];
    if (s.state !== 'planning') throw conflict('invalid_state');
    this.shows[i] = { ...s, start: undefined, durationMinutes: undefined };
    return this.shows[i];
  }

  async setShowVisibility(body: ShowVisibilityBody): Promise<PlannedShow> {
    const i = this.at(body.showID);
    const s = this.shows[i];
    if (s.state === 'cancelled') throw conflict('invalid_state');
    this.shows[i] = { ...s, visibility: body.visibility };
    return this.shows[i];
  }

  async deleteShow(body: ShowRefBody): Promise<void> {
    const i = this.shows.findIndex((s) => s.id === body.showID);
    if (i >= 0) this.shows.splice(i, 1);
  }

  async endedShows(spaceID: string): Promise<readonly PlannedShow[]> {
    // As the server answers: most recently ended first.
    return this.shows
      .filter((s) => s.spaceID === spaceID && s.state === 'ended')
      .sort((a, b) => (b.endedAt ?? '').localeCompare(a.endedAt ?? ''));
  }

  async planningShows(spaceID: string): Promise<readonly PlannedShow[]> {
    // As planning_shows: never an ended or cancelled show.
    return this.shows.filter(
      (s) =>
        s.spaceID === spaceID && s.state !== 'ended' && s.state !== 'cancelled',
    );
  }

  async showByCode(code: string): Promise<PlannedShow> {
    const show = this.shows.find((s) => s.code === code);
    if (!show) throw notFound();
    return show;
  }

  private readonly askPages = new Map<string, AskPageInfo>();

  async getAskPage(spaceID: string): Promise<AskPageInfo | null> {
    return this.askPages.get(spaceID) ?? null;
  }

  async claimAskPage(spaceID: string, rawHandle: string): Promise<AskPageInfo> {
    const handle = normalizeAskHandle(rawHandle);
    if (handle === 'askstage' || handle === 'qnastage') {
      throw conflict('ask_handle_unavailable');
    }
    const existing = this.askPages.get(spaceID);
    const next: AskPageInfo = {
      handle,
      publishedAt: existing?.publishedAt ?? new Date().toISOString(),
    };
    this.askPages.set(spaceID, next);
    return next;
  }
}

/**
 * `?demo-plan` (or `=many`): a planner with two Spaces. `?demo-plan=none`: a
 * new organiser with no Space, whose first Create makes one (an in-memory
 * create_space). `?demo-plan=member`: an invited member, not an admin.
 */
export function provideDemoPlanning(mode = ''): Provider[] {
  const api = new DemoPlanningApi();
  const many = [
    { id: 'demo-studio', title: 'Demo studio' },
    { id: 'demo-club', title: 'Demo podcast club' },
  ];
  const spaces = new BehaviorSubject<readonly PlanningSpace[] | undefined>(
    mode === 'none' || mode === 'member' ? [] : many,
  );
  if (mode === 'none') api.shows.length = 0;
  const creator: SpaceCreator = {
    createSpace: async (body) => {
      const id = `demo-${body.requestID}`;
      setTimeout(() => spaces.next([{ id, title: body.title }]), 300);
      return id;
    },
  };
  return [
    { provide: QNASTAGE_PLANNING_API, useValue: api },
    { provide: QNASTAGE_SPACE_CREATOR, useValue: creator },
    {
      provide: QNASTAGE_PLANNER,
      useValue: {
        signedIn: of(true),
        userID: of('demo-planner'),
        account: of('ready'),
        retry: () => undefined,
        spaces,
        memberSpaces: of(mode === 'member' ? 1 : 0),
        displayName: of('Demo Organiser'),
      },
    },
  ];
}
