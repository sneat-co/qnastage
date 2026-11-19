import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlannedShow } from '../planning/planning-api';
import {
  VideoStartPanelComponent,
  validOptionalVideoTarget,
  validVideoTarget,
} from './video-start-panel.component';
import {
  GoLiveRefused,
  UNKNOWN_VIDEO_START,
  VideoStartSource,
} from './video-start-source';

const show: PlannedShow = {
  id: 'show-1',
  spaceID: 'space-1',
  code: 'rc8zf4',
  title: 'Video',
  description: '',
  createdAt: '',
  createdBy: 'owner',
  state: 'scheduled',
  level: { kind: 'video' },
};
function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}
function mount() {
  const source = {
    resolve: vi.fn().mockResolvedValue(show),
    start: vi.fn().mockResolvedValue({ ...show, state: 'live' }),
  };
  TestBed.configureTestingModule({
    imports: [VideoStartPanelComponent],
    providers: [{ provide: VideoStartSource, useValue: source }],
  });
  const fixture = TestBed.createComponent(VideoStartPanelComponent);
  let current = true;
  fixture.componentRef.setInput('context', {
    code: show.code,
    current: () => current,
  });
  fixture.detectChanges();
  const panel = fixture.componentInstance;
  const attempted = vi.fn();
  panel.attempted.subscribe(attempted);
  function input(name: string, value: string) {
    fixture.nativeElement
      .querySelector(`[data-test="${name}"]`)
      .dispatchEvent(new CustomEvent('ionInput', { detail: { value } }));
    fixture.detectChanges();
  }
  async function prepare() {
    await panel.prepare();
    fixture.detectChanges();
    input('stream-url', 'rtmps://example.test/live');
    input('stream-key', 'secret-key');
  }
  return {
    fixture,
    panel,
    source,
    attempted,
    input,
    prepare,
    revoke: () => {
      current = false;
    },
  };
}
afterEach(() => TestBed.resetTestingModule());
describe('explicit video Start UI', () => {
  it('requires two distinct destinations and clears all keys after a two-target attempt', async () => {
    const h = mount();
    await h.prepare();
    h.panel.$second.set(true);
    h.fixture.detectChanges();
    h.input('second-stream-url', 'RTMPS://EXAMPLE.TEST/live/');
    h.input('second-stream-key', 'secret-key');
    await h.panel.start();
    expect(h.source.start).not.toHaveBeenCalled();
    h.input('second-stream-key', 'other-secret');
    h.source.start.mockRejectedValueOnce(new Error('other-secret'));
    await h.panel.start();
    expect(h.source.start.mock.calls[0][3]).toEqual({
      url: 'RTMPS://EXAMPLE.TEST/live/',
      key: 'other-secret',
    });
    expect(h.panel.$secondURL()).toBe('');
    expect(h.panel.$secondKey()).toBe('');
    expect(h.panel.$key()).toBe('');
    expect(h.panel.$message()).toBe(UNKNOWN_VIDEO_START);
  });
  it('renders validated inputs and starts once with fresh organizer resolution', async () => {
    const h = mount();
    expect(h.source.resolve).not.toHaveBeenCalled();
    await h.panel.prepare();
    h.fixture.detectChanges();
    const button = () =>
      h.fixture.nativeElement.querySelector('[data-test="start-video"]');
    // Both fields empty is valid: the button goes live without streaming.
    expect(button().disabled).toBe(false);
    expect(button().textContent).toContain('Go live without streaming');
    expect(
      h.fixture.nativeElement.querySelector('[data-test="no-stream-hint"]')
        .textContent,
    ).toContain('Nobody outside the call will see this show');
    h.input('stream-url', 'https://example.test');
    expect(button().textContent).toContain('Start video broadcast');
    h.input('stream-key', 'secret-key');
    expect(
      h.fixture.nativeElement.querySelector('[data-test="start-video"]')
        .disabled,
    ).toBe(true);
    h.input('stream-url', 'rtmps://example.test/live');
    expect(
      h.fixture.nativeElement.querySelector('[data-test="start-video"]')
        .disabled,
    ).toBe(false);
    await h.panel.start();
    h.fixture.detectChanges();
    expect(h.source.resolve).toHaveBeenCalledTimes(2);
    expect(h.source.start).toHaveBeenCalledTimes(1);
    expect(h.source.start.mock.calls[0][1]).toEqual({
      url: 'rtmps://example.test/live',
      key: 'secret-key',
    });
    expect(h.attempted).toHaveBeenCalledOnce();
    expect(h.panel.$key()).toBe('');
    expect(h.fixture.nativeElement.textContent).toContain('server accepted');
  });
  it('does not cancel a dispatched write or suggest that cancellation stops broadcasting', async () => {
    const h = mount();
    await h.prepare();
    const pending = deferred<PlannedShow>();
    h.source.start.mockReturnValue(pending.promise);
    const started = h.panel.start();
    await Promise.resolve();
    h.fixture.detectChanges();
    expect(h.source.start).toHaveBeenCalledOnce();
    expect(
      h.fixture.nativeElement.querySelector('[data-test="cancel-video"]')
        .disabled,
    ).toBe(true);
    h.panel.cancel();
    await h.panel.start();
    expect(h.source.start).toHaveBeenCalledOnce();
    expect(h.source.start.mock.calls[0][2].aborted).toBe(false);
    pending.reject(new Error('secret-key rtmps://credential-bearing-error'));
    await started;
    h.fixture.detectChanges();
    expect(h.panel.$message()).toBe(UNKNOWN_VIDEO_START);
    expect(h.attempted).toHaveBeenCalledOnce();
    expect(h.fixture.nativeElement.textContent).not.toContain('secret-key');
    expect(h.panel.$key()).toBe('');
  });
  it('cancels pending preflight without dispatching a late response', async () => {
    const h = mount();
    await h.prepare();
    const pending = deferred<PlannedShow>();
    h.source.resolve.mockReturnValue(pending.promise);
    const started = h.panel.start();
    h.panel.cancel();
    pending.resolve(show);
    await started;
    expect(h.source.start).not.toHaveBeenCalled();
    expect(h.panel.$key()).toBe('');
  });
  it('clears volatile target and suppresses stale results on destruction', async () => {
    const h = mount();
    await h.prepare();
    const pending = deferred<PlannedShow>();
    h.source.start.mockReturnValue(pending.promise);
    const started = h.panel.start();
    await Promise.resolve();
    h.fixture.destroy();
    pending.resolve({ ...show, state: 'live' });
    await started;
    expect(h.source.start.mock.calls[0][2].aborted).toBe(true);
    expect(h.panel.$key()).toBe('');
    expect(h.attempted).not.toHaveBeenCalled();
  });
  it('does not dispatch after authority changes during fresh lookup', async () => {
    const h = mount();
    await h.prepare();
    const pending = deferred<PlannedShow>();
    h.source.resolve.mockReturnValue(pending.promise);
    const started = h.panel.start();
    h.revoke();
    pending.resolve(show);
    await started;
    expect(h.source.start).not.toHaveBeenCalled();
  });
  it.each(['text', 'ended', 'changed', 'denied'])(
    'refuses %s metadata without a write',
    async (kind) => {
      const h = mount();
      if (kind === 'denied')
        h.source.resolve.mockRejectedValue(new Error('private-url secret-key'));
      else
        h.source.resolve.mockResolvedValue({
          ...show,
          ...(kind === 'text'
            ? { level: { kind: 'text' } }
            : kind === 'ended'
              ? { state: 'ended' }
              : { code: 'other-code' }),
        });
      await h.panel.prepare();
      await h.panel.start();
      h.fixture.detectChanges();
      expect(h.source.start).not.toHaveBeenCalled();
      expect(h.panel.$show()).toBeUndefined();
      expect(h.fixture.nativeElement.textContent).not.toContain('secret-key');
    },
  );
  it('does not start a different internal show returned by the fresh lookup', async () => {
    const h = mount();
    await h.prepare();
    h.source.resolve.mockResolvedValue({ ...show, id: 'replacement' });
    await h.panel.start();
    expect(h.source.start).not.toHaveBeenCalled();
    expect(h.panel.$key()).toBe('');
  });
  it('treats an unexpected success body as unknown and refreshes without retry', async () => {
    const h = mount();
    await h.prepare();
    h.source.start.mockResolvedValue({ ...show, id: 'other' });
    await h.panel.start();
    expect(h.panel.$message()).toBe(UNKNOWN_VIDEO_START);
    expect(h.attempted).toHaveBeenCalledOnce();
    expect(h.source.start).toHaveBeenCalledOnce();
  });
  it('validates the server target bounds without trimming credentials', () => {
    expect(validVideoTarget('rtmp://example.test/live', 'x')).toBe(true);
    expect(validVideoTarget('rtmps://example.test/live', 'é'.repeat(256))).toBe(
      true,
    );
    expect(validVideoTarget('rtmps://example.test/live', 'é'.repeat(257))).toBe(
      false,
    );
    expect(validVideoTarget('rtmps://example.test/live', '')).toBe(false);
    expect(validVideoTarget('not a URL', 'x')).toBe(false);
  });
});

describe('Go live without streaming', () => {
  it('treats two empty fields as valid and one field alone as invalid', () => {
    expect(validOptionalVideoTarget('', '')).toBe(true);
    expect(validOptionalVideoTarget('rtmps://example.test/live', '')).toBe(
      false,
    );
    expect(validOptionalVideoTarget('', 'key')).toBe(false);
    expect(validOptionalVideoTarget('rtmps://example.test/live', 'key')).toBe(
      true,
    );
  });
  it('sends no target when both fields are empty', async () => {
    const h = mount();
    await h.panel.prepare();
    h.fixture.detectChanges();
    await h.panel.start();
    h.fixture.detectChanges();
    expect(h.source.start).toHaveBeenCalledOnce();
    expect(h.source.start.mock.calls[0][1]).toBeUndefined();
    expect(h.fixture.nativeElement.textContent).toContain(
      'Nothing is streamed out',
    );
  });
  it('does not allow a second destination without a first one', async () => {
    const h = mount();
    await h.panel.prepare();
    h.panel.$second.set(true);
    h.fixture.detectChanges();
    h.input('second-stream-url', 'rtmps://example.test/live');
    h.input('second-stream-key', 'key');
    expect(h.panel.$validTarget()).toBe(false);
    expect(h.panel.$noStream()).toBe(false);
  });
  it('shows the text of a demo refusal and nothing else from the server', async () => {
    const h = mount();
    await h.panel.prepare();
    h.source.start.mockRejectedValueOnce(
      new GoLiveRefused('All the free demos are taken for now.'),
    );
    await h.panel.start();
    expect(h.panel.$message()).toBe('All the free demos are taken for now.');
  });
});

describe('a demo show with a second destination', () => {
  it('alerts instead of adding the fields, and sends no secondTarget', async () => {
    const h = mount();
    h.source.resolve.mockResolvedValue({
      ...show,
      level: { kind: 'video', demo: true },
    });
    await h.prepare();
    const add = () =>
      [...h.fixture.nativeElement.querySelectorAll('ion-button')].find((b) =>
        (b as HTMLElement).textContent?.includes('Add a second destination'),
      ) as HTMLElement;
    add().click();
    h.fixture.detectChanges();
    expect(h.fixture.nativeElement.textContent).toContain(
      'Demos are limited to 1 destination',
    );
    expect(h.panel.$second()).toBe(false);
    expect(add()).toBeTruthy();
    await h.panel.start();
    expect(h.source.start.mock.calls[0][3]).toBeUndefined();
  });
  it('offers Open room when Go live is refused because the demo room is not open', async () => {
    const h = mount();
    await h.panel.prepare();
    h.source.start.mockRejectedValueOnce(
      new GoLiveRefused('Open the demo room first', true),
    );
    const requested = vi.fn();
    h.panel.openRoomRequested.subscribe(requested);
    await h.panel.start();
    h.fixture.detectChanges();
    expect(h.panel.$message()).toBe('Open the demo room first');
    h.fixture.nativeElement
      .querySelector('[data-test=open-room-first]')
      .click();
    expect(requested).toHaveBeenCalledOnce();
  });
});
