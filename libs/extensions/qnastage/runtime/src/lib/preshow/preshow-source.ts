// The pre-show page's backend needs, STUBBED in this one file until the
// VM's HTTP slice and the storage addendum define them (owner, 2026-11-15
// 06:07Z, 06:09Z, 06:10Z, 06:15Z, 06:18Z, 06:47Z). Change names or shapes
// here in one edit.
//
// 1. Extra fields on the public `live` answer, under `preShow` (field names
//    follow once the storage addendum is approved):
//      description        the agenda, plain text (the calendar entry's description)
//      people             host and speakers: name, role, optional picture URL
//      anonymousQuestions  the per-show switch; absent = sign-in required
//      preview            true when a planning show is answered to its staff
// 2. Anonymous submit: when `anonymousQuestions` is true, the existing
//    POST qnastage/submit_question must accept a caller without sign-in
//    (same body, same request-ID dedup). Limits are the owner's open item.
// The calendar file (.ics) needs no call: the page builds it from the
// public title, start and description, so it works without sign-in.

import { InjectionToken } from '@angular/core';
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
  readonly anonymousQuestions?: boolean;
  readonly preview?: boolean;
}

/** The pre-show fields of a `live` answer, with the owner's defaults. */
export function preShowOf(
  live: LiveAnswer | undefined,
): Required<PreShowFields> {
  const p =
    (live as (LiveAnswer & { preShow?: PreShowFields }) | undefined)?.preShow ??
    {};
  return {
    description: typeof p.description === 'string' ? p.description : '',
    people: Array.isArray(p.people)
      ? p.people.filter((x) => x && typeof x.name === 'string' && x.name)
      : [],
    // Default: sign-in required (owner, 06:09Z).
    anonymousQuestions: p.anonymousQuestions === true,
    preview: p.preview === true,
  };
}

/** The tab's draft store (memory + sessionStorage); replaceable in tests. */
export const QNASTAGE_TAB_DRAFTS = new InjectionToken<TabDraftStore>(
  'QNASTAGE_TAB_DRAFTS',
  {
    providedIn: 'root',
    factory: () => new TabDraftStore(),
  },
);
