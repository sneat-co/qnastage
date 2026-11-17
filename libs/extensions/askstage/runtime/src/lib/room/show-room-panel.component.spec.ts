import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AlertController } from '@ionic/angular/alert-controller';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/ext-meeting';
import { FakeMeetingMediaAdapter } from '@sneat/ext-meeting/testing';
import { BehaviorSubject, map, of } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AudienceBoardService } from '../audience/audience-board.service';
import { ASKSTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { HostBoardService } from '../host/host-board.service';
import {
  ASKSTAGE_HOST_SOURCE,
  type HostBoardAnswer,
} from '../host/host-source';
import { HostDashboardPageComponent } from '../host/host-dashboard-page.component';
import {
  SneatRoomAdmissionSource,
  type RoomAdmissionRequest,
} from './room-admission-source';
import { ShowRoomPanelComponent } from './show-room-panel.component';

const admitted = () => ({
  outcome: 'admitted',
  token: 'never-display-this-token',
  roomURL: 'https://example.daily.co/show',
  expiresAt: new Date(Date.now() + 60000).toISOString(),
});

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  TestBed.resetTestingModule();
  vi.useRealTimers();
});

const staffAnswer = (): HostBoardAnswer => ({
  v: 1,
  removedAt: 0,
  header: { code: 'rc8zf4', title: 'Staff show' },
  role: 'host',
  state: 'live',
  submissions: 'open',
  mode: 'poll',
  stampID: 'stamp',
  rev: 1,
  queue: [],
  asOf: new Date().toISOString(),
});

async function mount(
  enter = vi.fn().mockResolvedValue(admitted()),
  readBoard?: () => Promise<HostBoardAnswer>,
) {
  const user = new BehaviorSubject<string | undefined>('staff-user');
  const adapters: FakeMeetingMediaAdapter[] = [];
  const board = {
    $view: signal(undefined),
    $listPaused: signal(false),
    $loading: signal(false),
    open: vi.fn(),
    close: vi.fn(),
    seen: vi.fn(),
  };
  const staff = {
    $answer: signal({
      role: 'host',
      header: { title: 'Staff show' },
      state: 'live',
      submissions: 'open',
      queue: [],
    }),
    $problem: signal(undefined),
    $queue: signal([]),
    $connected: signal(true),
    $busy: signal(new Set()),
    $loading: signal(false),
    $error: signal(undefined),
    open: vi.fn(),
    close: vi.fn(),
  };
  TestBed.configureTestingModule({
    imports: [HostDashboardPageComponent],
    providers: [
      provideRouter([]),
      { provide: AlertController, useValue: {} },
      { provide: SneatRoomAdmissionSource, useValue: { enter } },
      {
        provide: ASKSTAGE_AUDIENCE_VIEWER,
        useValue: {
          signedIn: user.pipe(map((u) => !!u)),
          userID: user,
          displayName: of('Staff'),
        },
      },
    ],
  });
  TestBed.overrideComponent(HostDashboardPageComponent, {
    set: {
      providers: [
        { provide: AudienceBoardService, useValue: board },
        ...(readBoard
          ? [
              HostBoardService,
              { provide: ASKSTAGE_HOST_SOURCE, useValue: { board: readBoard } },
            ]
          : [{ provide: HostBoardService, useValue: staff }]),
      ],
    },
  });
  TestBed.overrideComponent(ShowRoomPanelComponent, {
    set: {
      providers: [
        {
          provide: MEETING_MEDIA_ADAPTER_FACTORY,
          useValue: () => {
            const adapter = new FakeMeetingMediaAdapter();
            adapters.push(adapter);
            return adapter;
          },
        },
      ],
    },
  });
  const fixture = TestBed.createComponent(HostDashboardPageComponent);
  fixture.componentRef.setInput('code', 'rc8zf4');
  async function render() {
    for (let i = 0; i < 4; i++) {
      fixture.detectChanges();
      await vi.advanceTimersByTimeAsync(1);
    }
  }
  function click(text: string) {
    const controls = Array.from(
      (fixture.nativeElement as HTMLElement).querySelectorAll(
        'button, ion-button',
      ),
    );
    const button = controls.find((b) => b.textContent?.trim() === text) as
      HTMLElement | undefined;
    expect(button, `control ${text}`).toBeDefined();
    button?.click();
  }
  await render();
  return {
    fixture,
    user,
    adapters,
    enter,
    render,
    click,
    staff: fixture.debugElement.injector.get(HostBoardService),
  };
}

describe('Host dashboard shared video room', () => {
  it('opens the real shared room only on request, joins with a pass, and exits back to the dashboard', async () => {
    const page = await mount();
    expect(page.enter).not.toHaveBeenCalled();
    page.click('Open video room');
    await page.render();
    expect(
      page.fixture.nativeElement.querySelector('sneat-meeting-room'),
    ).not.toBeNull();
    expect(page.enter).not.toHaveBeenCalled();
    page.click('Join');
    await page.render();
    expect(page.enter).toHaveBeenCalledTimes(1);
    expect(page.adapters[0].joinRequests).toHaveLength(1);
    expect(page.adapters[0].joinRequests[0].roomUrl).toBe(
      'https://example.daily.co/show',
    );
    expect(page.fixture.nativeElement.textContent).not.toContain(
      'never-display-this-token',
    );
    page.click('Back to dashboard');
    await page.render();
    expect(
      page.fixture.nativeElement.querySelector('sneat-meeting-room'),
    ).toBeNull();
    expect(page.adapters[0].destroyCount).toBe(1);
  });

  it.each(['signout', 'identity', 'code', 'unmount'] as const)(
    'cancels in-flight entry on %s and discards its late token',
    async (change) => {
      let release!: (answer: ReturnType<typeof admitted>) => void;
      const enter = vi.fn<
        (
          request: RoomAdmissionRequest,
          signal?: AbortSignal,
        ) => Promise<unknown>
      >(
        () =>
          new Promise((r) => {
            release = r;
          }),
      );
      const page = await mount(enter);
      page.click('Open video room');
      await page.render();
      page.click('Join');
      await page.render();
      const abort = enter.mock.calls[0][1] as AbortSignal;
      if (change === 'signout') page.user.next(undefined);
      if (change === 'identity') page.user.next('other-staff');
      if (change === 'code')
        page.fixture.componentRef.setInput('code', 'abcdef');
      if (change === 'unmount') page.fixture.destroy();
      else await page.render();
      expect(abort.aborted).toBe(true);
      release(admitted());
      await vi.advanceTimersByTimeAsync(1);
      expect(page.adapters[0].joinRequests).toHaveLength(0);
      expect(page.adapters[0].destroyCount).toBe(1);
    },
  );

  it.each([401, 403, 404])(
    'revokes a loaded room on HTTP %s and requires restored access plus explicit Open/Join',
    async (status) => {
      for (const pending of [false, true]) {
        let release!: (answer: ReturnType<typeof admitted>) => void;
        const enter = pending
          ? vi.fn(
              () =>
                new Promise((resolve) => {
                  release = resolve;
                }),
            )
          : vi.fn().mockResolvedValue(admitted());
        const read = vi.fn().mockResolvedValue(staffAnswer());
        const page = await mount(enter, read);
        page.click('Open video room');
        await page.render();
        page.click('Join');
        await page.render();
        const originalRequest = enter.mock.calls[0];
        // A nonempty body code must not mask the definitive HTTP denial.
        read.mockRejectedValue({
          status,
          error: { error: { code: 'unavailable' } },
        });
        await page.staff.read();
        await page.render();
        expect(page.staff.$answer()).toBeUndefined();
        expect(page.staff.$queue()).toEqual([]);
        expect(
          page.fixture.nativeElement.querySelector('sneat-meeting-room'),
        ).toBeNull();
        expect(page.fixture.nativeElement.textContent).not.toContain(
          'Open video room',
        );
        expect(page.adapters[0].destroyCount).toBe(1);
        if (pending) {
          expect((originalRequest[1] as AbortSignal).aborted).toBe(true);
          release(admitted());
          await page.render();
          expect(page.adapters[0].joinRequests).toHaveLength(0);
        }
        read.mockRejectedValue({ status: 0 });
        await page.staff.read();
        await page.render();
        expect(page.staff.$answer()).toBeUndefined();
        expect(page.fixture.nativeElement.textContent).not.toContain(
          'Open video room',
        );
        read.mockResolvedValue(staffAnswer());
        await page.staff.read();
        await page.render();
        expect(page.staff.$problem()).toBeUndefined();
        expect(
          page.fixture.nativeElement.querySelector('sneat-meeting-room'),
        ).toBeNull();
        expect(enter).toHaveBeenCalledTimes(1);
        page.click('Open video room');
        await page.render();
        expect(enter).toHaveBeenCalledTimes(1);
        enter.mockResolvedValue(admitted());
        page.click('Join');
        await page.render();
        expect(enter).toHaveBeenCalledTimes(2);
        expect(enter.mock.calls[1][0].requestID).not.toBe(
          originalRequest[0].requestID,
        );
        page.fixture.destroy();
        TestBed.resetTestingModule();
      }
    },
  );

  it('keeps a loaded active room during a transient board outage', async () => {
    const read = vi.fn().mockResolvedValue(staffAnswer());
    const page = await mount(undefined, read);
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    read.mockRejectedValue({ status: 503 });
    await page.staff.read();
    await page.render();
    expect(page.staff.$answer()).toBeDefined();
    expect(page.staff.$problem()).toBeUndefined();
    expect(page.staff.$connected()).toBe(false);
    expect(
      page.fixture.nativeElement.querySelector('sneat-meeting-room'),
    ).not.toBeNull();
    expect(page.adapters[0].destroyCount).toBe(0);
    expect(page.enter).toHaveBeenCalledTimes(1);
  });

  it('keeps the same show pending deadline across closing and reopening the room', async () => {
    const enter = vi
      .fn()
      .mockResolvedValueOnce({ outcome: 'pending', retryAfter: 2 })
      .mockResolvedValue(admitted());
    const page = await mount(enter);
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    page.click('Back to dashboard');
    await page.render();
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    await vi.advanceTimersByTimeAsync(1000);
    expect(enter).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1100);
    await page.render();
    expect(enter).toHaveBeenCalledTimes(2);
    expect(page.adapters[1].joinRequests).toHaveLength(1);
  });

  it.each(['identity', 'code', 'signout'] as const)(
    'does not carry an old pending deadline across %s changes',
    async (change) => {
      const enter = vi
        .fn()
        .mockResolvedValueOnce({ outcome: 'pending', retryAfter: 60 })
        .mockResolvedValue(admitted());
      const page = await mount(enter);
      page.click('Open video room');
      await page.render();
      page.click('Join');
      await page.render();
      if (change === 'identity') page.user.next('other-staff');
      if (change === 'code')
        page.fixture.componentRef.setInput('code', 'abcdef');
      if (change === 'signout') {
        page.user.next(undefined);
        await page.render();
        page.user.next('staff-user');
      }
      await page.render();
      expect(
        page.fixture.nativeElement.querySelector('sneat-meeting-room'),
      ).toBeNull();
      page.click('Open video room');
      await page.render();
      page.click('Join');
      await page.render();
      expect(enter).toHaveBeenCalledTimes(2);
      expect(page.adapters[1].joinRequests).toHaveLength(1);
      expect(enter.mock.calls[1][0].code).toBe(
        change === 'code' ? 'abcdef' : 'rc8zf4',
      );
    },
  );

  it('discards a closed panel deadline after sign-out and same-account sign-in without rendering between events', async () => {
    const enter = vi
      .fn()
      .mockResolvedValueOnce({ outcome: 'pending', retryAfter: 60 })
      .mockResolvedValue(admitted());
    const page = await mount(enter);
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    page.click('Back to dashboard');
    await page.render();
    page.user.next(undefined);
    page.user.next('staff-user');
    await page.render();
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    expect(enter).toHaveBeenCalledTimes(2);
    expect(page.adapters[1].joinRequests).toHaveLength(1);
  });

  it.each(['pending', 'joined'] as const)(
    'tears down %s entry after sign-out and same-account sign-in without rendering between events',
    async (state) => {
      let release!: (answer: ReturnType<typeof admitted>) => void;
      const enter = vi
        .fn<
          (
            request: RoomAdmissionRequest,
            signal?: AbortSignal,
          ) => Promise<unknown>
        >()
        .mockImplementationOnce(() =>
          state === 'pending'
            ? new Promise((resolve) => {
                release = resolve;
              })
            : Promise.resolve(admitted()),
        )
        .mockResolvedValue(admitted());
      const page = await mount(enter);
      page.click('Open video room');
      await page.render();
      page.click('Join');
      await page.render();
      const abort = enter.mock.calls[0][1] as AbortSignal;
      page.user.next(undefined);
      page.user.next('staff-user');
      await page.render();
      expect(
        page.fixture.nativeElement.querySelector('sneat-meeting-room'),
      ).toBeNull();
      if (state === 'pending') {
        expect(abort.aborted).toBe(true);
        release(admitted());
        await page.render();
        expect(page.adapters[0].joinRequests).toHaveLength(0);
      }
      expect(page.adapters[0].destroyCount).toBe(1);
      expect(enter).toHaveBeenCalledTimes(1);
      page.click('Open video room');
      await page.render();
      expect(enter).toHaveBeenCalledTimes(1);
      page.click('Join');
      await page.render();
      expect(enter).toHaveBeenCalledTimes(2);
      expect(page.adapters[1].joinRequests).toHaveLength(1);
    },
  );

  it('retains a pending deadline and the open room on duplicate auth emissions', async () => {
    const enter = vi
      .fn()
      .mockResolvedValueOnce({ outcome: 'pending', retryAfter: 60 })
      .mockImplementation(async () => admitted());
    const page = await mount(enter);
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    page.user.next('staff-user');
    page.user.next('staff-user');
    await page.render();
    expect(
      page.fixture.nativeElement.querySelector('sneat-meeting-room'),
    ).not.toBeNull();
    expect(page.adapters[0].destroyCount).toBe(0);
    page.click('Back to dashboard');
    await page.render();
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    expect(enter).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(60000);
    await page.render();
    expect(enter).toHaveBeenCalledTimes(2);
    expect(page.adapters[1].joinRequests).toHaveLength(1);
  });

  it('asks for a fresh pass when the shared room reconnects after a lost connection', async () => {
    const page = await mount();
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    const first = page.enter.mock.calls[0][0].requestID;
    page.adapters[0].failConnection('network');
    await page.render();
    await vi.advanceTimersByTimeAsync(3000);
    await page.render();
    expect(page.enter.mock.calls.length).toBeGreaterThan(1);
    expect(page.enter.mock.calls[1][0].requestID).not.toBe(first);
  });

  it.each([
    { outcome: 'refused', reason: 'not_found' },
    { outcome: 'pending', retryAfter: 2 },
  ])('shows $outcome without joining media', async (response) => {
    const page = await mount(vi.fn().mockResolvedValue(response));
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    expect(page.adapters[0].joinRequests).toHaveLength(0);
    expect(page.fixture.nativeElement.textContent).toMatch(
      response.outcome === 'pending' ? /pending/ : /cannot enter/,
    );
    expect(page.enter).toHaveBeenCalledTimes(1);
  });
});
