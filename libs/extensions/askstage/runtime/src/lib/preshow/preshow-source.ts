// The pre-show page's backend needs, ALL STUBBED in this one file until the
// VM's HTTP slice and the storage addendum define them (owner, 2026-11-15
// 06:07Z, 06:09Z, 06:10Z, 06:15Z, 06:18Z, 06:47Z). Change names or shapes
// here in one edit.
//
// 1. Extra fields on the public `live` answer, under `preShow` (field names
//    follow once the storage addendum is approved):
//      description        the agenda, plain text (the calendar entry's description)
//      people             host and speakers: name, role, optional picture URL
//      subscribers        the subscriber count (the page shows it publicly only at ≥ 10)
//      hideSubscriberCount the host's per-show switch (shown by default)
//      anonymousQuestions  the per-show switch; absent = sign-in required
//      preview            true when a planning show is answered to its staff
// 2. Signed-in subscription calls (one reminder email before the show, via
//    the shared notification system):
//      GET  askstage/subscription?code=      → { subscribed }
//      POST askstage/subscribe   { code, requestID } → { subscribed: true }
//      POST askstage/unsubscribe { code, requestID } → { subscribed: false }
//    Refusals: 401 not signed in · 404 unknown code · 409 not scheduled
//    (planning, live, ended, cancelled).
// 3. Anonymous submit: when `anonymousQuestions` is true, the existing
//    POST askstage/submit_question must accept a caller without sign-in
//    (same body, same request-ID dedup). Limits are the owner's open item.
// The calendar file (.ics) needs no call: the page builds it from the
// public title, start and description, so it works without sign-in.

import { HttpParams } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import type { LiveAnswer } from '../board/board-answers';
import { TabDraftStore } from './preshow';

export interface ShowPerson {
  readonly name: string;
  readonly role: 'host' | 'speaker';
  readonly pictureURL?: string;
}

export interface PreShowFields {
  readonly description?: string;
  readonly people?: readonly ShowPerson[];
  readonly subscribers?: number;
  readonly hideSubscriberCount?: boolean;
  readonly anonymousQuestions?: boolean;
  readonly preview?: boolean;
}

/** The pre-show fields of a `live` answer, with the owner's defaults. */
export function preShowOf(live: LiveAnswer | undefined): Required<
  Omit<PreShowFields, 'subscribers'>
> & {
  readonly subscribers?: number;
} {
  const p =
    (live as (LiveAnswer & { preShow?: PreShowFields }) | undefined)?.preShow ??
    {};
  return {
    description: typeof p.description === 'string' ? p.description : '',
    people: Array.isArray(p.people)
      ? p.people.filter((x) => x && typeof x.name === 'string' && x.name)
      : [],
    subscribers:
      typeof p.subscribers === 'number' && p.subscribers >= 0
        ? p.subscribers
        : undefined,
    hideSubscriberCount: p.hideSubscriberCount === true,
    // Default: sign-in required (owner, 06:09Z).
    anonymousQuestions: p.anonymousQuestions === true,
    preview: p.preview === true,
  };
}

export interface SubscriptionAnswer {
  readonly subscribed: boolean;
}

export interface PreShowSource {
  subscription(code: string): Promise<SubscriptionAnswer>;
  subscribe(code: string, requestID: string): Promise<SubscriptionAnswer>;
  unsubscribe(code: string, requestID: string): Promise<SubscriptionAnswer>;
}

export const ASKSTAGE_PRESHOW_SOURCE = new InjectionToken<PreShowSource>(
  'ASKSTAGE_PRESHOW_SOURCE',
  {
    providedIn: 'root',
    factory: () => inject(SneatPreShowSource),
  },
);

@Injectable({ providedIn: 'root' })
export class SneatPreShowSource implements PreShowSource {
  private readonly api = inject(SneatApiService);

  subscription(code: string): Promise<SubscriptionAnswer> {
    return firstValueFrom(
      this.api.get<SubscriptionAnswer>(
        'askstage/subscription',
        new HttpParams({ fromObject: { code } }),
      ),
    );
  }

  subscribe(code: string, requestID: string): Promise<SubscriptionAnswer> {
    return firstValueFrom(
      this.api.post<SubscriptionAnswer>('askstage/subscribe', {
        code,
        requestID,
      }),
    );
  }

  unsubscribe(code: string, requestID: string): Promise<SubscriptionAnswer> {
    return firstValueFrom(
      this.api.post<SubscriptionAnswer>('askstage/unsubscribe', {
        code,
        requestID,
      }),
    );
  }
}

/** The tab's draft store (memory + sessionStorage); replaceable in tests. */
export const ASKSTAGE_TAB_DRAFTS = new InjectionToken<TabDraftStore>(
  'ASKSTAGE_TAB_DRAFTS',
  {
    providedIn: 'root',
    factory: () => new TabDraftStore(),
  },
);
