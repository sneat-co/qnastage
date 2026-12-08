// The staff routes of a show (backend/api4qnastage/plans.go): the planning
// routes (slice 5; backstage docs/qnastage/SHOW_RECORD_SHEET.md, Sheet 1a,
// R1–R6), the level and Publish (slice 7; SHOW_PUBLISH_SHEET.md, Sheet 1c) and
// the organiser's Cancel before live (slice 8, docs/slice8-plan.md).
//
// Bodies and answers follow the landed contract goldens exactly
// (backend/api4qnastage/testdata/contract/create_show.json, edit_show.json,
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
import type { ShowVisibility } from '../public/public-page-api';
import {
  QNASTAGE_REFERRAL_CONFIG,
  createShowReferralBody,
  withDiscountReferrals,
} from './referral-client';
import { QnastageDiscountLinks } from './discount-links';

/** A show's level (Sheet 1c, P1): `text` is free, `video` is paid. */
export type ShowLevelKind = 'text' | 'video';

/** A show's level: a demo is a video show with `demo: true` (omitted when false). */
export interface ShowLevel {
  readonly kind: ShowLevelKind;
  readonly demo?: boolean;
}

export type StreamMode = 'rtmp' | 'none';

/** What a live demo has left to use (answer of the show). */
export interface DemoCaps {
  readonly videoQuestionsLeft: number;
  readonly guestsLeft: number;
}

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
  /** Human-friendly URL segment under /ask/{handle}/{slug} (default YYYY-MM-DD). */
  readonly slug?: string;
  /** Claimed Ask handle of the owning page, when known. */
  readonly askHandle?: string;
  readonly title: string;
  /** The agenda, plain text. May be empty. */
  readonly description: string;
  /** Changes freely while planning; fixed at Publish (Sheet 1c, P1). */
  readonly level: ShowLevel;
  /** True for a demo: mirrors `level.demo` (omitted when false). */
  readonly demo?: boolean;
  /** Once live: `none` means nothing is streamed out (video without a stream). */
  readonly streamMode?: StreamMode;
  /** RFC 3339, once live. */
  readonly liveAt?: string;
  /** When an ended show ended (ended_shows only). */
  readonly endedAt?: string;
  /** Minutes the show may run from `liveAt`, once live. */
  readonly grantedMinutes?: number;
  /** A live demo's remaining caps. */
  readonly demoCaps?: DemoCaps;
  /** Once live: the 9:16 feed was asked for; `failed` once it stopped (the main stream stays live). */
  readonly vertical?: boolean;
  readonly verticalStatus?: 'failed';
  /** RFC 3339: when the vertical feed's failure was recorded. */
  readonly verticalFailedAt?: string;
  /** Optional locator from the authorized planning list. */
  readonly channel?: {
    readonly platform: string;
    readonly handle: string;
    /** The platform's channel ID, once the show went live with a linked channel. */
    readonly channelID?: string;
  };
  readonly createdBy: string;
  /** RFC 3339. */
  readonly createdAt: string;
  /** RFC 3339; once published. */
  readonly publishedAt?: string;
  /** RFC 3339: the start, while the show has a date (Sheet 1b, D2). */
  readonly start?: string;
  readonly durationMinutes?: number;
  /**
   * AP-6d `settings.visibility`. A public show can appear in search results
   * and on its channel page; absent reads as unlisted (the default).
   */
  readonly visibility?: ShowVisibility;
}

/** POST qnastage/set_show_visibility: any state but cancelled; owner or admin. */
export interface ShowVisibilityBody extends ShowRefBody {
  readonly visibility: ShowVisibility;
}

/** The expected audience (revision 14 `settings.counters`; Sheet 1c P3: "small" by default). */
export type AudienceSize = 'small' | 'large';

export const COUNTERS_OF: Record<AudienceSize, 10 | 200> = {
  small: 10,
  large: 200,
};

/** Sheet 1c P3's example settings: unlisted, a 120-second caller turn. */
export const DEFAULT_VISIBILITY: ShowVisibility = 'unlisted';
export const DEFAULT_CALLER_SECONDS = 120;

/** POST qnastage/create_show (CreateShowBody). */
export interface CreateShowBody {
  readonly channel?: PlannedShow['channel'];
  readonly spaceID: string;
  /** 16–64 characters; the show ID is derived from it, so a repeat finds the first show. */
  readonly requestID: string;
  readonly title: string;
  readonly description?: string;
  readonly slug?: string;
  readonly settings: {
    readonly visibility?: string;
    readonly callerSeconds: number;
    readonly counters: 10 | 200;
  };
  /** Left out: text (Sheet 1c T-1). */
  readonly level?: ShowLevel;
}

/** POST qnastage/edit_show (EditShowBody): a field left out is kept. */
export interface EditShowBody {
  readonly channel?: PlannedShow['channel'];
  readonly spaceID: string;
  readonly showID: string;
  readonly title?: string;
  readonly description?: string;
  readonly slug?: string;
  /** While planning only (edit_show_level.json). */
  readonly level?: ShowLevel;
}

/** POST qnastage/delete_show, publish_show and cancel_show (ShowRefBody). */
export interface ShowRefBody {
  readonly spaceID: string;
  readonly showID: string;
}

/**
 * POST qnastage/set_show_date and change_show_date (ShowDateBody): the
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

export type PageChannelPlatform =
  | 'youtube'
  | 'twitch'
  | 'kick'
  | 'tiktok'
  | 'x'
  | 'instagram'
  | 'podcast'
  | 'other';

export interface PageChannel {
  readonly platform: PageChannelPlatform;
  readonly handle: string;
  readonly url?: string;
}

export interface PageChannelPlatformMeta {
  readonly id: PageChannelPlatform;
  readonly label: string;
  readonly shortLabel: string;
  readonly placeholder: string;
}

export const PAGE_CHANNEL_PLATFORMS: readonly PageChannelPlatformMeta[] = [
  {
    id: 'youtube',
    label: 'YouTube',
    shortLabel: 'YT',
    placeholder: '@yourchannel or youtube.com/@yourchannel',
  },
  {
    id: 'twitch',
    label: 'Twitch',
    shortLabel: 'Twitch',
    placeholder: 'yourchannel or twitch.tv/yourchannel',
  },
  {
    id: 'kick',
    label: 'Kick',
    shortLabel: 'Kick',
    placeholder: 'yourchannel or kick.com/yourchannel',
  },
  {
    id: 'tiktok',
    label: 'TikTok',
    shortLabel: 'TikTok',
    placeholder: '@yourchannel or tiktok.com/@yourchannel',
  },
  {
    id: 'x',
    label: 'X (Twitter)',
    shortLabel: 'X',
    placeholder: '@yourhandle or x.com/yourhandle',
  },
  {
    id: 'instagram',
    label: 'Instagram',
    shortLabel: 'IG',
    placeholder: '@yourhandle or instagram.com/yourhandle',
  },
  {
    id: 'podcast',
    label: 'Podcast',
    shortLabel: 'Podcast',
    placeholder: 'Show name or podcast URL',
  },
  {
    id: 'other',
    label: 'Other',
    shortLabel: 'Channel',
    placeholder: 'Channel name or URL',
  },
];

export const MAX_PAGE_CHANNELS = 5;

const PLATFORM_META_BY_ID = new Map<string, PageChannelPlatformMeta>(
  PAGE_CHANNEL_PLATFORMS.map((p) => [p.id, p]),
);

export function platformMeta(platform: string): PageChannelPlatformMeta {
  return (
    PLATFORM_META_BY_ID.get(platform.toLowerCase()) ??
    PAGE_CHANNEL_PLATFORMS[PAGE_CHANNEL_PLATFORMS.length - 1]
  );
}

const MAX_PAGE_CHANNEL_HANDLE_BYTES = 80;
const MAX_PAGE_CHANNEL_URL_BYTES = 256;
const URI_SCHEME_PREFIX = /^[a-zA-Z][a-zA-Z0-9+.-]*:/;

function utf8ByteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

/** Canonical external URL for a page channel, if known or derivable (http/https only). */
export function channelExternalUrl(channel: PageChannel): string | undefined {
  if (channel.url) {
    try {
      const parsed = new URL(channel.url.trim());
      if (parsed.protocol === 'https:' || parsed.protocol === 'http:') {
        return parsed.toString();
      }
    } catch {
      return undefined;
    }
    return undefined;
  }
  const bare = channel.handle.replace(/^@/, '').trim();
  if (!bare) return undefined;
  const encoded = encodeURIComponent(bare);
  switch (channel.platform) {
    case 'youtube':
      return bare.startsWith('UC') && bare.length === 24
        ? `https://www.youtube.com/channel/${encoded}`
        : `https://www.youtube.com/@${encoded}`;
    case 'twitch':
      return `https://www.twitch.tv/${encoded}`;
    case 'kick':
      return `https://kick.com/${encoded}`;
    case 'tiktok':
      return `https://www.tiktok.com/@${encoded}`;
    case 'x':
      return `https://x.com/${encoded}`;
    case 'instagram':
      return `https://www.instagram.com/${encoded}`;
    default:
      return undefined;
  }
}

const HOST_TO_PLATFORM: Readonly<Record<string, PageChannelPlatform>> = {
  'youtube.com': 'youtube',
  'www.youtube.com': 'youtube',
  'm.youtube.com': 'youtube',
  'twitch.tv': 'twitch',
  'www.twitch.tv': 'twitch',
  'm.twitch.tv': 'twitch',
  'kick.com': 'kick',
  'www.kick.com': 'kick',
  'tiktok.com': 'tiktok',
  'www.tiktok.com': 'tiktok',
  'x.com': 'x',
  'www.x.com': 'x',
  'twitter.com': 'x',
  'www.twitter.com': 'x',
  'instagram.com': 'instagram',
  'www.instagram.com': 'instagram',
};

/**
 * Parses a pasted channel URL or bare handle into a PageChannel.
 * Detects platform automatically from known hosts; otherwise uses fallbackPlatform.
 */
export function parsePageChannelInput(
  raw: string,
  fallbackPlatform: PageChannelPlatform,
): { readonly channel?: PageChannel; readonly problem?: string } {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { problem: 'Enter a channel handle or link.' };
  }
  const lower = trimmed.toLowerCase();
  const hasHttpScheme =
    lower.startsWith('https://') || lower.startsWith('http://');
  if (!hasHttpScheme && URI_SCHEME_PREFIX.test(trimmed)) {
    return { problem: 'Only http:// and https:// links are supported.' };
  }
  const looksLikeKnownHost = Object.keys(HOST_TO_PLATFORM).some((host) =>
    lower.startsWith(`${host}/`),
  );
  if (hasHttpScheme || looksLikeKnownHost) {
    let parsed: URL;
    try {
      parsed = new URL(hasHttpScheme ? trimmed : `https://${trimmed}`);
    } catch {
      return { problem: 'Enter a valid channel handle or link.' };
    }
    if (
      (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') ||
      !parsed.host
    ) {
      return { problem: 'Only http:// and https:// links are supported.' };
    }
    const urlStr = parsed.toString();
    if (utf8ByteLength(urlStr) > MAX_PAGE_CHANNEL_URL_BYTES) {
      return { problem: 'Channel link must be 256 bytes or fewer.' };
    }
    const host = parsed.hostname.toLowerCase();
    const detected = HOST_TO_PLATFORM[host] ?? fallbackPlatform;
    const parts = parsed.pathname.split('/').filter(Boolean);
    let handle = parts[0] ?? host;
    if (
      detected === 'youtube' &&
      (parts[0] === 'channel' || parts[0] === 'c') &&
      parts[1]
    ) {
      handle = parts[1];
    }
    try {
      handle = decodeURIComponent(handle);
    } catch {
      return { problem: 'Enter a valid channel handle or link.' };
    }
    if (
      (detected === 'youtube' ||
        detected === 'tiktok' ||
        detected === 'x' ||
        detected === 'instagram') &&
      !handle.startsWith('@') &&
      !(detected === 'youtube' && handle.startsWith('UC') && handle.length === 24)
    ) {
      handle = `@${handle}`;
    }
    if (utf8ByteLength(handle) > MAX_PAGE_CHANNEL_HANDLE_BYTES) {
      return { problem: 'Channel handle must be 80 bytes or fewer.' };
    }
    return {
      channel: {
        platform: detected,
        handle,
        url: urlStr,
      },
    };
  }
  let handle = trimmed;
  if (
    (fallbackPlatform === 'youtube' ||
      fallbackPlatform === 'tiktok' ||
      fallbackPlatform === 'x' ||
      fallbackPlatform === 'instagram') &&
    !handle.startsWith('@') &&
    !(
      fallbackPlatform === 'youtube' &&
      handle.startsWith('UC') &&
      handle.length === 24
    )
  ) {
    handle = `@${handle}`;
  }
  if (utf8ByteLength(handle) > MAX_PAGE_CHANNEL_HANDLE_BYTES) {
    return { problem: 'Channel handle must be 80 bytes or fewer.' };
  }
  const channel: PageChannel = { platform: fallbackPlatform, handle };
  const derivedUrl = channelExternalUrl(channel);
  return {
    channel:
      derivedUrl && utf8ByteLength(derivedUrl) <= MAX_PAGE_CHANNEL_URL_BYTES
        ? { ...channel, url: derivedUrl }
        : channel,
  };
}

export interface AskPageInfo {
  readonly handle: string;
  readonly publishedAt: string;
}

export interface SpaceAskPageState {
  readonly askPage: AskPageInfo | null;
  readonly channels: readonly PageChannel[];
}

export interface StudioAskPageState extends SpaceAskPageState {
  readonly spaceID: string;
}

export interface SpaceAskPageAnswer {
  readonly askPage: AskPageInfo | null;
  readonly channels?: readonly PageChannel[];
}

export interface SpaceChannelsAnswer {
  readonly channels: readonly PageChannel[];
}

export const MIN_ASK_HANDLE_BYTES = 2;
export const MAX_ASK_HANDLE_BYTES = 60;

/**
 * Normalizes a raw Ask page handle identically to the server's `slugs.Normalize`:
 * Unicode NFC, lowercased, non-letter/digit runs collapsed to '-', trimmed of '-'.
 */
export function normalizeAskHandle(raw: string): string {
  const collapsed = raw
    .normalize('NFC')
    .toLowerCase()
    .replace(/[^\p{L}\p{Nd}]+/gu, '-');
  let start = 0;
  while (start < collapsed.length && collapsed[start] === '-') start++;
  let end = collapsed.length;
  while (end > start && collapsed[end - 1] === '-') end--;
  return collapsed.slice(start, end);
}

/** Validates a raw Ask page handle and returns `{ handle, problem? }`. */
export function validateAskHandle(raw: string): {
  readonly handle: string;
  readonly problem?: string;
} {
  const handle = normalizeAskHandle(raw);
  const bytes = new TextEncoder().encode(handle).length;
  if (bytes < MIN_ASK_HANDLE_BYTES) {
    return { handle, problem: 'Enter at least 2 letters or numbers.' };
  }
  if (bytes > MAX_ASK_HANDLE_BYTES) {
    return { handle, problem: 'Use 60 bytes or fewer for your handle.' };
  }
  return { handle };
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
  /** Studio's Completed tab: the Space's ended shows, most recently ended first (at most 20). */
  endedShows(spaceID: string): Promise<readonly PlannedShow[]>;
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
  /** Public or unlisted (set_show_visibility); refused for a cancelled show. */
  setShowVisibility(body: ShowVisibilityBody): Promise<PlannedShow>;
  /** Currently claimed permanent Ask page handle for the Space, if any. */
  getAskPage?(spaceID: string): Promise<AskPageInfo | null>;
  /** Ask page handle together with the Space's persisted channels. */
  getSpaceAskPageState?(spaceID: string): Promise<SpaceAskPageState>;
  /** Resolves an Ask handle to its Space for an authenticated owner/admin. */
  getStudioAskPage?(handle: string): Promise<StudioAskPageState>;
  /** Looks up a planning/scheduled/live/cancelled show by (handle, slug) for its owner/admin. */
  studioShowBySlug?(handle: string, slug: string): Promise<PlannedShow>;
  /** Reserves or renames the Space's permanent Ask page handle. */
  claimAskPage?(spaceID: string, handle: string): Promise<AskPageInfo>;
  /** Replaces the channels associated with the Space's AskStage page. */
  setSpaceChannels?(
    spaceID: string,
    channels: readonly PageChannel[],
  ): Promise<readonly PageChannel[]>;
}

export const QNASTAGE_PLANNING_API = new InjectionToken<PlanningApi>(
  'QNASTAGE_PLANNING_API',
  { providedIn: 'root', factory: () => inject(SneatPlanningApi) },
);

@Injectable({ providedIn: 'root' })
export class SneatPlanningApi implements PlanningApi {
  private readonly api = inject(SneatApiService);
  private readonly referrals = inject(QNASTAGE_REFERRAL_CONFIG, {
    optional: true,
  });
  private readonly discounts = inject(QnastageDiscountLinks);

  async createShow(body: CreateShowBody): Promise<PlannedShow> {
    if (this.referrals?.accountRecordingEnabled === true)
      await this.referrals.beforeNewShow?.(body.requestID);
    const a = await firstValueFrom(
      this.api.post<ShowAnswer>(
        'qnastage/create_show',
        withDiscountReferrals(
          createShowReferralBody(body, this.referrals),
          this.discounts.referralObservations(),
          this.referrals,
        ),
      ),
    );
    return a.show;
  }

  async editShow(body: EditShowBody): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.post<ShowAnswer>('qnastage/edit_show', body),
    );
    return a.show;
  }

  async deleteShow(body: ShowRefBody): Promise<void> {
    await firstValueFrom(this.api.post<object>('qnastage/delete_show', body));
  }

  async publishShow(body: ShowRefBody): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.post<ShowAnswer>('qnastage/publish_show', body),
    );
    return a.show;
  }

  async cancelShow(body: ShowRefBody): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.post<ShowAnswer>('qnastage/cancel_show', body),
    );
    return a.show;
  }

  async setShowDate(body: ShowDateBody): Promise<PlannedShow> {
    return this.postShow('qnastage/set_show_date', body);
  }

  async changeShowDate(body: ShowDateBody): Promise<PlannedShow> {
    return this.postShow('qnastage/change_show_date', body);
  }

  async removeShowDate(body: ShowRefBody): Promise<PlannedShow> {
    return this.postShow('qnastage/remove_show_date', body);
  }

  async setShowVisibility(body: ShowVisibilityBody): Promise<PlannedShow> {
    return this.postShow('qnastage/set_show_visibility', body);
  }

  private async postShow(path: string, body: object): Promise<PlannedShow> {
    const a = await firstValueFrom(this.api.post<ShowAnswer>(path, body));
    return a.show;
  }

  async endedShows(spaceID: string): Promise<readonly PlannedShow[]> {
    const a = await firstValueFrom(
      this.api.get<ShowsAnswer>(
        'qnastage/ended_shows',
        new HttpParams({ fromObject: { spaceID } }),
      ),
    );
    return a?.shows ?? [];
  }

  async planningShows(spaceID: string): Promise<readonly PlannedShow[]> {
    const a = await firstValueFrom(
      this.api.get<ShowsAnswer>(
        'qnastage/planning_shows',
        new HttpParams({ fromObject: { spaceID } }),
      ),
    );
    return a.shows ?? [];
  }

  async showByCode(code: string): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.get<ShowAnswer>(
        'qnastage/show_by_code',
        new HttpParams({ fromObject: { code } }),
      ),
    );
    return a.show;
  }

  async getAskPage(spaceID: string): Promise<AskPageInfo | null> {
    const state = await this.getSpaceAskPageState(spaceID);
    return state.askPage;
  }

  async getSpaceAskPageState(spaceID: string): Promise<SpaceAskPageState> {
    const a = await firstValueFrom(
      this.api.get<SpaceAskPageAnswer>(
        'qnastage/space_ask_page',
        new HttpParams({ fromObject: { spaceID } }),
      ),
    );
    return {
      askPage: a?.askPage ?? null,
      channels: a?.channels ?? [],
    };
  }

  async getStudioAskPage(handle: string): Promise<StudioAskPageState> {
    const a = await firstValueFrom(
      this.api.get<StudioAskPageState>(
        'qnastage/studio_ask_page',
        new HttpParams({ fromObject: { handle } }),
      ),
    );
    return {
      spaceID: a.spaceID,
      askPage: a.askPage ?? null,
      channels: a.channels ?? [],
    };
  }

  async studioShowBySlug(handle: string, slug: string): Promise<PlannedShow> {
    const a = await firstValueFrom(
      this.api.get<ShowAnswer>(
        'qnastage/studio_show_by_slug',
        new HttpParams({ fromObject: { handle, slug } }),
      ),
    );
    return a.show;
  }

  async claimAskPage(spaceID: string, handle: string): Promise<AskPageInfo> {
    const a = await firstValueFrom(
      this.api.post<SpaceAskPageAnswer>('qnastage/claim_ask_page', {
        spaceID,
        handle,
      }),
    );
    if (!a?.askPage) {
      throw new Error('Ask page answer missing');
    }
    return a.askPage;
  }

  async setSpaceChannels(
    spaceID: string,
    channels: readonly PageChannel[],
  ): Promise<readonly PageChannel[]> {
    const a = await firstValueFrom(
      this.api.post<SpaceChannelsAnswer>('qnastage/set_space_channels', {
        spaceID,
        channels,
      }),
    );
    return a?.channels ?? [];
  }
}
