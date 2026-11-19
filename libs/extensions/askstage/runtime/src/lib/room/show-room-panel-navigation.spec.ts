import { LiveStreamStatus } from '../host/stream-status';
import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { By } from '@angular/platform-browser';
import { IonRouterOutlet } from '@ionic/angular/ion-router-outlet';
import { NavController } from '@ionic/angular/nav-controller';
import { provideIonicAngular } from '@ionic/angular/provide';
import { AlertController } from '@ionic/angular/alert-controller';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/extension-meetingus-ui';
import { FakeMeetingMediaAdapter } from '@sneat/extension-meetingus-ui/testing';
import { BehaviorSubject, map, of } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AudienceBoardService } from '../audience/audience-board.service';
import { ASKSTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { ASKSTAGE_BROADCAST_CONSENT_SOURCE } from '../call-in/broadcast-consent-source';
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
import { VideoStartSource } from '../host/video-start-source';
import { VideoStartPanelComponent } from '../host/video-start-panel.component';
import { ShowRoomPanelComponent } from './show-room-panel.component';

const admitted = () => ({
  outcome: 'admitted',
  token: 'never-display-this-token',
  roomURL: 'https://example.daily.co/show',
  expiresAt: new Date(Date.now() + 60000).toISOString(),
});

beforeEach(() => {
  vi.useRealTimers();
  // JSDOM does not provide frames; Ionic's real transition/stack cleanup
  // requires them. Use real timers in this isolated outlet test file.
  vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) =>
    setTimeout(() => callback(performance.now()), 16),
  );
  vi.stubGlobal('cancelAnimationFrame', clearTimeout);
});
afterEach(() => {
  TestBed.resetTestingModule();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

@Component({
  selector: 'askstage-room-test-outlet',
  imports: [IonRouterOutlet],
  template: '<ion-router-outlet />',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
class TestOutletComponent {}

@Component({
  selector: 'askstage-room-test-away',
  template: '<p>Away from the show</p>',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
class TestAwayComponent {}

async function mount(enter = vi.fn().mockResolvedValue(admitted())) {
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
  const readBoard = async (code: string): Promise<HostBoardAnswer> => ({
    v: 1,
    removedAt: 0,
    header: { code, title: 'Staff show' },
    role: 'host',
    state: 'live',
    submissions: 'open',
    mode: 'poll',
    stampID: 'stamp',
    rev: 1,
    queue: [],
    asOf: new Date().toISOString(),
  });
  TestBed.configureTestingModule({
    imports: [HostDashboardPageComponent, TestOutletComponent],
    providers: [
      provideIonicAngular({ animated: false }),
      provideRouter(
        [
          { path: 'studio/show/:code', component: HostDashboardPageComponent },
          { path: 'away', component: TestAwayComponent },
        ],
        withComponentInputBinding(),
      ),
      {
        provide: VideoStartSource,
        useValue: {
          resolve: async () => ({
            id: 'show',
            spaceID: 'space',
            code: 'rc8zf4',
            state: 'live',
            level: { kind: 'video' },
          }),
          start: vi.fn(),
        },
      },
      { provide: AlertController, useValue: {} },
      { provide: SneatRoomAdmissionSource, useValue: { enter } },
      {
        provide: ASKSTAGE_BROADCAST_CONSENT_SOURCE,
        useValue: { read: async () => ({ consent: 'absent' }) },
      },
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
        HostBoardService,
        LiveStreamStatus,
        { provide: ASKSTAGE_HOST_SOURCE, useValue: { board: readBoard } },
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
  const fixture = TestBed.createComponent(TestOutletComponent);
  async function render() {
    for (let i = 0; i < 4; i++) {
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 16));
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
  const nav = TestBed.inject(NavController);
  async function navigate(path: string, back = false) {
    const navigation = back
      ? nav.navigateBack(path)
      : nav.navigateForward(path);
    for (let i = 0; i < 20; i++) {
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 16));
    }
    await navigation;
    await render();
  }
  await navigate('/studio/show/rc8zf4');
  return { fixture, user, adapters, enter, render, click, navigate };
}

describe('Host dashboard Ionic cached navigation', () => {
  it.each(['pending', 'preview', 'joined'] as const)(
    'releases %s media/admission when Ionic caches the page and returns closed',
    async (state) => {
      let release!: (answer: ReturnType<typeof admitted>) => void;
      const enter = vi.fn<
        (
          request: RoomAdmissionRequest,
          signal?: AbortSignal,
        ) => Promise<unknown>
      >(() =>
        state === 'pending'
          ? new Promise((resolve) => {
              release = resolve;
            })
          : Promise.resolve(admitted()),
      );
      const page = await mount(enter);
      const dashboard = page.fixture.debugElement.query(
        By.directive(HostDashboardPageComponent),
      );
      const video = dashboard.query(By.directive(VideoStartPanelComponent))
        .componentInstance as VideoStartPanelComponent;
      await video.prepare();
      video.$key.set('volatile-stream-key');
      const destroy = vi.spyOn(dashboard.componentInstance, 'ngOnDestroy');
      page.click('Open video room');
      await page.render();
      page.click(state === 'preview' ? 'Check camera' : 'Join');
      await page.render();
      const adapter = page.adapters[0];
      if (state === 'preview') expect(adapter.previewActive).toBe(true);
      if (state === 'joined') expect(adapter.joinRequests).toHaveLength(1);
      const abort = enter.mock.calls[0]?.[1];
      let releasedAtLeave = false;
      dashboard.nativeElement.addEventListener(
        'ionViewDidLeave',
        () => {
          releasedAtLeave =
            (state === 'joined'
              ? adapter.leaveCount === 1 &&
                adapter.connection().status === 'left'
              : adapter.destroyCount === 1) &&
            !adapter.previewActive &&
            (state !== 'pending' || abort?.aborted === true);
        },
        { once: true },
      );
      await page.navigate('/away');
      expect(releasedAtLeave).toBe(true);
      expect(video.$key()).toBe('');
      expect(
        dashboard.query(By.directive(VideoStartPanelComponent)),
      ).toBeNull();
      // This is a real Ionic forward transition: the old page is hidden,
      // cached, and detached from Angular change detection, not destroyed.
      expect(destroy).not.toHaveBeenCalled();
      expect(
        dashboard.nativeElement.classList.contains('ion-page-hidden'),
      ).toBe(true);
      expect(adapter.destroyCount).toBe(1);
      expect(adapter.previewActive).toBe(false);
      expect(
        dashboard.nativeElement.querySelector('sneat-meeting-room'),
      ).toBeNull();
      if (state === 'pending') {
        expect(abort?.aborted).toBe(true);
        release(admitted());
        await page.render();
        expect(adapter.joinRequests).toHaveLength(0);
      }
      await page.navigate('/studio/show/rc8zf4', true);
      expect(
        page.fixture.debugElement.query(
          By.directive(HostDashboardPageComponent),
        ).nativeElement,
      ).toBe(dashboard.nativeElement);
      expect(
        dashboard.nativeElement.querySelector('sneat-meeting-room'),
      ).toBeNull();
      const entries = enter.mock.calls.length;
      page.click('Open video room');
      await page.render();
      expect(enter).toHaveBeenCalledTimes(entries);
      expect(page.adapters).toHaveLength(2);
    },
  );
});
