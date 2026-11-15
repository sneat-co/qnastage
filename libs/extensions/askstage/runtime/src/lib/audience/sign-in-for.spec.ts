// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  noteSignInFor,
  SIGN_IN_FOR_KEY,
  SIGN_IN_FOR_MAX_MS,
  takeSignInFor,
} from './pending-submit';

class MemoryStorage {
  readonly m = new Map<string, string>();
  getItem(k: string) {
    return this.m.get(k) ?? null;
  }
  setItem(k: string, v: string) {
    this.m.set(k, v);
  }
  removeItem(k: string) {
    this.m.delete(k);
  }
}

describe('round 3 item 4: a pending action runs only after the sign-in it started', () => {
  it('answers the action once, for the same show, within the window', () => {
    const s = new MemoryStorage();
    expect(noteSignInFor('k7f2xm', 'submit', s, 1000)).toBe(true);
    expect(takeSignInFor('bcdfgh', s, 2000)).toBeUndefined(); // used up too
    noteSignInFor('k7f2xm', 'subscribe', s, 1000);
    expect(takeSignInFor('k7f2xm', s, 1000 + SIGN_IN_FOR_MAX_MS)).toBe(
      'subscribe',
    );
    expect(takeSignInFor('k7f2xm', s, 1000)).toBeUndefined();
  });

  it('refuses an old, future-dated or malformed note', () => {
    const s = new MemoryStorage();
    noteSignInFor('k7f2xm', 'submit', s, 0);
    expect(takeSignInFor('k7f2xm', s, SIGN_IN_FOR_MAX_MS + 1)).toBeUndefined();
    noteSignInFor('k7f2xm', 'submit', s, 5000);
    expect(takeSignInFor('k7f2xm', s, 1000)).toBeUndefined();
    s.setItem(SIGN_IN_FOR_KEY, '{bad');
    expect(takeSignInFor('k7f2xm', s, 0)).toBeUndefined();
    s.setItem(
      SIGN_IN_FOR_KEY,
      JSON.stringify({ code: 'k7f2xm', action: 'x', at: 0 }),
    );
    expect(takeSignInFor('k7f2xm', s, 0)).toBeUndefined();
  });

  it('works without storage: nothing is noted, nothing runs', () => {
    expect(noteSignInFor('k7f2xm', 'submit', undefined)).toBe(false);
    expect(takeSignInFor('k7f2xm', undefined)).toBeUndefined();
  });
});
