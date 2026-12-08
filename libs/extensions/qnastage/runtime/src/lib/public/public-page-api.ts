// The public, signed-out reads behind askstage.tv's indexable pages (A10, A11):
//   GET /v0/qnastage/channel/{platform}/{handle}   the channel link dispatcher
//   GET /v0/qnastage/public_page/{code}            a show's public header
//   GET /v0/qnastage/public_page/{code}/q/{id}     one aired question
// Lane contract: a10-a11-contract-2026-11-19 (HTTP 1–3). A 404 is
// `{"error":{"code":"not_found"}}`-style; callers tell it apart with
// `isNotFound` (status 404), never by the message.

import { HttpErrorResponse } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

export type ShowVisibility = 'public' | 'unlisted';

/** HTTP 1: a channel handle, and the code of its one live public show. */
export interface ChannelAnswer {
  readonly platform: string;
  readonly channelID: string;
  /** With "@", in the platform's casing: "@TheCreator". */
  readonly handle: string;
  readonly title: string;
  /** Set only when exactly one show of the channel is live and public. */
  readonly liveCode?: string;
  /** Set alongside liveCode when the Space has a published Ask handle and the show has a slug. */
  readonly liveAskHandle?: string;
  readonly liveShowSlug?: string;
}

/** HTTP 2: `show` of public_page/{code} or ask/{handle}/{slug}. */
export interface PublicShow {
  readonly code: string;
  readonly slug?: string;
  readonly askHandle?: string;
  readonly title: string;
  readonly description?: string;
  readonly state: string;
  readonly visibility?: ShowVisibility;
}

export type AskShowStatus = 'found' | 'no_live_show' | 'no_upcoming_show';

export interface AskShowResolution {
  readonly handle: string;
  readonly target: string;
  readonly status: AskShowStatus;
  readonly show?: PublicShow;
}

export interface PublicShowAnswer {
  readonly show: PublicShow;
}

/** The part of the show's recording where the question is answered. */
export interface QuestionClip {
  readonly platform: 'youtube' | string;
  readonly videoID: string;
  /** Seconds into the video. */
  readonly start: number;
  /** Seconds into the video; absent when the answer's end is not known. */
  readonly end?: number;
}

export interface PublicQuestion {
  /** Case-sensitive: `q_` + 18 base62 characters. */
  readonly id: string;
  readonly text: string;
  /** Left out when the question has no number. */
  readonly number?: number;
  /** RFC 3339. */
  readonly presentedAt: string;
  /** Left out when the text has no ASCII letters or digits. */
  readonly slug?: string;
  /** `/show/{code}/q/{id}/{slug}`: the canonical path. */
  readonly path: string;
  readonly clip?: QuestionClip;
}

/** HTTP 3. */
export interface PublicQuestionAnswer {
  readonly show: PublicShow;
  readonly question: PublicQuestion;
}

export interface PublicPageApi {
  channel(platform: string, handle: string): Promise<ChannelAnswer>;
  show(code: string): Promise<PublicShowAnswer>;
  question(code: string, questionID: string): Promise<PublicQuestionAnswer>;
  askShow?(handle: string, target: string): Promise<AskShowResolution>;
  askQuestion?(
    handle: string,
    slug: string,
    questionID: string,
  ): Promise<PublicQuestionAnswer>;
}

export const QNASTAGE_PUBLIC_PAGE_API = new InjectionToken<PublicPageApi>(
  'QNASTAGE_PUBLIC_PAGE_API',
  { providedIn: 'root', factory: () => inject(SneatPublicPageApi) },
);

/** The answer was a 404: nothing public answers to the address. */
export function isNotFound(err: unknown): boolean {
  return err instanceof HttpErrorResponse
    ? err.status === 404
    : (err as { status?: number } | undefined)?.status === 404;
}

/** A handle as the API path takes it: without the leading "@". */
export function bareHandle(handle: string): string {
  return handle.replace(/^@/, '');
}

@Injectable({ providedIn: 'root' })
export class SneatPublicPageApi implements PublicPageApi {
  private readonly api = inject(SneatApiService);

  private get<T>(path: string): Promise<T> {
    return firstValueFrom(this.api.getAsAnonymous<T>(path));
  }

  channel(platform: string, handle: string): Promise<ChannelAnswer> {
    return this.get(
      `qnastage/channel/${encodeURIComponent(platform)}/${encodeURIComponent(bareHandle(handle))}`,
    );
  }

  show(code: string): Promise<PublicShowAnswer> {
    return this.get(`qnastage/public_page/${encodeURIComponent(code)}`);
  }

  question(code: string, questionID: string): Promise<PublicQuestionAnswer> {
    // questionID is case-sensitive: passed exactly as the route captured it.
    return this.get(
      `qnastage/public_page/${encodeURIComponent(code)}/q/${encodeURIComponent(questionID)}`,
    );
  }

  askShow(handle: string, target: string): Promise<AskShowResolution> {
    return this.get(
      `qnastage/ask/${encodeURIComponent(handle)}/${encodeURIComponent(target)}`,
    );
  }

  askQuestion(
    handle: string,
    slug: string,
    questionID: string,
  ): Promise<PublicQuestionAnswer> {
    return this.get(
      `qnastage/ask/${encodeURIComponent(handle)}/${encodeURIComponent(slug)}/q/${encodeURIComponent(questionID)}`,
    );
  }
}
