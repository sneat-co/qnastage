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
  type PageChannel,
  type PlannedShow,
  type PlanningApi,
  type ShowDateBody,
  type ShowRefBody,
  type ShowVisibilityBody,
  type SpaceAskPageState,
  type StudioAskPageState,
  defaultShowSlug,
  normalizeShowSlug,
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
      id: 'sh_demo0000000000000000',
      spaceID: 'demo-studio',
      state: 'live',
      code: 'live7q',
      slug: '2026-12-07',
      title: 'Live Q&A: Building AskStage in public',
      description:
        'Drop your questions about live Q&A workflows, OBS setups, and creator monetization.',
      level: { kind: 'text' },
      channel: { platform: 'youtube', handle: '@AlexGotQuestions' },
      createdBy: 'demo-planner',
      createdAt: '2026-12-07T18:00:00Z',
      liveAt: new Date(Date.now() - 18 * 60_000).toISOString(),
      start: new Date(Date.now() - 18 * 60_000).toISOString(),
      durationMinutes: 60,
    },
    {
      id: 'sh_demo0000000000000001',
      spaceID: 'demo-studio',
      state: 'scheduled',
      code: 'rc8zf4',
      slug: '2026-12-20',
      title: 'AMA: Home studios & lighting setups',
      description:
        'We talk about home studios: rooms, microphones and light.\nBring your questions.',
      level: { kind: 'text' },
      channel: { platform: 'youtube', handle: '@AlexGotQuestions' },
      createdBy: 'demo-planner',
      createdAt: '2026-11-15T10:00:00Z',
      publishedAt: '2026-12-06T12:00:00Z',
      start: new Date(Date.now() + 2 * 86_400_000).toISOString(),
      durationMinutes: 60,
    },
    {
      id: 'sh_demo0000000000000002',
      spaceID: 'demo-studio',
      state: 'planning',
      code: 'k7f2xm',
      slug: '2026-12-27',
      title: 'Mixing vocals & podcast audio live',
      description: '',
      level: { kind: 'text' },
      channel: { platform: 'youtube', handle: '@AlexGotQuestions' },
      createdBy: 'demo-planner',
      createdAt: '2026-11-14T10:00:00Z',
    },
    {
      id: 'sh_demo0000000000000003',
      spaceID: 'demo-gaming',
      state: 'scheduled',
      code: 'tw9p4r',
      slug: '2026-12-11',
      title: 'Friday Night Speedrun & Viewer Q&A',
      description: 'Ask anything while we chase a new PB on Twitch.',
      level: { kind: 'text' },
      channel: { platform: 'twitch', handle: 'alexgaming' },
      createdBy: 'demo-planner',
      createdAt: '2026-12-05T15:00:00Z',
      publishedAt: '2026-12-06T18:00:00Z',
      start: new Date(Date.now() + 4 * 86_400_000).toISOString(),
      durationMinutes: 90,
    },
    {
      id: 'sh_demo0000000000000004',
      spaceID: 'demo-gaming',
      state: 'planning',
      code: 'gm4n8v',
      slug: '2026-12-18',
      title: 'Co-op boss rush community AMA',
      description: 'Picking loadouts and answering viewer questions.',
      level: { kind: 'text' },
      channel: { platform: 'twitch', handle: 'alexgaming' },
      createdBy: 'demo-planner',
      createdAt: '2026-12-04T12:00:00Z',
    },
    {
      id: 'sh_demo0000000000000005',
      spaceID: 'demo-club',
      state: 'planning',
      code: 'pc6w2d',
      slug: 'ep-42',
      title: 'Episode 42 Listener Mailbag',
      description: 'Recording our monthly listener Q&A episode.',
      level: { kind: 'text' },
      channel: { platform: 'podcast', handle: 'Behind the Mic' },
      createdBy: 'demo-planner',
      createdAt: '2026-12-03T09:00:00Z',
    },
    {
      id: 'sh_demo0000000000000006',
      spaceID: 'demo-studio',
      state: 'ended',
      code: 'dn3k9b',
      slug: '2026-11-01',
      title: 'Camera lenses under €500 — Viewer Q&A',
      description: 'Completed live session.',
      level: { kind: 'text' },
      channel: { platform: 'youtube', handle: '@AlexGotQuestions' },
      createdBy: 'demo-planner',
      createdAt: '2026-11-01T10:00:00Z',
      endedAt: new Date(Date.now() - 5 * 86_400_000).toISOString(),
    },
    {
      id: 'sh_demo0000000000000007',
      spaceID: 'demo-club',
      state: 'ended',
      code: 'ep41m8',
      slug: 'ep-41',
      title: 'Episode 41 Listener Mailbag',
      description: 'Completed podcast Q&A.',
      level: { kind: 'text' },
      channel: { platform: 'podcast', handle: 'Behind the Mic' },
      createdBy: 'demo-planner',
      createdAt: '2026-10-20T10:00:00Z',
      endedAt: new Date(Date.now() - 12 * 86_400_000).toISOString(),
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
      slug: body.slug ? normalizeShowSlug(body.slug) : defaultShowSlug(),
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
      ...(body.slug !== undefined
        ? { slug: normalizeShowSlug(body.slug) }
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

  private readonly askPages = new Map<string, AskPageInfo>([
    [
      'demo-studio',
      { handle: 'alex', publishedAt: '2026-11-15T10:00:00Z' },
    ],
    [
      'demo-gaming',
      { handle: 'alexgaming', publishedAt: '2026-11-20T10:00:00Z' },
    ],
    [
      'demo-club',
      { handle: 'behindthemic', publishedAt: '2026-11-22T10:00:00Z' },
    ],
  ]);

  private readonly pageChannels = new Map<string, readonly PageChannel[]>([
    [
      'demo-studio',
      [
        {
          platform: 'youtube',
          handle: '@AlexGotQuestions',
          url: 'https://www.youtube.com/@AlexGotQuestions',
        },
      ],
    ],
    [
      'demo-gaming',
      [
        {
          platform: 'twitch',
          handle: 'alexgaming',
          url: 'https://www.twitch.tv/alexgaming',
        },
        {
          platform: 'youtube',
          handle: '@AlexPlays',
          url: 'https://www.youtube.com/@AlexPlays',
        },
      ],
    ],
    [
      'demo-club',
      [
        { platform: 'podcast', handle: 'Behind the Mic' },
        {
          platform: 'x',
          handle: '@behindthemic',
          url: 'https://x.com/behindthemic',
        },
      ],
    ],
  ]);

  async getAskPage(spaceID: string): Promise<AskPageInfo | null> {
    return this.askPages.get(spaceID) ?? null;
  }

  async getSpaceAskPageState(spaceID: string): Promise<SpaceAskPageState> {
    return {
      askPage: this.askPages.get(spaceID) ?? null,
      channels: this.pageChannels.get(spaceID) ?? [],
    };
  }

  async getStudioAskPage(rawHandle: string): Promise<StudioAskPageState> {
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
    throw notFound();
  }

  async studioShowBySlug(
    rawHandle: string,
    rawSlug: string,
  ): Promise<PlannedShow> {
    const page = await this.getStudioAskPage(rawHandle);
    const slug = normalizeShowSlug(rawSlug);
    const found = this.shows.find(
      (s) => s.spaceID === page.spaceID && s.slug === slug,
    );
    if (!found) throw notFound();
    return { ...found, askHandle: page.askPage?.handle };
  }

  async setSpaceChannels(
    spaceID: string,
    channels: readonly PageChannel[],
  ): Promise<readonly PageChannel[]> {
    const next = [...channels];
    this.pageChannels.set(spaceID, next);
    return next;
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
    { id: 'demo-studio', title: 'Alex Got Questions' },
    { id: 'demo-gaming', title: 'Alex Live Gaming' },
    { id: 'demo-club', title: 'Behind the Mic Podcast' },
  ];
  const spaces = new BehaviorSubject<readonly PlanningSpace[] | undefined>(
    mode === 'none' || mode === 'member' ? [] : many,
  );
  if (mode === 'none') api.shows.length = 0;
  const creator: SpaceCreator = {
    createSpace: async (body) => {
      const id = `demo-${body.requestID}`;
      setTimeout(() => {
        const current = spaces.value ?? [];
        if (!current.some((s) => s.id === id)) {
          spaces.next([...current, { id, title: body.title }]);
        }
      }, 150);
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
