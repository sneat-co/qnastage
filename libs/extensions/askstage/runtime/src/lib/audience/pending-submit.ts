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
