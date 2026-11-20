import { DestroyRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CAPTION_POLL_MS, CaptionTick } from './caption-tick';

function destroyRef() {
  const hooks: (() => void)[] = [];
  const ref = {
    onDestroy: (fn: () => void) => hooks.push(fn),
  } as unknown as DestroyRef;
  return { ref, destroy: () => hooks.forEach((fn) => fn()) };
}

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  TestBed.resetTestingModule();
});

describe('the page caption tick', () => {
  it('runs one timer while someone listens, and only while the page is visible', () => {
    vi.useFakeTimers();
    const tick = TestBed.inject(CaptionTick);
    const a = vi.fn();
    const b = vi.fn();
    const ra = destroyRef();
    const rb = destroyRef();
    tick.every(a, ra.ref);
    tick.every(b, rb.ref);
    expect(vi.getTimerCount()).toBe(1);
    vi.advanceTimersByTime(CAPTION_POLL_MS);
    expect(a).toHaveBeenCalledOnce();
    expect(b).toHaveBeenCalledOnce();
    const hidden = vi
      .spyOn(document, 'visibilityState', 'get')
      .mockReturnValue('hidden');
    vi.advanceTimersByTime(CAPTION_POLL_MS);
    expect(a).toHaveBeenCalledOnce();
    hidden.mockRestore();
    ra.destroy();
    vi.advanceTimersByTime(CAPTION_POLL_MS);
    expect(a).toHaveBeenCalledOnce();
    expect(b).toHaveBeenCalledTimes(2);
    rb.destroy();
    expect(vi.getTimerCount()).toBe(0);
  });
});
