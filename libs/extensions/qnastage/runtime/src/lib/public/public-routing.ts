// The public channel link and question pages (A10, A11). Flow map:
//
//   stream description / printed link askstage.tv/youtube/@{handle}
//     ──one live public show──▶ /show/{liveCode} (replaceUrl; convenience redirect)
//     ──otherwise, or any error──▶ /youtube/@{handle}/profile (replaceUrl)
//   /youtube/@{handle}/profile ──"Open on YouTube"──▶ youtube.com/@{handle}
//   /youtube/@{handle}/profile (unknown handle) ──"Enter a show code"──▶ app home
//   search result / share ──▶ /show/{code}/q/{questionId}[/{slug}]
//   /show/{code}/q/{questionId} ──"Back to the show"──▶ /show/{code}
//   /show/{code}/q/{questionId} (not public) ──"Open the show"──▶ /show/{code}
//
// The slug is decoration: any slug, or none, opens the same page (no redirect);
// the page's canonical link names the server's path. The question ID is
// case-sensitive and is never lowercased here (the show code is).

import { inject, Injectable } from '@angular/core';
import {
  type CanActivateFn,
  RedirectCommand,
  Router,
  type UrlMatchResult,
  UrlSegment,
} from '@angular/router';
import {
  ASK_SEGMENT_PATTERN,
  DYNAMIC_SHOW_TARGETS,
  publicShowPath,
} from '../show-urls';
import {
  QNASTAGE_PUBLIC_PAGE_API,
  type ChannelAnswer,
} from './public-page-api';

/** `q_` + 18 base62 characters (contract; deploy/qnastage-app/worker.mjs). */
export const QUESTION_ID_PATTERN = /^q_[0-9A-Za-z]{18}$/;

/** "@" and at least one more character; YouTube decides the rest. */
const HANDLE_PATTERN = /^@[^/@\s]+$/;

function handleSegments(
  segments: UrlSegment[],
  length: number,
): UrlMatchResult | null {
  if (segments.length !== length || segments[0].path !== 'youtube') return null;
  const handle = segments[1].path;
  if (!HANDLE_PATTERN.test(handle)) return null;
  return {
    consumed: segments,
    posParams: { handle: new UrlSegment(handle, {}) },
  };
}

/** Matches /youtube/@{handle}: the dispatcher. */
export function channelLinkMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  return handleSegments(segments, 2);
}

/** Matches /youtube/@{handle}/profile: the channel's page. */
export function channelProfileMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  if (segments.length !== 3 || segments[2].path !== 'profile') return null;
  return handleSegments(segments, 3);
}

/** Matches /ask/{handle}/{slug}/q/{questionId} and /ask/{handle}/{slug}/q/{questionId}/{qSlug}. */
export function questionPageMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  if (segments.length !== 5 && segments.length !== 6) return null;
  if (segments[0].path !== 'ask' || segments[3].path !== 'q') return null;
  const handle = segments[1].path.toLowerCase();
  const slug = segments[2].path.toLowerCase();
  if (
    !ASK_SEGMENT_PATTERN.test(handle) ||
    !ASK_SEGMENT_PATTERN.test(slug) ||
    slug === 'q' ||
    DYNAMIC_SHOW_TARGETS.has(slug)
  ) {
    return null;
  }
  // Exactly as typed: the ID is case-sensitive.
  const questionId = segments[4].path;
  if (!QUESTION_ID_PATTERN.test(questionId)) return null;
  return {
    consumed: segments,
    posParams: {
      handle: new UrlSegment(handle, {}),
      slug: new UrlSegment(slug, {}),
      questionId: new UrlSegment(questionId, {}),
    },
  };
}

/**
 * The channel answer the dispatcher read, kept for the profile page so it
 * does not ask twice. Taken once: a later visit asks again.
 */
@Injectable({ providedIn: 'root' })
export class ChannelLookup {
  private held?: ChannelAnswer;

  hold(answer: ChannelAnswer): void {
    this.held = answer;
  }

  take(handle: string): ChannelAnswer | undefined {
    const a =
      this.held?.handle.toLowerCase() === handle.toLowerCase()
        ? this.held
        : undefined;
    this.held = undefined;
    return a;
  }
}

/**
 * /youtube/@{handle} is never a page: it sends the visitor to the one live
 * public show, else to the channel's profile. Any failure (unknown handle,
 * no connection) lands on the profile, which says what is wrong.
 */
export const channelLinkGuard: CanActivateFn = async (route) => {
  const router = inject(Router);
  const api = inject(QNASTAGE_PUBLIC_PAGE_API);
  const lookup = inject(ChannelLookup);
  const typed = route.paramMap.get('handle') ?? '';
  let handle = typed;
  try {
    const a = await api.channel('youtube', typed);
    if (
      a.liveAskHandle &&
      a.liveShowSlug &&
      ASK_SEGMENT_PATTERN.test(a.liveAskHandle) &&
      ASK_SEGMENT_PATTERN.test(a.liveShowSlug)
    )
      return new RedirectCommand(
        router.parseUrl(publicShowPath(a.liveAskHandle, a.liveShowSlug)),
        { replaceUrl: true },
      );
    // The platform's casing, when the server knows the handle.
    if (a.handle?.toLowerCase() === typed.toLowerCase()) handle = a.handle;
    lookup.hold(a);
  } catch {
    // The profile reads again and shows "not found" or "try again".
  }
  return new RedirectCommand(
    router.createUrlTree(['/youtube', handle, 'profile']),
    { replaceUrl: true },
  );
};
