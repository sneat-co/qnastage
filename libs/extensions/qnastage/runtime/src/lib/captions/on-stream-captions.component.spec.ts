import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { OnStreamSource } from './caption-source';
import { CAPTION_POLL_MS } from './caption-tick';
import { OnStreamCaptionsComponent } from './on-stream-captions.component';

afterEach(() => {
  vi.useRealTimers();
  TestBed.resetTestingModule();
});

describe('the show page names the people on the stream (A8)', () => {
  it('lists the agreed lines, refreshes on the tick and hides on a failed read', async () => {
    vi.useFakeTimers();
    const lines = vi
      .fn()
      .mockResolvedValueOnce(['Host One', 'Guest One'])
      .mockRejectedValueOnce(new Error('offline'));
    TestBed.configureTestingModule({
      imports: [OnStreamCaptionsComponent],
      providers: [{ provide: OnStreamSource, useValue: { lines } }],
    });
    const f = TestBed.createComponent(OnStreamCaptionsComponent);
    f.componentRef.setInput('code', 'abc123');
    f.detectChanges();
    await vi.advanceTimersByTimeAsync(0);
    f.detectChanges();
    const text = () =>
      (f.nativeElement as HTMLElement).querySelector(
        '[data-test="on-stream-captions"]',
      )?.textContent ?? '';
    expect(text()).toContain('Host One');
    expect(text()).toContain('Guest One');
    await vi.advanceTimersByTimeAsync(CAPTION_POLL_MS);
    f.detectChanges();
    expect(text()).toBe('');
    f.destroy();
    await f.componentInstance.load('abc123');
    expect(lines).toHaveBeenCalledTimes(3);
  });
});
