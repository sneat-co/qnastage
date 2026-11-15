// A question typed while signed out (owner, 2026-11-15): the visitor types
// first and is asked to sign in at Submit. The sign-in may reload the page
// (signInMethod 'redirect'), so the draft and its request ID are kept in the
// tab's sessionStorage, never in localStorage: they belong to this tab only
// and go when it closes. On return the page restores the draft and continues
// the SAME submit with the SAME request ID (T1: the server finds a question it
// already saved), then clears it.
//
// Storage can be missing or throw (private mode, blocked site data): every
// access is guarded, and without storage the draft simply is not kept.

import type { Submission } from './question-form';

export const PENDING_SUBMIT_KEY = 'askstage.pendingSubmit';

export interface PendingSubmit extends Submission {
  /** The show the question was typed for: restored only on that show's page. */
  readonly code: string;
}

type StorageLike = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;

function tabStorage(): StorageLike | undefined {
  try {
    return globalThis.sessionStorage ?? undefined;
  } catch {
    return undefined;
  }
}

/** Keeps the draft for after the sign-in. Returns false when it could not be kept. */
export function savePendingSubmit(
  p: PendingSubmit,
  storage: StorageLike | undefined = tabStorage(),
): boolean {
  try {
    if (!storage) return false;
    storage.setItem(PENDING_SUBMIT_KEY, JSON.stringify(p));
    return true;
  } catch {
    return false;
  }
}

/** The draft kept for this show, if any and well-formed. */
export function loadPendingSubmit(
  code: string,
  storage: StorageLike | undefined = tabStorage(),
): PendingSubmit | undefined {
  try {
    const raw = storage?.getItem(PENDING_SUBMIT_KEY);
    if (!raw) return undefined;
    const p = JSON.parse(raw) as Partial<PendingSubmit>;
    if (
      p?.code !== code ||
      typeof p.requestID !== 'string' ||
      !p.requestID ||
      typeof p.text !== 'string' ||
      typeof p.displayName !== 'string'
    )
      return undefined;
    return {
      code: p.code,
      requestID: p.requestID,
      text: p.text,
      displayName: p.displayName,
    };
  } catch {
    return undefined;
  }
}

export function clearPendingSubmit(
  storage: StorageLike | undefined = tabStorage(),
): void {
  try {
    storage?.removeItem(PENDING_SUBMIT_KEY);
  } catch {
    // Nothing to do: the draft goes when the tab closes.
  }
}

/**
 * Which action, if any, started the sign-in in this tab (#12 review round 3,
 * item 4). A kept submit or Subscribe tap runs by itself after a sign-in
 * only when that same action started it here, a short while ago. Otherwise
 * (a shared device: person A typed and left, person B signs in later) the
 * question stays a visible draft for the new viewer to send, and the tap is
 * dropped.
 */
export const SIGN_IN_FOR_KEY = 'askstage.signInFor';
/**
 * How long a sign-in started from an action may take (round 4: 5 minutes;
 * missing it costs only a tap on Send, because the text stays a draft).
 */
export const SIGN_IN_FOR_MAX_MS = 5 * 60_000;

export type SignInAction = 'submit' | 'subscribe';

interface SignInFor {
  readonly code: string;
  readonly action: SignInAction;
  readonly at: number;
}

/** Notes that `action` on show `code` is starting a sign-in now. */
export function noteSignInFor(
  code: string,
  action: SignInAction,
  storage: StorageLike | undefined = tabStorage(),
  now: number = Date.now(),
): boolean {
  try {
    if (!storage) return false;
    storage.setItem(SIGN_IN_FOR_KEY, JSON.stringify({ code, action, at: now }));
    return true;
  } catch {
    return false;
  }
}

/**
 * The note left by the action that started a sign-in, if it is recent; the
 * note is used up either way, so it can run only once.
 */
export function takeAnySignInFor(
  storage: StorageLike | undefined = tabStorage(),
  now: number = Date.now(),
): { readonly code: string; readonly action: SignInAction } | undefined {
  try {
    const raw = storage?.getItem(SIGN_IN_FOR_KEY);
    if (!raw) return undefined;
    storage?.removeItem(SIGN_IN_FOR_KEY);
    const n = JSON.parse(raw) as Partial<SignInFor>;
    if (
      typeof n?.code !== 'string' ||
      (n.action !== 'submit' && n.action !== 'subscribe') ||
      typeof n.at !== 'number' ||
      now - n.at < 0 ||
      now - n.at > SIGN_IN_FOR_MAX_MS
    )
      return undefined;
    return { code: n.code, action: n.action };
  } catch {
    return undefined;
  }
}

/** The same, for show `code` only (the note is used up either way). */
export function takeSignInFor(
  code: string,
  storage: StorageLike | undefined = tabStorage(),
  now: number = Date.now(),
): SignInAction | undefined {
  const n = takeAnySignInFor(storage, now);
  return n?.code === code ? n.action : undefined;
}

export function clearSignInFor(
  storage: StorageLike | undefined = tabStorage(),
): void {
  try {
    storage?.removeItem(SIGN_IN_FOR_KEY);
  } catch {
    // goes with the tab
  }
}
