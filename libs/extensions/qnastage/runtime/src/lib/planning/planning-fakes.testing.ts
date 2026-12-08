// Fakes for the planning screens' tests: a planning API that answers like the
// contract goldens (create, edit with level, delete, list, show_by_code,
// publish, cancel, set/change/remove date), dialogs, a planner, and refusals shaped like
// HttpErrorResponse (`err.error.error.code`).

import { HttpErrorResponse } from '@angular/common/http';
import type { ComponentFixture } from '@angular/core/testing';
import { BehaviorSubject } from 'rxjs';
import type {
  CreateSpaceBody,
  SpaceCreator,
  TabStore,
} from './organiser-space';
import type { AccountState, PlanningSpace } from './planner';
import {
  normalizeAskHandle,
  type AskPageInfo,
  type CreateShowBody,
  type EditShowBody,
  type PageChannel,
  type PlannedShow,
  type PlanningApi,
  type ShowDateBody,
  type ShowRefBody,
  type ShowVisibilityBody,
  type SpaceAskPageState,
  type StudioAskPageState,
} from './planning-api';
import { defaultShowSlug, normalizeShowSlug } from '../show-urls';
import type { ConfirmOptions, PlanningDialogs } from './planning-dialogs';

/** The show of the goldens (create_show.json). */
export const GOLDEN_SHOW: PlannedShow = {
  id: 'sh_w2rh6vxyqudu7ui7ptux',
  spaceID: 'spacezulu7q',
  state: 'planning',
  code: 'rc8zf4',
  slug: '2026-11-20-2',
  title: 'AMA: home studios',
  description: 'We talk about home studios.',
  level: { kind: 'text' },
  createdBy: 'uid-owner-t1',
  createdAt: '2026-11-20T18:00:01.1Z',
};

/** A plan with a date (show_by_code_dated.json): Publish is possible. */
export const DATED_SHOW: PlannedShow = {
  ...GOLDEN_SHOW,
  start: '2026-11-22T20:30:00Z',
  durationMinutes: 45,
};

/** The same show once published (publish_show.json). */
export const PUBLISHED_SHOW: PlannedShow = {
  ...DATED_SHOW,
  state: 'scheduled',
  publishedAt: '2026-11-20T18:00:07.7Z',
};

export function refusal(
  status: number,
  code: string,
  extra: Record<string, unknown> = {},
): HttpErrorResponse {
  return new HttpErrorResponse({
    status,
    error: { error: { code, message: 'server text, never shown', ...extra } },
  });
}

/** A lost answer: no AskStage body. */
export const NO_ANSWER = new HttpErrorResponse({ status: 0, error: null });

type Step<T> = () => Promise<T>;

export class FakePlanningApi implements PlanningApi {
  readonly creates: CreateShowBody[] = [];
  readonly edits: EditShowBody[] = [];
  readonly deletes: ShowRefBody[] = [];
  readonly listCalls: string[] = [];
  readonly byCodeCalls: string[] = [];
  readonly publishes: ShowRefBody[] = [];
  readonly cancels: ShowRefBody[] = [];
  readonly dateSets: ShowDateBody[] = [];
  readonly dateChanges: ShowDateBody[] = [];
  readonly dateRemoves: ShowRefBody[] = [];
  readonly visibilities: ShowVisibilityBody[] = [];
  /** Start moves since Publish, by show ID (Sheet 1b, D4: at most 2). */
  readonly moves = new Map<string, number>();
  shows: PlannedShow[] = [GOLDEN_SHOW];
  readonly askPageReads: string[] = [];
  readonly studioAskPageReads: string[] = [];
  readonly studioBySlugCalls: { readonly handle: string; readonly slug: string }[] =
    [];
  readonly askPageClaims: { readonly spaceID: string; readonly handle: string }[] = [];
  readonly askPages = new Map<string, AskPageInfo>();
  readonly pageChannels = new Map<string, readonly PageChannel[]>();
  readonly channelUpdates: {
    readonly spaceID: string;
    readonly channels: readonly PageChannel[];
  }[] = [];
  readonly takenAskHandles = new Set<string>(['askstage', 'qnastage']);
  /** Set to make the next call of that kind fail (taken once). */
  failNext: Partial<
    Record<
      | 'create'
      | 'edit'
      | 'delete'
      | 'list'
      | 'ended'
      | 'byCode'
      | 'bySlug'
      | 'publish'
      | 'cancel'
      | 'setDate'
      | 'changeDate'
      | 'removeDate'
      | 'visibility'
      | 'getAskPage'
      | 'getStudioAskPage'
      | 'claimAskPage'
      | 'setSpaceChannels',
      unknown
    >
  > = {};
  /** Holds list answers until released, for loading states. */
  hold?: Promise<void>;

  private async run<T>(
    kind: keyof FakePlanningApi['failNext'],
    step: Step<T>,
  ): Promise<T> {
    if (this.hold) await this.hold;
    if (kind in this.failNext) {
      const err = this.failNext[kind];
      delete this.failNext[kind];
      throw err;
    }
    return step();
  }

  createShow(body: CreateShowBody): Promise<PlannedShow> {
    this.creates.push(body);
    return this.run('create', async () => ({
      ...GOLDEN_SHOW,
      spaceID: body.spaceID,
      title: body.title,
      description: body.description ?? '',
      slug: body.slug ? normalizeShowSlug(body.slug) : GOLDEN_SHOW.slug ?? defaultShowSlug(),
      level: body.level ?? { kind: 'text' },
    }));
  }

  editShow(body: EditShowBody): Promise<PlannedShow> {
    this.edits.push(body);
    return this.run('edit', async () => {
      const s = this.shows.find((x) => x.id === body.showID) ?? GOLDEN_SHOW;
      return {
        ...s,
        ...(body.title !== undefined ? { title: body.title } : {}),
        ...(body.description !== undefined
          ? { description: body.description }
          : {}),
        ...(body.slug !== undefined
          ? { slug: normalizeShowSlug(body.slug) }
          : {}),
        ...(body.level !== undefined ? { level: body.level } : {}),
      };
    });
  }

  private find(id: string): PlannedShow {
    const s = this.shows.find((x) => x.id === id);
    if (!s) throw refusal(404, 'show_not_found');
    return s;
  }

  private store(show: PlannedShow): PlannedShow {
    this.shows = this.shows.map((x) => (x.id === show.id ? show : x));
    return show;
  }

  /** Like publish_show: the level, the state and the date decide. */
  publishShow(body: ShowRefBody): Promise<PlannedShow> {
    this.publishes.push(body);
    return this.run('publish', async () => {
      const s = this.find(body.showID);
      if (s.level.kind !== 'text') throw refusal(409, 'video_not_available');
      if (s.state !== 'planning') return s;
      if (!s.start) throw refusal(409, 'no_calendar_entry');
      return this.store({
        ...s,
        state: 'scheduled',
        publishedAt: '2026-11-20T18:00:07.7Z',
      });
    });
  }

  /** Like cancel_show: a scheduled free text show only. */
  cancelShow(body: ShowRefBody): Promise<PlannedShow> {
    this.cancels.push(body);
    return this.run('cancel', async () => {
      const s = this.find(body.showID);
      if (s.level.kind !== 'text') throw refusal(409, 'invalid_state');
      if (s.state === 'cancelled') return s;
      if (s.state !== 'scheduled') throw refusal(409, 'invalid_state');
      // A cancelled show has no date (cancel_show.json).
      return this.store({
        ...s,
        state: 'cancelled',
        start: undefined,
        durationMinutes: undefined,
      });
    });
  }

  /** Like set_show_date: a plan without a date. */
  setShowDate(body: ShowDateBody): Promise<PlannedShow> {
    this.dateSets.push(body);
    return this.run('setDate', async () => {
      const s = this.find(body.showID);
      if (s.state !== 'planning') throw refusal(409, 'invalid_state');
      if (s.start) throw refusal(409, 'already_dated');
      return this.store({ ...s, ...dateOf(body) });
    });
  }

  /** Like change_show_date: a dated plan, or a published show (two moves). */
  changeShowDate(body: ShowDateBody): Promise<PlannedShow> {
    this.dateChanges.push(body);
    return this.run('changeDate', async () => {
      const s = this.find(body.showID);
      if (s.state !== 'planning' && s.state !== 'scheduled')
        throw refusal(409, 'invalid_state');
      if (!s.start) throw refusal(409, 'no_calendar_entry');
      const next = dateOf(body);
      if (s.state === 'scheduled' && next.start !== s.start) {
        const n = this.moves.get(s.id) ?? 0;
        if (n >= 2) throw refusal(409, 'limit_reached', { limit: 'moves' });
        this.moves.set(s.id, n + 1);
      }
      return this.store({ ...s, ...next });
    });
  }

  /** Like remove_show_date: a plan; success also without a date. */
  removeShowDate(body: ShowRefBody): Promise<PlannedShow> {
    this.dateRemoves.push(body);
    return this.run('removeDate', async () => {
      const s = this.find(body.showID);
      if (s.state !== 'planning') throw refusal(409, 'invalid_state');
      return this.store({ ...s, start: undefined, durationMinutes: undefined });
    });
  }

  /** Like set_show_visibility: any state but cancelled. */
  setShowVisibility(body: ShowVisibilityBody): Promise<PlannedShow> {
    this.visibilities.push(body);
    return this.run('visibility', async () => {
      const s = this.find(body.showID);
      if (s.state === 'cancelled') throw refusal(409, 'invalid_state');
      return this.store({ ...s, visibility: body.visibility });
    });
  }

  deleteShow(body: ShowRefBody): Promise<void> {
    this.deletes.push(body);
    return this.run('delete', async () => undefined);
  }

  planningShows(spaceID: string): Promise<readonly PlannedShow[]> {
    this.listCalls.push(spaceID);
    return this.run('list', async () =>
      this.shows.filter((s) => s.spaceID === spaceID),
    );
  }

  readonly endedCalls: string[] = [];
  endedShows(spaceID: string): Promise<readonly PlannedShow[]> {
    this.endedCalls.push(spaceID);
    return this.run('ended', async () =>
      this.shows.filter((s) => s.spaceID === spaceID && s.state === 'ended'),
    );
  }

  showByCode(code: string): Promise<PlannedShow> {
    this.byCodeCalls.push(code);
    return this.run('byCode', async () => {
      const s = this.shows.find((x) => x.code === code);
      if (!s) throw refusal(404, 'show_not_found');
      return s;
    });
  }

  getAskPage(spaceID: string): Promise<AskPageInfo | null> {
    this.askPageReads.push(spaceID);
    return this.run('getAskPage', async () => this.askPages.get(spaceID) ?? null);
  }

  getSpaceAskPageState(spaceID: string): Promise<SpaceAskPageState> {
    this.askPageReads.push(spaceID);
    return this.run('getAskPage', async () => ({
      askPage: this.askPages.get(spaceID) ?? null,
      channels: this.pageChannels.get(spaceID) ?? [],
    }));
  }

  getStudioAskPage(rawHandle: string): Promise<StudioAskPageState> {
    this.studioAskPageReads.push(rawHandle);
    return this.run('getStudioAskPage', async () => {
      const handle = normalizeAskHandle(rawHandle);
      for (const [spaceID, askPage] of this.askPages.entries()) {
        if (askPage.handle === handle) {
          return {
            spaceID,
            askPage,
            channels: this.pageChannels.get(spaceID) ?? [],
          };
        }
      }
      throw refusal(404, 'ask_page_not_found');
    });
  }

  studioShowBySlug(rawHandle: string, rawSlug: string): Promise<PlannedShow> {
    this.studioBySlugCalls.push({ handle: rawHandle, slug: rawSlug });
    return this.run('bySlug', async () => {
      const handle = normalizeAskHandle(rawHandle);
      let spaceID: string | undefined;
      for (const [sid, info] of this.askPages.entries()) {
        if (info.handle === handle) {
          spaceID = sid;
          break;
        }
      }
      if (!spaceID) throw refusal(404, 'show_not_found');
      const slug = normalizeShowSlug(rawSlug);
      const found = this.shows.find(
        (s) => s.spaceID === spaceID && s.slug === slug,
      );
      if (!found) throw refusal(404, 'show_not_found');
      return { ...found, askHandle: handle };
    });
  }

  setSpaceChannels(
    spaceID: string,
    channels: readonly PageChannel[],
  ): Promise<readonly PageChannel[]> {
    this.channelUpdates.push({ spaceID, channels });
    return this.run('setSpaceChannels', async () => {
      const next = [...channels];
      this.pageChannels.set(spaceID, next);
      return next;
    });
  }

  claimAskPage(spaceID: string, handle: string): Promise<AskPageInfo> {
    this.askPageClaims.push({ spaceID, handle });
    return this.run('claimAskPage', async () => {
      const normalized = normalizeAskHandle(handle);
      const bytes = new TextEncoder().encode(normalized).length;
      if (bytes < 2 || bytes > 60) {
        throw refusal(400, 'bad_request');
      }
      const existing = this.askPages.get(spaceID);
      if (existing?.handle === normalized) return existing;
      if (this.takenAskHandles.has(normalized)) {
        throw refusal(409, 'ask_handle_unavailable');
      }
      const owner = [...this.askPages.entries()].find(
        ([sid, info]) => sid !== spaceID && info.handle === normalized,
      );
      if (owner) throw refusal(409, 'ask_handle_unavailable');
      if (existing) this.takenAskHandles.add(existing.handle);
      const next: AskPageInfo = {
        handle: normalized,
        publishedAt: existing?.publishedAt ?? '2026-12-07T00:00:00Z',
      };
      this.askPages.set(spaceID, next);
      return next;
    });
  }
}

/** The `start` and `durationMinutes` a dating answer has (set_show_date.json). */
export function dateOf(body: ShowDateBody): {
  start: string;
  durationMinutes: number;
} {
  const t = new Date(`${body.date}T${body.time}:00${body.utcOffset}`);
  return {
    start: t.toISOString().replace('.000Z', 'Z'),
    durationMinutes: body.durationMinutes,
  };
}

/** The dialogs: every confirm answers `answer`, and is recorded. */
export class FakeDialogs implements PlanningDialogs {
  readonly confirms: ConfirmOptions[] = [];
  readonly shared: string[] = [];
  answer = true;

  async confirm(o: ConfirmOptions): Promise<boolean> {
    this.confirms.push(o);
    return this.answer;
  }

  async shareLink(code: string): Promise<void> {
    this.shared.push(code);
  }
}

/** `'pending'`: sign-in or the user record not decided yet. */
export function fakePlanner(
  spaces: readonly PlanningSpace[] | 'pending' = [
    { id: 'spacezulu7q', title: 'Zulu studio' },
  ],
  signedIn: boolean | 'pending' = true,
  memberSpaces = 0,
  /** `null`: the user record has no name. */
  displayName: string | null = 'Ada Organiser',
  uid = 'uid-a',
) {
  const retries: number[] = [];
  return {
    retries,
    retry: () => retries.push(1),
    userID: new BehaviorSubject<string | undefined>(uid),
    account: new BehaviorSubject<AccountState>(
      spaces === 'pending' ? 'loading' : 'ready',
    ),
    signedIn: new BehaviorSubject<boolean | undefined>(
      signedIn === 'pending' ? undefined : signedIn,
    ),
    spaces: new BehaviorSubject<readonly PlanningSpace[] | undefined>(
      spaces === 'pending' ? undefined : spaces,
    ),
    memberSpaces: new BehaviorSubject<number | undefined>(
      spaces === 'pending' ? undefined : memberSpaces,
    ),
    displayName: new BehaviorSubject<string | undefined>(
      displayName ?? undefined,
    ),
  };
}

/** A sessionStorage / localStorage stand-in. */
export function memoryStore(init: Record<string, string> = {}): TabStore & {
  readonly data: Record<string, string>;
} {
  const data = { ...init };
  return {
    data,
    get: (k) => data[k],
    set: (k, v) => {
      data[k] = v;
    },
    remove: (k) => {
      delete data[k];
    },
  };
}

/** spaceus' 400 for a request ID replayed with another title (httpserver.HandleError body). */
export function replayWithOtherTitle(requestID: string): HttpErrorResponse {
  return new HttpErrorResponse({
    status: 400,
    error: {
      error: {
        from: 'ReturnJSON',
        message: `bad request: requestID "${requestID}" was already used for a different space creation request`,
        type: '*errors.errorString',
      },
    },
  });
}

/**
 * spaces/create_space as the server answers it (spaceus create_space.go): the
 * Space ID is derived from the user and the request ID, a replay with the
 * same title returns the same Space, a replay with another title is a 400.
 * The user record (the planners) lists a new Space with the creator's roles
 * ["member","creator","owner","contributor"]; `roles` overrides them for a test.
 */
export class FakeSpaceServer implements SpaceCreator {
  readonly calls: CreateSpaceBody[] = [];
  readonly spaces = new Map<string, { id: string; title: string }>();
  readonly planners: ReturnType<typeof fakePlanner>[] = [];
  roles: readonly string[] = ['member', 'creator', 'owner', 'contributor'];
  /** Holds every answer until released (for concurrency tests). */
  gate?: Promise<void>;
  failNext?: unknown;

  async createSpace(body: CreateSpaceBody): Promise<string> {
    this.calls.push(body);
    if (this.gate) await this.gate;
    if (this.failNext) {
      const err = this.failNext;
      this.failNext = undefined;
      throw err;
    }
    const id = `grp_${body.requestID}`;
    const found = this.spaces.get(id);
    if (found) {
      if (found.title !== body.title)
        throw replayWithOtherTitle(body.requestID);
      return id;
    }
    this.spaces.set(id, { id, title: body.title });
    if (this.roles.some((r) => r === 'owner' || r === 'admin'))
      for (const p of this.planners) p.spaces.next([{ id, title: body.title }]);
    else for (const p of this.planners) p.memberSpaces.next(1);
    return id;
  }
}

/** Lets promises and signals settle, then renders. */
export async function settle<T>(fixture: ComponentFixture<T>): Promise<string> {
  for (let i = 0; i < 4; i++) {
    fixture.detectChanges();
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r, 0));
  }
  fixture.detectChanges();
  return (fixture.nativeElement as HTMLElement).textContent ?? '';
}

export function el<T>(fixture: ComponentFixture<T>, test: string): HTMLElement {
  const e = (fixture.nativeElement as HTMLElement).querySelector(
    `[data-test="${test}"]`,
  );
  if (!e) throw new Error(`no [data-test="${test}"]`);
  return e as HTMLElement;
}

export function has<T>(fixture: ComponentFixture<T>, test: string): boolean {
  return !!(fixture.nativeElement as HTMLElement).querySelector(
    `[data-test="${test}"]`,
  );
}

/** Types into an ion-input / ion-textarea the way Ionic reports it. */
export function typeInto<T>(
  fixture: ComponentFixture<T>,
  test: string,
  value: string,
): void {
  el(fixture, test).dispatchEvent(
    new CustomEvent('ionInput', { detail: { value } }),
  );
}

/** Picks a segment value the way Ionic reports it. */
export function choose<T>(
  fixture: ComponentFixture<T>,
  test: string,
  value: string,
): void {
  // As Ionic does: the control takes the value first, then tells.
  const control = el(fixture, test) as HTMLElement & { value?: unknown };
  control.value = value;
  control.dispatchEvent(new CustomEvent('ionChange', { detail: { value } }));
}

/** The first element matching `selector`, or a failed test. */
export function find<T>(
  fixture: ComponentFixture<T>,
  selector: string,
): HTMLElement {
  const e = (fixture.nativeElement as HTMLElement).querySelector(selector);
  if (!e) throw new Error(`no ${selector}`);
  return e as HTMLElement;
}

/** A demo-slots API that has not got an answer: the demo option stays unpriced. */
export const NO_DEMO_SLOTS_API = {
  demoSlots: () => Promise.reject(new Error('demo slots unavailable')),
};
