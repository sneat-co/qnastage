import { LiveStreamStatus } from '../host/stream-status';
import { CALLER_BROADCAST_NOTICE } from '../call-in/caller-broadcast-notice';
import { inject, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { AlertController } from '@ionic/angular/alert-controller';
import { SneatApiService } from '@sneat/api';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/extension-meetingus-ui';
import { FakeMeetingMediaAdapter } from '@sneat/extension-meetingus-ui/testing';
import { BehaviorSubject, map, Observable, of, Subject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AudienceBoardService } from '../audience/audience-board.service';
import { ASKSTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import {
  ASKSTAGE_BROADCAST_CONSENT_SOURCE,
  SneatBroadcastConsentSource,
  type BroadcastConsentSource,
} from '../call-in/broadcast-consent-source';
import {
  ASKSTAGE_CALL_IN_PROMPT_SOURCE,
  type CallInPromptSource,
} from '../call-in/call-in-prompt-source';
import {
  ASKSTAGE_CALL_IN_TURN_SOURCE,
  type CallInTurnSource,
} from '../call-in/call-in-turn-source';
import {
  ASKSTAGE_CALL_IN_CONSENT,
  ASKSTAGE_CALL_IN_SOURCE,
  type CallInOffersPage,
  type CallInSource,
} from '../call-in/call-in-source';
import {
  ASKSTAGE_HOST_BROADCAST_SOURCE,
  ASKSTAGE_HOST_BROADCAST_WORDING,
  type HostBroadcastSource,
} from '../host/host-broadcast-source';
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

describe('private host call-in offer list', () => {
  const pending = {
    questionID: 'q_synthetic',
    requestID: 'private-request-never-rendered',
    state: 'requested' as const,
    eligible: true,
    text: 'A private staff question',
    name: 'Synthetic viewer',
  };

  function source() {
    const offers = vi.fn<CallInSource['offers']>(async () => ({
      offers: [pending],
    }));
    const readPrompt = vi.fn<CallInPromptSource['read']>(async () => ({
      serverTime: new Date().toISOString(),
      stageRev: 0,
      prompt: null,
    }));
    const invite = vi.fn<CallInPromptSource['send']>();
    const readTurn = vi.fn<CallInTurnSource['read']>(async () => ({
      serverTime: new Date().toISOString(),
      stageRev: 0,
      turn: null,
    }));
    const changeTurn = vi.fn<CallInTurnSource['send']>();
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ASKSTAGE_CALL_IN_CONSENT,
          useValue: CALLER_BROADCAST_NOTICE,
        },
        { provide: ASKSTAGE_CALL_IN_SOURCE, useValue: { offers } },
        {
          provide: ASKSTAGE_CALL_IN_PROMPT_SOURCE,
          useValue: { read: readPrompt, send: invite },
        },
        {
          provide: ASKSTAGE_CALL_IN_TURN_SOURCE,
          useValue: { read: readTurn, send: changeTurn },
        },
      ],
    });
    return { offers, readPrompt, invite, readTurn, changeTurn };
  }

  it('offers an explicit invitation for a server-eligible expired first invite only', async () => {
    const { offers, invite, readPrompt } = source();
    offers.mockResolvedValueOnce({
      offers: [
        { ...pending, state: 'prompted' },
        {
          ...pending,
          questionID: 'withdrawn',
          eligible: false,
          text: 'Removed offer',
        },
      ],
    });
    readPrompt.mockResolvedValueOnce({
      serverTime: new Date().toISOString(),
      stageRev: 9,
      prompt: null,
    });
    invite.mockImplementationOnce(
      async (_audience, { questionID, promptID }) => ({
        serverTime: new Date().toISOString(),
        stageRev: 10,
        prompt: {
          questionID,
          promptID,
          expiresAt: new Date(Date.now() + 30000).toISOString(),
          expired: false,
          extended: false,
        },
      }),
    );
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    expect(root.textContent).toContain(pending.text);
    expect(root.textContent).not.toContain('Removed offer');
    const action = [...root.querySelectorAll('ion-button')].find(
      (element) => element.textContent?.trim() === 'Invite to call in',
    );
    const nativeButton = action?.shadowRoot?.querySelector('button');
    expect(
      nativeButton?.getAttribute('aria-label') ??
        action?.getAttribute('aria-label'),
    ).toBe('Invite to call in: Synthetic viewer');
    expect(invite).not.toHaveBeenCalled();
    offers.mockResolvedValueOnce({ offers: [] });
    page.click('Invite to call in');
    await page.render();
    expect(invite).toHaveBeenCalledExactlyOnceWith(
      'host',
      {
        code: 'rc8zf4',
        questionID: pending.questionID,
        promptID: expect.any(String),
        rev: 9,
      },
      expect.any(AbortSignal),
    );
    expect(root.textContent).toContain('Waiting for the invited caller.');
    expect(offers).toHaveBeenCalledTimes(2);
    expect(root.textContent).not.toContain(pending.text);
  });

  it('shows the caller extension from an authoritative private reload', async () => {
    const { invite, readPrompt } = source();
    readPrompt.mockResolvedValueOnce({
      serverTime: new Date().toISOString(),
      stageRev: 10,
      prompt: {
        questionID: pending.questionID,
        promptID: 'private-invite',
        expiresAt: new Date(Date.now() + 30000).toISOString(),
        expired: false,
        extended: true,
      },
    });
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    expect(root.textContent).toContain('The caller asked for more time.');
    expect(root.textContent).not.toContain('private-invite');
    expect(invite).not.toHaveBeenCalled();
  });

  it('keeps authorized Stop and explicit role cleanup after End while retiring live Offers', async () => {
    const { readTurn, changeTurn, readPrompt } = source();
    const serverTime = new Date().toISOString();
    const turn = {
      questionID: pending.questionID,
      promptID: 'private-active-turn',
      endsAt: new Date(Date.now() + 60000).toISOString(),
      expired: false,
    };
    readTurn.mockResolvedValueOnce({ serverTime, stageRev: 2, turn });
    const readBoard = vi.fn().mockResolvedValue(staffAnswer());
    const page = await mount(undefined, readBoard);
    const root: HTMLElement = page.fixture.nativeElement;
    expect(root.textContent).toContain('Stop call-in turn');
    expect(root.querySelector('askstage-host-call-in-offers')).not.toBeNull();
    readBoard.mockResolvedValueOnce({ ...staffAnswer(), state: 'ended' });
    await page.staff.read();
    await page.render();
    expect(root.querySelector('askstage-host-call-in-offers')).toBeNull();
    expect(root.textContent).toContain('Stop call-in turn');
    expect(readPrompt).toHaveBeenCalledTimes(1);
    expect(changeTurn).not.toHaveBeenCalled();
    changeTurn.mockResolvedValueOnce({
      serverTime,
      stageRev: 3,
      turn: null,
      rolesCleanupPending: true,
    });
    page.click('Stop call-in turn');
    await page.render();
    expect(changeTurn).toHaveBeenCalledExactlyOnceWith(
      'stop',
      {
        code: 'rc8zf4',
        questionID: turn.questionID,
        promptID: turn.promptID,
        rev: 2,
      },
      expect.any(AbortSignal),
    );
    expect(root.textContent).toContain('Role cleanup is still pending.');
    expect(root.textContent).not.toMatch(/disconnect|private-active-turn/i);
    readTurn.mockResolvedValueOnce({ serverTime, stageRev: 3, turn: null });
    changeTurn.mockResolvedValueOnce({ serverTime, stageRev: 3, turn: null });
    page.click('Retry role cleanup');
    await page.render();
    expect(changeTurn).toHaveBeenLastCalledWith(
      'stop',
      {
        code: 'rc8zf4',
        questionID: turn.questionID,
        promptID: turn.promptID,
        rev: 3,
      },
      expect.any(AbortSignal),
    );
    expect(root.textContent).toContain('The call-in turn ended.');
    expect(root.textContent).not.toContain('Retry role cleanup');
  });

  it.each([false, true])(
    'requires successful stage readback to discard an off-page pending invitation (initial read failure: %s)',
    async (failed) => {
      const { offers, invite, readPrompt } = source();
      const page = await mount();
      const root: HTMLElement = page.fixture.nativeElement;
      const other = {
        ...pending,
        questionID: 'q_other',
        text: 'Another viewer’s question',
      };
      const otherAction = () =>
        [...root.querySelectorAll('ion-button')].find(
          (element) => element.textContent?.trim() === 'Invite to call in',
        ) as (HTMLElement & { disabled: boolean }) | undefined;
      invite.mockRejectedValueOnce({ status: 0 });
      page.click('Invite to call in');
      await page.render();
      offers.mockResolvedValueOnce({ offers: [other], next: 'q_later' });
      page.click('Refresh offers');
      await page.render();
      expect(root.textContent).toContain(other.text);
      expect(root.textContent).not.toContain(pending.text);
      expect(root.textContent).toContain('Load more');
      expect(root.textContent).toContain('Discard pending retry');
      expect(otherAction()?.disabled).toBe(true);
      expect(invite).toHaveBeenCalledTimes(1);

      if (failed) {
        readPrompt.mockRejectedValueOnce({
          status: 503,
          error: { error: { code: 'unavailable' } },
        });
        page.click('Discard pending retry');
        await page.render();
        expect(root.textContent).toContain('Discard pending retry');
        expect(root.textContent).toContain('not available right now');
        expect(otherAction()?.disabled).toBe(true);
        expect(invite).toHaveBeenCalledTimes(1);
      }

      const beforeDiscard = readPrompt.mock.calls.length;
      page.click('Discard pending retry');
      await page.render();
      expect(readPrompt).toHaveBeenCalledTimes(beforeDiscard + 1);
      expect(readPrompt).toHaveBeenLastCalledWith(
        'host',
        'rc8zf4',
        expect.any(AbortSignal),
      );
      expect(root.textContent).not.toContain('Discard pending retry');
      expect(otherAction()?.disabled).toBe(false);
      expect(invite).toHaveBeenCalledTimes(1);
      invite.mockImplementationOnce(
        async (_audience, { questionID, promptID }) => ({
          serverTime: new Date().toISOString(),
          stageRev: 1,
          prompt: {
            questionID,
            promptID,
            expiresAt: new Date(Date.now() + 30000).toISOString(),
            expired: false,
            extended: false,
          },
        }),
      );
      page.click('Invite to call in');
      await page.render();
      const first = invite.mock.calls[0][1];
      const second = invite.mock.calls[1][1];
      expect(second).toMatchObject({
        code: 'rc8zf4',
        questionID: other.questionID,
        rev: 0,
      });
      expect(second.promptID).not.toBe(first.promptID);
    },
  );

  it('honors a cursor even when the first filtered page is empty', async () => {
    const { offers } = source();
    offers.mockResolvedValueOnce({ offers: [], next: 'q_next' });
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    expect(root.textContent).toContain('No offer on this page.');
    expect(root.textContent).not.toContain('No pending call-in offers.');
    expect(offers).toHaveBeenCalledTimes(1);
    page.click('Load more');
    await page.render();
    expect(offers).toHaveBeenLastCalledWith(
      'rc8zf4',
      'q_next',
      expect.any(AbortSignal),
    );
    expect(root.textContent).toContain(pending.text);
    expect(root.textContent).not.toContain(pending.requestID);
    expect(root.textContent).not.toContain('Load more');
  });

  it('reports an unavailable staff list and does not invent an empty result', async () => {
    const { offers } = source();
    offers.mockRejectedValueOnce({
      status: 503,
      error: { error: { code: 'unavailable' } },
    });
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    const list = root.querySelector('askstage-host-call-in-offers');
    expect(list?.querySelector('[role=alert]')?.textContent).toContain(
      'not available right now',
    );
    expect(list?.textContent).not.toContain('No pending call-in offers.');
    expect(offers).toHaveBeenCalledTimes(1);
  });

  it('replaces a previous host row when a fresh private read omits it', async () => {
    const { offers } = source();
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    const list = root.querySelector('askstage-host-call-in-offers');
    expect(list?.textContent).toContain(pending.text);
    expect(list?.textContent).toContain(pending.name);

    offers.mockResolvedValueOnce({ offers: [] });
    page.click('Refresh offers');
    await page.render();
    expect(offers).toHaveBeenCalledTimes(2);
    expect(offers).toHaveBeenLastCalledWith(
      'rc8zf4',
      undefined,
      expect.any(AbortSignal),
    );
    expect(list?.textContent).not.toContain(pending.text);
    expect(list?.textContent).not.toContain(pending.name);
    expect(list?.textContent).toContain('No pending call-in offers.');
    expect(list?.textContent).not.toContain('Load more');
  });

  it('retires the host list on role downgrade and leaves moderator board access intact', async () => {
    const { offers } = source();
    const readBoard = vi.fn().mockResolvedValue(staffAnswer());
    const page = await mount(undefined, readBoard);
    const root: HTMLElement = page.fixture.nativeElement;
    expect(root.textContent).toContain(pending.text);
    readBoard.mockResolvedValueOnce({ ...staffAnswer(), role: 'moderator' });
    await page.staff.read();
    await page.render();
    expect(root.querySelector('askstage-host-call-in-offers')).toBeNull();
    expect(root.textContent).not.toContain(pending.text);
    expect(page.staff.$answer()?.role).toBe('moderator');
    expect(offers).toHaveBeenCalledTimes(1);
  });

  it('aborts a private list on cached leave and drops its late result', async () => {
    const { offers } = source();
    let resolve!: (page: CallInOffersPage) => void;
    offers.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    const initial = offers.mock.calls[0][2];
    expect(root.textContent).toContain('Loading call-in offers');
    page.fixture.componentInstance.ionViewWillLeave();
    expect(initial.aborted).toBe(true);
    resolve({ offers: [pending] });
    await page.render();
    expect(root.textContent).not.toContain(pending.text);
  });
});

async function mount(
  enter = vi.fn().mockResolvedValue(admitted()),
  readBoard: (code: string) => Promise<HostBoardAnswer> = async (code) => {
    const answer = staffAnswer();
    return { ...answer, header: { ...answer.header, code } };
  },
  ownConsent: BroadcastConsentSource = {
    read: async () => ({ consent: 'absent' }),
    withdraw: vi.fn(),
  },
) {
  const video = {
    resolve: vi.fn().mockResolvedValue({
      id: 'show',
      spaceID: 'space',
      code: 'rc8zf4',
      state: 'live',
      level: { kind: 'video' },
    }),
    start: vi.fn(),
  };
  const user = new BehaviorSubject<string | undefined>('staff-user');
  const adapters: FakeMeetingMediaAdapter[] = [];
  const alert = vi
    .fn<
      (options: Parameters<AlertController['create']>[0]) => Promise<{
        present: () => Promise<void>;
      }>
    >()
    .mockResolvedValue({ present: async () => undefined });
  const endShow = vi.fn().mockResolvedValue({ state: 'ending' });
  const board = {
    $view: signal(undefined),
    $listPaused: signal(false),
    $loading: signal(false),
    open: vi.fn(),
    close: vi.fn(),
    seen: vi.fn(),
  };
  TestBed.configureTestingModule({
    imports: [HostDashboardPageComponent],
    providers: [
      provideRouter([]),
      { provide: VideoStartSource, useValue: video },
      { provide: AlertController, useValue: { create: alert } },
      { provide: SneatRoomAdmissionSource, useValue: { enter } },
      { provide: ASKSTAGE_BROADCAST_CONSENT_SOURCE, useValue: ownConsent },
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
        {
          provide: ASKSTAGE_HOST_SOURCE,
          useValue: { board: readBoard, end: endShow },
        },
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
  async function openEndConfirmation() {
    click('End show');
    await render();
    const calls = alert.mock.calls;
    const action = calls[calls.length - 1]?.[0]?.buttons?.find(
      (button) => typeof button !== 'string' && button.role === 'destructive',
    );
    if (typeof action === 'string' || !action?.handler) {
      throw new Error('Expected the End confirmation button');
    }
    const handler = action.handler;
    return () => handler(undefined);
  }
  await render();
  return {
    fixture,
    video,
    user,
    board,
    endShow,
    adapters,
    enter,
    render,
    click,
    openEndConfirmation,
    staff: fixture.debugElement.injector.get(HostBoardService),
  };
}

describe('private host broadcast consent and stage selection', () => {
  const approved = {
    wording: 'synthetic-v1',
    text: 'Synthetic host consent only.',
  };
  const status = (digit = '1') => ({
    consent: 'absent',
    selected: false,
    wording: approved.wording,
    token: 'hb1-' + digit.repeat(64),
  });
  const http = (status: number, code: string) => ({
    status,
    error: { error: { code, message: 'raw detail must stay private' } },
  });
  const rootOf = (page: Awaited<ReturnType<typeof mount>>) =>
    page.fixture.nativeElement as HTMLElement;

  function stage(configureWording = true) {
    const read = vi.fn<HostBroadcastSource['status']>(async () => status());
    const enter = vi.fn<HostBroadcastSource['enter']>(async () => ({
      consent: 'yes',
      selected: true,
    }));
    TestBed.configureTestingModule({
      providers: [
        {
          provide: ASKSTAGE_HOST_BROADCAST_SOURCE,
          useValue: { status: read, enter },
        },
        ...(configureWording
          ? [{ provide: ASKSTAGE_HOST_BROADCAST_WORDING, useValue: approved }]
          : []),
      ],
    });
    return { read, enter };
  }

  async function confirm(page: Awaited<ReturnType<typeof mount>>) {
    page.click('Review consent and stage selection');
    await page.render();
  }

  it('requires separate explicit review and affirmative click for stage selection, without opening or starting video', async () => {
    const source = stage();
    const page = await mount();
    const root = rootOf(page);
    expect(source.read).toHaveBeenCalledExactlyOnceWith(
      'rc8zf4',
      expect.any(AbortSignal),
    );
    expect(root.textContent).toContain('Video broadcast');
    expect(root.textContent).toContain('You are not selected on the stage.');
    expect(root.textContent).not.toContain(status().token);
    expect(root.textContent).not.toContain(approved.text);
    expect(source.enter).not.toHaveBeenCalled();

    await confirm(page);
    expect(root.textContent).toContain(approved.text);
    page.click('Cancel stage selection');
    await page.render();
    expect(root.textContent).not.toContain(approved.text);
    expect(source.enter).not.toHaveBeenCalled();

    await confirm(page);
    const control = [...root.querySelectorAll('ion-button')].find(
      (el) => el.textContent?.trim() === 'Agree and select me on stage',
    ) as HTMLElement;
    control.click();
    control.click();
    await page.render();
    expect(source.enter).toHaveBeenCalledExactlyOnceWith(
      {
        code: 'rc8zf4',
        wording: approved.wording,
        token: status().token,
        affirmative: true,
      },
      expect.any(AbortSignal),
    );
    expect(root.textContent).toContain('You are selected on the stage.');
    expect(root.textContent).not.toContain(status().token);
    expect(root.querySelector('askstage-show-room-panel')).toBeNull();
    expect(page.enter).not.toHaveBeenCalled();
    expect(page.video.start).not.toHaveBeenCalled();
    expect(source.read).toHaveBeenCalledTimes(1);
  });

  it.each([
    [409, 'host_broadcast_stale'],
    [503, 'unavailable'],
  ] as const)(
    'reconciles %s with GET only and requires a fresh deliberate selection',
    async (statusCode, code) => {
      const source = stage();
      const page = await mount();
      await confirm(page);
      source.enter.mockRejectedValueOnce(http(statusCode, code));
      source.read.mockResolvedValueOnce(status('2'));
      page.click('Agree and select me on stage');
      await page.render();
      expect(source.read).toHaveBeenCalledTimes(2);
      expect(source.enter).toHaveBeenCalledTimes(1);
      expect(rootOf(page).textContent).toContain(
        statusCode === 409
          ? 'The stage changed.'
          : 'We could not confirm your request.',
      );
      expect(rootOf(page).textContent).not.toContain(
        'raw detail must stay private',
      );
      expect(rootOf(page).textContent).not.toContain(
        'Agree and select me on stage',
      );
      await confirm(page);
      page.click('Agree and select me on stage');
      await page.render();
      expect(source.enter.mock.calls.map(([body]) => body.token)).toEqual([
        status().token,
        status('2').token,
      ]);
      expect(page.enter).not.toHaveBeenCalled();
      expect(page.video.start).not.toHaveBeenCalled();
    },
  );

  it.each(['denied', 'not-ready', 'invalid', 'malformed', 'wording'] as const)(
    'withholds affirmative controls on %s stage status while own withdrawal stays available',
    async (condition) => {
      const source = stage();
      if (condition === 'denied')
        source.read.mockRejectedValueOnce(http(403, 'forbidden'));
      if (condition === 'not-ready')
        source.read.mockRejectedValueOnce(
          http(409, 'host_broadcast_not_ready'),
        );
      if (condition === 'invalid')
        source.read.mockRejectedValueOnce(http(409, 'invalid_state'));
      if (condition === 'malformed')
        source.read.mockResolvedValueOnce({
          ...status(),
          token: 'hb1-invalid',
        });
      if (condition === 'wording')
        source.read.mockResolvedValueOnce({
          ...status(),
          wording: 'wrong-version',
        });
      const own = {
        read: vi.fn(async () => ({ consent: 'yes' })),
        withdraw: vi.fn(),
      };
      const page = await mount(undefined, undefined, own);
      const text = rootOf(page).textContent;
      expect(text).not.toContain('Review consent and stage selection');
      expect(text).toContain('Withdraw broadcast consent');
      expect(text).not.toContain('raw detail must stay private');
      expect(source.enter).not.toHaveBeenCalled();
      expect(own.read).toHaveBeenCalledTimes(1);
    },
  );

  it('uses a valid host yes only for withdrawal when the own consent read fails', async () => {
    const source = stage();
    source.read.mockResolvedValue({
      ...status(),
      consent: 'yes',
      selected: true,
    });
    const own = {
      read: vi
        .fn()
        .mockRejectedValueOnce(http(503, 'unavailable'))
        .mockResolvedValue({ consent: 'absent' }),
      withdraw: vi.fn(),
    };
    const page = await mount(undefined, undefined, own);
    const root = rootOf(page);
    expect(root.textContent).toContain('You are selected on the stage.');
    expect(root.textContent).toContain(
      'Could not check your broadcast consent.',
    );
    expect(root.textContent).toContain('Withdraw broadcast consent');
    expect(root.textContent).not.toContain(
      'Broadcast consent is recorded for this show.',
    );
    expect(source.enter).not.toHaveBeenCalled();
    expect(page.enter).not.toHaveBeenCalled();

    page.click('Check broadcast consent');
    await page.render();
    expect(root.textContent).toContain(
      'No broadcast consent is recorded for you on this show.',
    );
    expect(root.textContent).not.toContain('Withdraw broadcast consent');
    expect(own.withdraw).not.toHaveBeenCalled();
  });

  it.each(['absent', 'withdrawn'] as const)(
    'keeps withdrawal reachable when a fresh host yes follows earlier own %s',
    async (priorConsent) => {
      const source = stage();
      const own = {
        read: vi.fn().mockResolvedValue({ consent: priorConsent }),
        withdraw: vi.fn<BroadcastConsentSource['withdraw']>(),
      };
      const page = await mount(undefined, undefined, own);
      const root = rootOf(page);
      const positive = { ...status('2'), consent: 'yes', selected: true };
      expect(root.textContent).not.toContain('Withdraw broadcast consent');

      source.read.mockResolvedValueOnce(positive);
      page.click('Check stage selection');
      await page.render();
      expect(root.textContent).toContain('You are selected on the stage.');
      expect(root.textContent).toContain('Withdraw broadcast consent');
      expect(root.textContent).not.toContain(
        'Broadcast consent is recorded for this show.',
      );
      expect(root.querySelector('askstage-show-room-panel')).toBeNull();
      expect(own.read).toHaveBeenCalledTimes(1);
      expect(page.enter).not.toHaveBeenCalled();
      expect(page.video.start).not.toHaveBeenCalled();

      page.click('Check broadcast consent');
      await page.render();
      expect(root.textContent).not.toContain('Withdraw broadcast consent');
      source.read.mockResolvedValueOnce(positive);
      page.click('Check stage selection');
      await page.render();
      own.withdraw.mockImplementationOnce(async () => ({
        consent: 'withdrawn',
        cleanup: { scope: 'current_call_in', state: 'not_needed' },
      }));
      page.click('Withdraw broadcast consent');
      await page.render();
      expect(own.withdraw).toHaveBeenCalledExactlyOnceWith(
        'rc8zf4',
        expect.any(AbortSignal),
      );
      expect(root.textContent).toContain(
        'Your broadcast consent is withdrawn.',
      );
      expect(root.textContent).not.toContain('You are selected on the stage.');
      expect(root.querySelector('askstage-show-room-panel')).toBeNull();
      expect(source.enter).not.toHaveBeenCalled();
      expect(page.enter).not.toHaveBeenCalled();
      expect(page.video.start).not.toHaveBeenCalled();
    },
  );

  it('retires an already-open backstage room on host yes after a prior withdrawal and own negative', async () => {
    const source = stage();
    const own = {
      read: vi.fn().mockResolvedValue({ consent: 'yes' }),
      withdraw: vi.fn().mockResolvedValue({
        consent: 'withdrawn',
        cleanup: { scope: 'current_call_in', state: 'not_needed' },
      }),
    };
    const page = await mount(undefined, undefined, own);
    const root = rootOf(page);
    page.click('Withdraw broadcast consent');
    await page.render();
    own.read.mockResolvedValue({ consent: 'withdrawn' });
    page.click('Check broadcast consent');
    await page.render();

    page.click('Open video room');
    await page.render();
    const panel = page.fixture.debugElement.query(
      By.directive(ShowRoomPanelComponent),
    );
    const oldEntry = panel.componentInstance.requestEntry();
    page.click('Join');
    await page.render();
    expect(page.enter).toHaveBeenCalledTimes(1);

    source.read.mockResolvedValueOnce({
      ...status('2'),
      consent: 'yes',
      selected: true,
    });
    page.click('Check stage selection');
    await page.render();
    expect(root.textContent).toContain('You are selected on the stage.');
    expect(root.textContent).not.toContain('Open video room');
    expect(root.querySelector('askstage-show-room-panel')).toBeNull();
    expect(page.adapters[0].destroyCount).toBe(1);
    await expect(oldEntry(new AbortController().signal)).rejects.toMatchObject({
      name: 'AbortError',
    });

    page.click('Check broadcast consent');
    await page.render();
    expect(root.textContent).toContain('Open video room');
    expect(root.querySelector('askstage-show-room-panel')).toBeNull();
    page.click('Open video room');
    await page.render();
    expect(root.querySelector('askstage-show-room-panel')).not.toBeNull();
    await expect(oldEntry(new AbortController().signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(page.enter).toHaveBeenCalledTimes(1);
    expect(source.enter).not.toHaveBeenCalled();
    expect(page.video.start).not.toHaveBeenCalled();
  });

  it('keeps newer host yes when an older automatic own negative settles after cached reentry', async () => {
    const source = stage();
    const own = {
      read: vi.fn().mockResolvedValue({ consent: 'yes' }),
      withdraw: vi.fn().mockResolvedValue({
        consent: 'withdrawn',
        cleanup: { scope: 'current_call_in', state: 'not_needed' },
      }),
    };
    const page = await mount(undefined, undefined, own);
    const root = rootOf(page);
    page.click('Withdraw broadcast consent');
    await page.render();
    expect(root.textContent).toContain('Your broadcast consent is withdrawn.');
    page.fixture.componentInstance.ionViewWillLeave();

    let settleOwn!: (answer: unknown) => void;
    own.read.mockReturnValueOnce(
      new Promise((resolve) => {
        settleOwn = resolve;
      }),
    );
    source.read.mockResolvedValueOnce({
      ...status('2'),
      consent: 'yes',
      selected: true,
    });
    page.fixture.componentInstance.ionViewWillEnter();
    await page.render();
    expect(own.read).toHaveBeenCalledTimes(2);
    expect(source.read).toHaveBeenCalledTimes(2);
    expect(own.read.mock.invocationCallOrder[1]).toBeLessThan(
      source.read.mock.invocationCallOrder[1],
    );
    expect(root.textContent).toContain('You are selected on the stage.');
    expect(root.textContent).not.toContain('Open video room');

    settleOwn({ consent: 'withdrawn' });
    await page.render();
    expect(root.textContent).toContain('Retry broadcast withdrawal');
    expect(root.textContent).not.toContain('Open video room');
    expect(root.textContent).not.toContain(
      'Your broadcast consent is withdrawn.',
    );
    expect(root.querySelector('askstage-show-room-panel')).toBeNull();

    own.read.mockResolvedValueOnce({ consent: 'withdrawn' });
    page.click('Check broadcast consent');
    await page.render();
    expect(root.textContent).toContain('Your broadcast consent is withdrawn.');
    expect(root.textContent).not.toContain('Retry broadcast withdrawal');
    expect(root.textContent).toContain('Open video room');
    expect(root.querySelector('askstage-show-room-panel')).toBeNull();
    page.click('Open video room');
    await page.render();
    expect(root.querySelector('askstage-show-room-panel')).not.toBeNull();
    expect(own.withdraw).toHaveBeenCalledTimes(1);
    expect(source.enter).not.toHaveBeenCalled();
    expect(page.enter).not.toHaveBeenCalled();
    expect(page.video.start).not.toHaveBeenCalled();
  });

  it('keeps independent withdrawal on an ended dashboard without approved host wording', async () => {
    const source = stage(false);
    const own = {
      read: vi.fn(async () => ({ consent: 'yes' })),
      withdraw: vi.fn(async () => ({
        consent: 'withdrawn',
        cleanup: { scope: 'current_call_in', state: 'not_needed' },
      })),
    };
    const page = await mount(
      undefined,
      async () => ({ ...staffAnswer(), state: 'ended', submissions: 'closed' }),
      own,
    );
    expect(rootOf(page).textContent).toContain('Withdraw broadcast consent');
    expect(rootOf(page).textContent).not.toContain('Host stage selection');
    expect(source.read).not.toHaveBeenCalled();
    page.click('Withdraw broadcast consent');
    await page.render();
    expect(own.withdraw).toHaveBeenCalledExactlyOnceWith(
      'rc8zf4',
      expect.any(AbortSignal),
    );
    expect(rootOf(page).textContent).toContain(
      'Your broadcast consent is withdrawn.',
    );
    expect(page.enter).not.toHaveBeenCalled();
  });

  it.each(['same scope', 'new account', 'new show'] as const)(
    'preserves unresolved Enter evidence only for the same cached viewer and show (%s)',
    async (resume) => {
      const source = stage();
      let resolve!: (value: unknown) => void;
      source.enter.mockReturnValueOnce(
        new Promise((done) => {
          resolve = done;
        }),
      );
      const own = {
        read: vi.fn().mockResolvedValue({ consent: 'absent' }),
        withdraw: vi.fn().mockResolvedValue({
          consent: 'absent',
          cleanup: { scope: 'current_call_in', state: 'not_needed' },
        }),
      };
      const page = await mount(undefined, undefined, own);
      await confirm(page);
      page.click('Agree and select me on stage');
      await page.render();
      const signal = source.enter.mock.calls[0][1];
      page.fixture.componentInstance.ionViewWillLeave();
      expect(signal.aborted).toBe(true);
      expect(
        rootOf(page).querySelector('askstage-host-broadcast-panel'),
      ).toBeNull();
      resolve({ consent: 'yes', selected: true });
      if (resume === 'new account') page.user.next('different-host');
      if (resume === 'new show')
        page.fixture.componentRef.setInput('code', 'bcdf23');
      own.read.mockRejectedValueOnce(http(503, 'unavailable'));
      page.fixture.componentInstance.ionViewWillEnter();
      await page.render();

      const text = rootOf(page).textContent;
      expect(text).toContain('Could not check your broadcast consent.');
      expect(text).not.toMatch(
        /You are selected on the stage|Broadcast consent is recorded for this show/,
      );
      expect(source.enter).toHaveBeenCalledTimes(1);
      expect(page.enter).not.toHaveBeenCalled();
      expect(page.video.start).not.toHaveBeenCalled();
      if (resume === 'same scope') {
        expect(text).toContain('Withdraw broadcast consent');
        page.click('Withdraw broadcast consent');
        await page.render();
        expect(own.withdraw).toHaveBeenCalledExactlyOnceWith(
          'rc8zf4',
          expect.any(AbortSignal),
        );
        expect(rootOf(page).textContent).toContain(
          'An earlier stage request was unresolved.',
        );
      } else {
        expect(text).not.toContain('Withdraw broadcast consent');
        expect(own.withdraw).not.toHaveBeenCalled();
      }
    },
  );

  it('blocks generic room access from withdrawal intent through unknown and recorded-yes readback', async () => {
    const own = {
      read: vi.fn().mockResolvedValue({ consent: 'yes' }),
      withdraw: vi.fn<BroadcastConsentSource['withdraw']>(),
    };
    let fail!: (error: unknown) => void;
    own.withdraw.mockReturnValueOnce(
      new Promise((_resolve, reject) => {
        fail = reject;
      }),
    );
    const page = await mount(undefined, undefined, own);
    expect(rootOf(page).textContent).toContain('Open video room');

    page.click('Withdraw broadcast consent');
    expect(rootOf(page).textContent).not.toContain('Open video room');
    fail(http(503, 'unavailable'));
    await page.render();
    expect(rootOf(page).textContent).not.toContain('Open video room');
    page.click('Check broadcast consent');
    await page.render();
    expect(rootOf(page).textContent).toContain(
      'Broadcast consent is recorded for this show.',
    );
    expect(rootOf(page).textContent).not.toContain('Open video room');

    own.read.mockResolvedValueOnce({ consent: 'withdrawn' });
    page.click('Check broadcast consent');
    await page.render();
    expect(rootOf(page).textContent).toContain('Open video room');
    expect(rootOf(page).querySelector('askstage-show-room-panel')).toBeNull();
    expect(own.withdraw).toHaveBeenCalledTimes(1);
    expect(page.enter).not.toHaveBeenCalled();
    expect(page.video.start).not.toHaveBeenCalled();
    page.click('Open video room');
    await page.render();
    expect(
      rootOf(page).querySelector('askstage-show-room-panel'),
    ).not.toBeNull();
    expect(page.enter).not.toHaveBeenCalled();
  });

  it('keeps saved cleanup retry actionable after same-show cached reentry', async () => {
    const own = {
      read: vi.fn().mockResolvedValue({ consent: 'yes' }),
      withdraw: vi.fn().mockResolvedValue({
        consent: 'withdrawn',
        cleanup: { scope: 'current_call_in', state: 'pending' },
      }),
    };
    const page = await mount(undefined, undefined, own);
    page.click('Withdraw broadcast consent');
    await page.render();
    expect(rootOf(page).textContent).toContain(
      'Current call-in cleanup is still pending.',
    );

    page.fixture.componentInstance.ionViewWillLeave();
    own.read.mockRejectedValueOnce(http(503, 'unavailable'));
    page.fixture.componentInstance.ionViewWillEnter();
    await page.render();
    expect(rootOf(page).textContent).toContain(
      'Current call-in cleanup is still pending.',
    );
    expect(rootOf(page).textContent).not.toContain(
      'Broadcast consent is recorded for this show.',
    );
    expect(own.withdraw).toHaveBeenCalledTimes(1);
    page.click('Retry broadcast withdrawal');
    expect(own.withdraw).toHaveBeenCalledTimes(2);
  });

  it.each(['absent', 'withdrawn'] as const)(
    'requires a fresh own check after an overlapping withdrawal receipt (%s)',
    async (receipt) => {
      const source = stage();
      let resolve!: (answer: unknown) => void;
      source.enter.mockReturnValueOnce(
        new Promise((done) => {
          resolve = done;
        }),
      );
      const own = {
        read: vi.fn(async () => ({ consent: 'absent' })),
        withdraw: vi.fn<BroadcastConsentSource['withdraw']>(),
      };
      const page = await mount(undefined, undefined, own);
      const root = rootOf(page);
      page.click('Open video room');
      await page.render();
      const oldPanel = page.fixture.debugElement.query(
        By.directive(ShowRoomPanelComponent),
      );
      const oldEntry = oldPanel.componentInstance.requestEntry();
      page.click('Join');
      await page.render();
      expect(page.enter).toHaveBeenCalledTimes(1);
      await confirm(page);
      page.click('Agree and select me on stage');
      await page.render();
      const signal = source.enter.mock.calls[0][1];
      let roomAtWrite: Element | null | undefined;
      let stageAbortedAtWrite = false;
      own.withdraw.mockImplementationOnce(async () => {
        roomAtWrite = root.querySelector('askstage-show-room-panel');
        stageAbortedAtWrite = signal.aborted;
        return {
          consent: receipt,
          cleanup: { scope: 'current_call_in', state: 'not_needed' },
        };
      });

      page.click('Withdraw broadcast consent');
      expect(roomAtWrite).toBeNull();
      expect(stageAbortedAtWrite).toBe(true);
      await page.render();
      expect(page.adapters[0].destroyCount).toBe(1);
      expect(root.textContent).toContain(
        'An earlier stage request was unresolved.',
      );
      expect(root.textContent).not.toContain('Open video room');
      resolve({ consent: 'yes', selected: true });
      await page.render();
      expect(root.textContent).not.toContain('You are selected on the stage.');
      expect(root.querySelector('askstage-show-room-panel')).toBeNull();
      expect(page.enter).toHaveBeenCalledTimes(1);
      expect(source.enter).toHaveBeenCalledTimes(1);
      expect(source.read).toHaveBeenCalledTimes(1);
      expect(root.textContent).not.toContain('Open video room');

      own.read.mockResolvedValueOnce({ consent: 'yes' });
      page.click('Check broadcast consent');
      await page.render();
      expect(root.textContent).toContain(
        'Broadcast consent is recorded for this show.',
      );
      expect(root.textContent).not.toContain('Open video room');
      own.read.mockResolvedValueOnce({ consent: 'withdrawn' });
      page.click('Check broadcast consent');
      await page.render();
      expect(root.textContent).toContain('Open video room');
      expect(root.querySelector('askstage-show-room-panel')).toBeNull();

      page.click('Open video room');
      await page.render();
      await expect(
        oldEntry(new AbortController().signal),
      ).rejects.toMatchObject({
        name: 'AbortError',
      });
      expect(page.enter).toHaveBeenCalledTimes(1);
      page.click('Join');
      await page.render();
      expect(page.enter).toHaveBeenCalledTimes(2);
      expect(source.enter).toHaveBeenCalledTimes(1);
      expect(page.video.start).not.toHaveBeenCalled();
    },
  );

  it('aborts in-flight generic room admission before the independent own withdrawal', async () => {
    let resolve!: (value: ReturnType<typeof admitted>) => void;
    const enter = vi.fn<
      (body: RoomAdmissionRequest, signal: AbortSignal) => Promise<unknown>
    >(
      () =>
        new Promise((done) => {
          resolve = done;
        }),
    );
    const own = {
      read: vi.fn(async () => ({ consent: 'yes' })),
      withdraw: vi.fn<BroadcastConsentSource['withdraw']>(),
    };
    const page = await mount(enter, undefined, own);
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    const admission = enter.mock.calls[0][1];
    let abortedAtWrite = false;
    own.withdraw.mockImplementationOnce(async () => {
      abortedAtWrite = admission.aborted;
      return {
        consent: 'withdrawn',
        cleanup: { scope: 'current_call_in', state: 'not_needed' },
      };
    });
    page.click('Withdraw broadcast consent');
    expect(abortedAtWrite).toBe(true);
    resolve(admitted());
    await page.render();
    expect(rootOf(page).querySelector('askstage-show-room-panel')).toBeNull();
    expect(
      page.adapters.flatMap((adapter) => adapter.joinRequests),
    ).toHaveLength(0);
    expect(enter).toHaveBeenCalledTimes(1);
    expect(page.video.start).not.toHaveBeenCalled();
  });

  it('honors the pending backstage retry deadline after rotating the withdrawn room', async () => {
    const enter = vi
      .fn()
      .mockResolvedValueOnce({ outcome: 'pending', retryAfter: 10 })
      .mockResolvedValue(admitted());
    const own = {
      read: async () => ({ consent: 'yes' }),
      withdraw: async () => ({
        consent: 'withdrawn',
        cleanup: { scope: 'current_call_in', state: 'not_needed' },
      }),
    };
    const page = await mount(enter, undefined, own);
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    expect(enter).toHaveBeenCalledTimes(1);
    page.click('Withdraw broadcast consent');
    await page.render();
    page.click('Open video room');
    await page.render();
    page.click('Join');
    await page.render();
    expect(enter).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(9000);
    expect(enter).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1000);
    await page.render();
    expect(enter).toHaveBeenCalledTimes(2);
  });

  it('links refused staff access to the audience without issuing private host dashboard requests', async () => {
    const source = stage();
    const own = { read: vi.fn(), withdraw: vi.fn() };
    const page = await mount(
      undefined,
      async () => {
        throw http(403, 'forbidden');
      },
      own,
    );
    const root = rootOf(page);
    expect(root.textContent).toContain("You are not on this show's team");
    const audience = [...root.querySelectorAll('ion-button')].find(
      (button) => button.textContent?.trim() === 'Open the audience page',
    );
    expect(
      audience?.getAttribute('href') ??
        audience?.shadowRoot?.querySelector('a')?.getAttribute('href'),
    ).toBe('/show/rc8zf4');
    expect(source.read).not.toHaveBeenCalled();
    expect(own.read).not.toHaveBeenCalled();
    expect(page.board.open).not.toHaveBeenCalled();
  });

  it('aborts a token-waiting own withdrawal synchronously on account change', async () => {
    const token = new Subject<void>();
    const dispatch = vi.fn();
    const subscribed = vi.fn();
    const detached = vi.fn();
    const post = vi.fn(
      () =>
        new Observable((subscriber) => {
          subscribed();
          const auth = token.subscribe(() => {
            dispatch();
            subscriber.next({
              consent: 'withdrawn',
              cleanup: { scope: 'current_call_in', state: 'complete' },
            });
            subscriber.complete();
          });
          return () => {
            auth.unsubscribe();
            detached();
          };
        }),
    );
    TestBed.configureTestingModule({
      providers: [
        {
          provide: SneatApiService,
          useValue: { get: () => of({ consent: 'yes' }), post },
        },
      ],
    });
    TestBed.overrideProvider(ASKSTAGE_BROADCAST_CONSENT_SOURCE, {
      useFactory: () => inject(SneatBroadcastConsentSource),
    });
    const page = await mount();
    page.click('Withdraw broadcast consent');
    expect(subscribed).toHaveBeenCalledTimes(1);
    page.user.next('another-host');
    expect(detached).toHaveBeenCalledTimes(1);
    token.next();
    expect(dispatch).not.toHaveBeenCalled();
    await page.render();
    expect(rootOf(page).textContent).not.toContain(
      'Your broadcast consent is withdrawn.',
    );
  });

  it.each(['role', 'show', 'leave'] as const)(
    'discards a delayed host stage read on %s change',
    async (change) => {
      const source = stage();
      let resolve!: (value: unknown) => void;
      source.read.mockReturnValueOnce(
        new Promise((done) => {
          resolve = done;
        }),
      );
      const readBoard = vi.fn(
        async (code: string): Promise<HostBoardAnswer> => {
          const answer = staffAnswer();
          return { ...answer, header: { ...answer.header, code } };
        },
      );
      const page = await mount(undefined, readBoard);
      const original = source.read.mock.calls[0][1];
      if (change === 'role') {
        readBoard.mockResolvedValueOnce({
          ...staffAnswer(),
          role: 'moderator',
        });
        await page.staff.read();
      } else if (change === 'show') {
        page.fixture.componentRef.setInput('code', 'bcdf23');
      } else {
        page.fixture.componentInstance.ionViewWillLeave();
      }
      await page.render();
      expect(original.aborted).toBe(true);
      resolve({ ...status(), consent: 'yes', selected: true });
      await page.render();
      expect(rootOf(page).textContent).not.toContain(
        'You are selected on the stage.',
      );
      expect(source.enter).not.toHaveBeenCalled();
    },
  );
});

describe('Host dashboard shared video room', () => {
  it('keeps a captured End confirmation tied to its original show', async () => {
    const page = await mount();
    const confirm = await page.openEndConfirmation();

    page.fixture.componentRef.setInput('code', 'abcdef');
    await page.render();
    expect(page.staff.$answer()?.header.code).toBe('abcdef');
    confirm();
    expect(page.endShow).not.toHaveBeenCalled();

    const confirmCurrent = await page.openEndConfirmation();
    confirmCurrent();
    expect(page.endShow).toHaveBeenCalledExactlyOnceWith({
      code: 'abcdef',
      requestID: expect.any(String),
    });
  });

  it.each([401, 403, 404])(
    'keeps a captured End confirmation invalid after staff denial %s and recovery',
    async (status) => {
      const readBoard = vi.fn().mockResolvedValue(staffAnswer());
      const page = await mount(undefined, readBoard);
      const confirm = await page.openEndConfirmation();

      readBoard.mockRejectedValueOnce({ status });
      await page.staff.read();
      expect(page.staff.$answer()).toBeUndefined();
      await page.staff.read();
      expect(page.staff.$answer()?.role).toBe('host');
      confirm();
      expect(page.endShow).not.toHaveBeenCalled();

      const confirmCurrent = await page.openEndConfirmation();
      confirmCurrent();
      expect(page.endShow).toHaveBeenCalledTimes(1);
    },
  );

  it('keeps a captured End confirmation invalid after a moderator downgrade and host recovery', async () => {
    const readBoard = vi.fn().mockResolvedValue(staffAnswer());
    const page = await mount(undefined, readBoard);
    const confirm = await page.openEndConfirmation();

    readBoard.mockResolvedValueOnce({ ...staffAnswer(), role: 'moderator' });
    await page.staff.read();
    expect(page.staff.$answer()?.role).toBe('moderator');
    confirm();
    expect.soft(page.endShow).not.toHaveBeenCalled();

    await page.staff.read();
    expect(page.staff.$answer()?.role).toBe('host');
    confirm();
    expect(page.endShow).not.toHaveBeenCalled();
  });

  it('allows a captured End confirmation after same-role reads and recovery from a transient outage', async () => {
    const readBoard = vi.fn().mockResolvedValue(staffAnswer());
    const page = await mount(undefined, readBoard);
    const confirm = await page.openEndConfirmation();

    await page.staff.read();
    readBoard.mockRejectedValueOnce({ status: 503 });
    await page.staff.read();
    expect(page.staff.$answer()?.role).toBe('host');
    expect(page.staff.$connected()).toBe(false);
    confirm();
    expect(page.endShow).not.toHaveBeenCalled();
    await page.staff.read();
    expect(page.staff.$connected()).toBe(true);
    confirm();
    expect(page.endShow).toHaveBeenCalledExactlyOnceWith({
      code: 'rc8zf4',
      requestID: expect.any(String),
    });
  });

  it.each(['show', 'staff account', 'staff denial'] as const)(
    'refuses an old Join callback and its pending pass before rendering a new %s',
    async (change) => {
      let resolveEntry!: (answer: ReturnType<typeof admitted>) => void;
      const enter = vi
        .fn()
        .mockImplementationOnce(
          () =>
            new Promise<ReturnType<typeof admitted>>((resolve) => {
              resolveEntry = resolve;
            }),
        )
        .mockResolvedValue(admitted());
      const readBoard = vi.fn().mockResolvedValue(staffAnswer());
      const page = await mount(enter, readBoard);
      page.click('Open video room');
      await page.render();
      const panel = page.fixture.debugElement.query(
        By.directive(ShowRoomPanelComponent),
      );
      const entry = panel.injector.get(ShowRoomPanelComponent).requestEntry();
      const signal = new AbortController().signal;
      const pending = entry(signal);
      expect(enter).toHaveBeenCalledTimes(1);

      if (change === 'show') {
        page.fixture.componentRef.setInput('code', 'abcdef');
      } else if (change === 'staff account') {
        page.user.next('other-staff');
      } else {
        readBoard.mockRejectedValueOnce({ status: 403 });
        await page.staff.read();
      }

      // The original panel and signal are still live. The admission callback
      // must enforce the current scope without depending on child teardown.
      expect(signal.aborted).toBe(false);
      expect(
        page.fixture.nativeElement.querySelector('askstage-show-room-panel'),
      ).toBe(panel.nativeElement);
      const stale = entry(signal);
      resolveEntry(admitted());
      const [latePass, lateJoin] = await Promise.allSettled([pending, stale]);
      expect.soft(latePass).toMatchObject({
        status: 'rejected',
        reason: { name: 'AbortError' },
      });
      expect.soft(lateJoin).toMatchObject({
        status: 'rejected',
        reason: { name: 'AbortError' },
      });
      expect(enter).toHaveBeenCalledTimes(1);
    },
  );

  it('keeps a pending pass and captured Join invalid after staff recovery and a fresh Open', async () => {
    let resolveEntry!: (answer: ReturnType<typeof admitted>) => void;
    const enter = vi
      .fn()
      .mockImplementationOnce(
        () =>
          new Promise<ReturnType<typeof admitted>>((resolve) => {
            resolveEntry = resolve;
          }),
      )
      .mockResolvedValue(admitted());
    const readBoard = vi.fn().mockResolvedValue(staffAnswer());
    const page = await mount(enter, readBoard);
    page.click('Open video room');
    await page.render();
    const panel = page.fixture.debugElement.query(
      By.directive(ShowRoomPanelComponent),
    );
    const entry = panel.injector.get(ShowRoomPanelComponent).requestEntry();
    const signal = new AbortController().signal;
    const pending = entry(signal);
    expect(enter).toHaveBeenCalledTimes(1);

    readBoard.mockRejectedValueOnce({ status: 403 });
    await page.staff.read();
    expect(page.staff.$answer()).toBeUndefined();
    await page.staff.read();
    expect(page.staff.$answer()?.role).toBe('host');
    await page.render();
    expect(readBoard).toHaveBeenCalledTimes(3);
    expect(page.board.open).toHaveBeenCalledTimes(1);
    expect(
      page.fixture.nativeElement.querySelector('askstage-show-room-panel'),
    ).toBeNull();
    page.click('Open video room');
    await page.render();
    expect(signal.aborted).toBe(false);

    const stale = entry(signal);
    resolveEntry(admitted());
    const [latePass, lateJoin] = await Promise.allSettled([pending, stale]);
    expect.soft(latePass).toMatchObject({
      status: 'rejected',
      reason: { name: 'AbortError' },
    });
    expect.soft(lateJoin).toMatchObject({
      status: 'rejected',
      reason: { name: 'AbortError' },
    });
    expect(enter).toHaveBeenCalledTimes(1);

    page.click('Join');
    await page.render();
    expect(enter).toHaveBeenCalledTimes(2);
    expect(page.adapters[1].joinRequests).toHaveLength(1);
  });

  it.each(['show', 'staff account'] as const)(
    'requires a fresh staff read before opening the room after the %s changes',
    async (change) => {
      let resolveInitial!: (answer: HostBoardAnswer) => void;
      let resolveEarlier!: (answer: HostBoardAnswer) => void;
      let resolveCurrent!: (answer: HostBoardAnswer) => void;
      const initial = new Promise<HostBoardAnswer>((resolve) => {
        resolveInitial = resolve;
      });
      const current = new Promise<HostBoardAnswer>((resolve) => {
        resolveCurrent = resolve;
      });
      const earlier = new Promise<HostBoardAnswer>((resolve) => {
        resolveEarlier = resolve;
      });
      const readBoard = vi
        .fn()
        .mockReturnValueOnce(initial)
        .mockReturnValueOnce(earlier)
        .mockReturnValue(current);
      const page = await mount(undefined, readBoard);
      const dashboard: HTMLElement = page.fixture.nativeElement;
      expect(dashboard.textContent).not.toContain('Open video room');

      resolveInitial(staffAnswer());
      await page.render();
      page.click('Open video room');
      await page.render();
      expect(dashboard.querySelector('sneat-meeting-room')).not.toBeNull();
      expect(page.enter).not.toHaveBeenCalled();

      const earlierRead = page.staff.read();
      const code = change === 'show' ? 'abcdef' : 'rc8zf4';
      if (change === 'show') page.fixture.componentRef.setInput('code', code);
      else {
        page.user.next('other-staff');
        // Settle the old read before the fixture runs the rekey effect.
        resolveEarlier(staffAnswer());
        await earlierRead;
        expect(readBoard).toHaveBeenCalledTimes(2);
        expect(page.board.seen).toHaveBeenCalledTimes(1);
      }
      await page.render();
      expect(dashboard.querySelector('sneat-meeting-room')).toBeNull();
      expect(dashboard.textContent).not.toContain('Open video room');
      expect(readBoard.mock.calls).toEqual([['rc8zf4'], ['rc8zf4'], [code]]);
      expect(page.staff.$answer()).toBeUndefined();

      if (change === 'show') {
        resolveEarlier(staffAnswer());
        await earlierRead;
        await page.render();
      }
      expect(page.staff.$answer()).toBeUndefined();
      expect(page.board.seen).toHaveBeenCalledTimes(1);
      expect(dashboard.textContent).not.toContain('Open video room');

      const answer = staffAnswer();
      resolveCurrent({ ...answer, header: { ...answer.header, code } });
      await page.render();
      expect(dashboard.querySelector('sneat-meeting-room')).toBeNull();
      page.click('Open video room');
      await page.render();
      expect(page.enter).not.toHaveBeenCalled();
      page.click('Join');
      await page.render();
      expect(page.enter).toHaveBeenCalledExactlyOnceWith(
        { code, requestID: expect.any(String) },
        expect.any(AbortSignal),
      );
    },
  );

  it('ignores an earlier staff response when the show changes and returns before render', async () => {
    let resolveEarlier!: (answer: HostBoardAnswer) => void;
    let resolveCurrent!: (answer: HostBoardAnswer) => void;
    const earlier = new Promise<HostBoardAnswer>((resolve) => {
      resolveEarlier = resolve;
    });
    const current = new Promise<HostBoardAnswer>((resolve) => {
      resolveCurrent = resolve;
    });
    const readBoard = vi
      .fn()
      .mockResolvedValueOnce(staffAnswer())
      .mockReturnValueOnce(earlier)
      .mockReturnValue(current);
    const page = await mount(undefined, readBoard);
    const dashboard: HTMLElement = page.fixture.nativeElement;
    expect(dashboard.textContent).toContain('Open video room');
    expect(page.board.seen).toHaveBeenCalledTimes(1);

    const earlierRead = page.staff.read();
    page.fixture.componentRef.setInput('code', 'abcdef');
    page.fixture.componentRef.setInput('code', 'rc8zf4');
    resolveEarlier(staffAnswer());
    await earlierRead;
    // The previous read settled before Angular started the replacement.
    expect(readBoard).toHaveBeenCalledTimes(2);
    expect(page.board.seen).toHaveBeenCalledTimes(1);
    expect(page.board.open).toHaveBeenCalledTimes(1);

    await page.render();
    expect(readBoard.mock.calls).toEqual([['rc8zf4'], ['rc8zf4'], ['rc8zf4']]);
    expect(dashboard.textContent).not.toContain('Open video room');
    expect(page.board.seen).toHaveBeenCalledTimes(1);

    resolveCurrent(staffAnswer());
    await page.render();
    expect(page.board.open).toHaveBeenCalledTimes(2);
    expect(page.board.seen).toHaveBeenCalledTimes(2);
    page.click('Open video room');
    await page.render();
    expect(dashboard.querySelector('sneat-meeting-room')).not.toBeNull();
    expect(page.enter).not.toHaveBeenCalled();
  });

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

describe('Host dashboard video Start authority lifetime', () => {
  it('preserves setup and a dispatched request across unchanged board polls', async () => {
    const page = await mount();
    const panel = () =>
      page.fixture.debugElement.query(By.directive(VideoStartPanelComponent))
        ?.componentInstance as VideoStartPanelComponent | undefined;
    const initial = panel();
    if (!initial) throw new Error('Expected video setup');
    await initial.prepare();
    initial.$url.set('rtmps://example.test/live');
    initial.$key.set('secret-key');
    await page.staff.read();
    await page.render();
    expect(panel()).toBe(initial);
    expect(initial.$key()).toBe('secret-key');
    let finish!: (value: unknown) => void;
    page.video.start.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    const started = initial.start();
    await page.render();
    await page.staff.read();
    await page.render();
    expect(panel()).toBe(initial);
    expect(page.video.start).toHaveBeenCalledOnce();
    expect(page.video.start.mock.calls[0][2].aborted).toBe(false);
    finish({ id: 'show', spaceID: 'space', code: 'rc8zf4', state: 'live' });
    await started;
    expect(initial.$key()).toBe('');
  });
  it('destroys setup when identity changes and when leaving the cached page', async () => {
    const page = await mount();
    const first = page.fixture.debugElement.query(
      By.directive(VideoStartPanelComponent),
    ).componentInstance as VideoStartPanelComponent;
    await first.prepare();
    first.$key.set('secret-key');
    page.user.next('other-staff');
    await page.render();
    expect(first.$key()).toBe('');
    const second = page.fixture.debugElement.query(
      By.directive(VideoStartPanelComponent),
    ).componentInstance as VideoStartPanelComponent;
    expect(second).not.toBe(first);
    await second.prepare();
    second.$key.set('other-secret');
    page.fixture.componentInstance.ionViewWillLeave();
    expect(second.$key()).toBe('');
    expect(
      page.fixture.debugElement.query(By.directive(VideoStartPanelComponent)),
    ).toBeNull();
  });
  it('removes setup on role loss', async () => {
    let answer = staffAnswer();
    const page = await mount(undefined, async () => answer);
    const panel = page.fixture.debugElement.query(
      By.directive(VideoStartPanelComponent),
    ).componentInstance as VideoStartPanelComponent;
    await panel.prepare();
    panel.$key.set('secret-key');
    answer = { ...answer, role: 'moderator' };
    await page.staff.read();
    await page.render();
    expect(panel.$key()).toBe('');
    expect(
      page.fixture.debugElement.query(By.directive(VideoStartPanelComponent)),
    ).toBeNull();
  });
});
