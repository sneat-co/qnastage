import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { RoomCallHub, type RoomCallPort } from '../captions/room-call';
import { StreamStatusLineComponent } from './stream-status-line.component';

afterEach(() => TestBed.resetTestingModule());

describe("Studio status line from the host's call events", () => {
  it('listens to the current call and stops listening when it goes', () => {
    const handlers = new Map<string, (e: unknown) => void>();
    const call: RoomCallPort = {
      on: vi.fn((t: string, h: (e: unknown) => void) => handlers.set(t, h)),
      off: vi.fn((t: string) => handlers.delete(t)),
    };
    const current = signal<RoomCallPort | undefined>(undefined);
    TestBed.configureTestingModule({
      imports: [StreamStatusLineComponent],
      providers: [{ provide: RoomCallHub, useValue: { call: current } }],
    });
    const f = TestBed.createComponent(StreamStatusLineComponent);
    f.componentRef.setInput('instances', { landscape: 'L', portrait: 'P' });
    f.detectChanges();
    current.set(call);
    f.detectChanges();
    TestBed.tick();
    handlers.get('live-streaming-updated')?.({
      state: 'connected',
      instanceId: 'L',
    });
    handlers.get('live-streaming-started')?.({ instanceId: 'P' });
    f.detectChanges();
    const text = (f.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('Landscape: live');
    expect(text).toContain('Vertical: starting');
    handlers.get('live-streaming-updated')?.({
      state: 'interrupted',
      instanceId: 'L',
    });
    f.detectChanges();
    handlers.get('live-streaming-error')?.({ instanceId: 'P', errorMsg: 'x' });
    f.detectChanges();
    expect((f.nativeElement as HTMLElement).textContent).toContain(
      'Vertical: the stream failed',
    );
    const update = handlers.get('live-streaming-updated');
    update?.({
      state: 'connected',
      instanceId: 'L',
      endpoint: { endpoint: 'rtmps://youtube.test:1936/live/PRIVATEKEY' },
    });
    update?.({
      state: 'interrupted',
      instanceId: 'L',
      endpoint: { endpoint: 'rtmp://twitch.test/live/ANOTHERKEY' },
    });
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    const destinations = el.querySelector(
      '[aria-label="landscape ingest endpoints"]',
    );
    expect(destinations?.textContent).toContain('youtube.test:1936');
    expect(destinations?.textContent).toContain('twitch.test');
    expect(destinations?.textContent).toContain('interrupted, reconnecting');
    expect(el.textContent).not.toMatch(/PRIVATEKEY|ANOTHERKEY/);

    f.componentRef.setInput('instances', { landscape: 'L' });
    f.detectChanges();
    expect(el.querySelector('[data-test="stream-status-portrait"]')).toBeNull();
    expect(
      el.querySelector('[aria-label="landscape ingest endpoints"]'),
    ).not.toBeNull();

    current.set(undefined);
    TestBed.tick();
    update?.({ state: 'connected', instanceId: 'L' });
    f.detectChanges();
    expect(el.querySelector('ion-note')).toBeNull();
    expect(call.off).toHaveBeenCalledTimes(5);
  });
});
