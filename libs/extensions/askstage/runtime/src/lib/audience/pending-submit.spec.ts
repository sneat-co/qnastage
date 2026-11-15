// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  clearPendingSubmit,
  loadPendingSubmit,
  PENDING_SUBMIT_KEY,
  savePendingSubmit,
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

const throwing = {
  getItem: () => {
    throw new Error('blocked');
  },
  setItem: () => {
    throw new Error('blocked');
  },
  removeItem: () => {
    throw new Error('blocked');
  },
};

const p = { code: 'k7f2xm', requestID: 'r1', text: 'Q', displayName: 'N' };

describe('N1: the draft typed while signed out', () => {
  it('keeps and restores it for the same show only', () => {
    const s = new MemoryStorage();
    expect(savePendingSubmit(p, s)).toBe(true);
    expect(loadPendingSubmit('k7f2xm', s)).toEqual(p);
    expect(loadPendingSubmit('bcdfgh', s)).toBeUndefined();
    clearPendingSubmit(s);
    expect(loadPendingSubmit('k7f2xm', s)).toBeUndefined();
  });

  it('ignores a malformed entry', () => {
    const s = new MemoryStorage();
    s.setItem(PENDING_SUBMIT_KEY, '{not json');
    expect(loadPendingSubmit('k7f2xm', s)).toBeUndefined();
    s.setItem(PENDING_SUBMIT_KEY, JSON.stringify({ ...p, requestID: '' }));
    expect(loadPendingSubmit('k7f2xm', s)).toBeUndefined();
    s.setItem(PENDING_SUBMIT_KEY, JSON.stringify({ ...p, text: 3 }));
    expect(loadPendingSubmit('k7f2xm', s)).toBeUndefined();
    s.setItem(PENDING_SUBMIT_KEY, JSON.stringify(null));
    expect(loadPendingSubmit('k7f2xm', s)).toBeUndefined();
  });

  it('survives missing or throwing storage', () => {
    expect(savePendingSubmit(p, undefined)).toBe(false);
    expect(savePendingSubmit(p, throwing)).toBe(false);
    expect(loadPendingSubmit('k7f2xm', throwing)).toBeUndefined();
    expect(loadPendingSubmit('k7f2xm', undefined)).toBeUndefined();
    expect(() => clearPendingSubmit(throwing)).not.toThrow();
  });
});
