import { InjectionToken } from '@angular/core';
import { SHOW_CODE_PATTERN } from '../audience/question-form';
import { ASK_SEGMENT_PATTERN } from '../show-urls';
import type { PlannedShow } from './planning-api';
import type { SingleShowQuote } from './single-show-checkout-api';

const KEY = 'qnastage.single-show.test-return';
export const SINGLE_SHOW_RETURN_MAX_AGE_MS = 30 * 60 * 1000;

/** Per-tab navigation context only. No consent, checkout URL, token or paid state. */
export interface SingleShowReturnContext {
  readonly userID: string;
  readonly spaceID: string;
  readonly showID: string;
  readonly code: string;
  readonly handle?: string;
  readonly tier: string;
  readonly chargeID: string;
  readonly createdAt: number;
}
export interface SingleShowReturnStore {
  save(context: SingleShowReturnContext): void;
  read(userID: string): SingleShowReturnContext | undefined;
}

const identifier = (value: unknown): value is string =>
  typeof value === 'string' && /^[^\s/\\?#]{1,128}$/.test(value);
function valid(value: unknown, now: number): value is SingleShowReturnContext {
  const c = value as SingleShowReturnContext | null;
  return (
    !!c &&
    identifier(c.userID) &&
    identifier(c.spaceID) &&
    identifier(c.showID) &&
    identifier(c.chargeID) &&
    typeof c.code === 'string' &&
    SHOW_CODE_PATTERN.test(c.code) &&
    (c.handle === undefined ||
      (typeof c.handle === 'string' && ASK_SEGMENT_PATTERN.test(c.handle))) &&
    typeof c.tier === 'string' &&
    /^[0-5]$/.test(c.tier) &&
    Number.isSafeInteger(c.createdAt) &&
    c.createdAt <= now &&
    now - c.createdAt < SINGLE_SHOW_RETURN_MAX_AGE_MS
  );
}

export function singleShowReturnStore(
  storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>,
  now: () => number = Date.now,
): SingleShowReturnStore {
  return {
    save(context) {
      if (!valid(context, now())) throw new Error('Invalid return context');
      storage.setItem(KEY, JSON.stringify(context));
    },
    read(userID) {
      try {
        const text = storage.getItem(KEY);
        if (!text) return undefined;
        const context: unknown = JSON.parse(text);
        if (valid(context, now()) && context.userID === userID) return context;
        storage.removeItem(KEY);
      } catch {
        /* A blocked or invalid session store yields the safe fallback. */
      }
      return undefined;
    },
  };
}

export const QNASTAGE_SINGLE_SHOW_RETURN_STORE =
  new InjectionToken<SingleShowReturnStore>(
    'QNASTAGE_SINGLE_SHOW_RETURN_STORE',
    {
      providedIn: 'root',
      factory: () =>
        singleShowReturnStore({
          getItem: (key) => window.sessionStorage.getItem(key),
          setItem: (key, value) => window.sessionStorage.setItem(key, value),
          removeItem: (key) => window.sessionStorage.removeItem(key),
        }),
    },
  );

/** Match the server-derived private show address; never navigate an arbitrary URL. */
export function matchingSingleShowReturnPath(
  path: string | undefined,
  show: PlannedShow,
  quote: Pick<SingleShowQuote, 'tier' | 'spaceID' | 'showID'>,
): boolean {
  if (!path?.startsWith('/') || !SHOW_CODE_PATTERN.test(show.code))
    return false;
  try {
    const url = new URL(path, 'https://return.invalid');
    return (
      url.origin === 'https://return.invalid' &&
      // Both prefixes across the Studio release (batch review m1,
      // qnastage#133): a backend from before it answers /show/{code}, and
      // this backend keeps doing so until every app reads /studio/show/.
      // Only the authorized show's code, either way; navigation uses the code.
      (url.pathname === '/studio/show/' + show.code ||
        url.pathname === '/show/' + show.code ||
        (/^\/studio\/p\/[^/]+\/[^/]+$/.test(url.pathname) &&
          ASK_SEGMENT_PATTERN.test(url.pathname.split('/')[3] ?? '') &&
          url.pathname.endsWith('/' + show.code))) &&
      !url.hash &&
      [...url.searchParams.keys()].length === 3 &&
      url.searchParams.getAll('singleTier').length === 1 &&
      url.searchParams.get('singleTier') === (quote.tier ?? '0') &&
      url.searchParams.getAll('space').length === 1 &&
      url.searchParams.get('space') === quote.spaceID &&
      url.searchParams.getAll('show').length === 1 &&
      url.searchParams.get('show') === quote.showID
    );
  } catch {
    return false;
  }
}
