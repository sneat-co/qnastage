import type { PublicShowAnswer } from '../public/public-page-api';
import { AudienceBoardService } from './audience-board.service';
import { OnStreamSource, OwnCaption } from '../captions/caption-source';
import {
  QNASTAGE_PARTICIPANT_CLIPS,
  ParticipantClipApi,
} from './participant-clip-api';
import { ParticipantClipComponent } from './participant-clip.component';
import { CALLER_BROADCAST_NOTICE } from '../call-in/caller-broadcast-notice';
// Component-level tests of the audience page (Claude review M4, B1): the real
// AudiencePageComponent, AudienceBoardService, BoardSync and LivePoller,
// rendered to the DOM, against a fake source. Privacy is checked on the
// rendered text: no hidden question's text OR name, in any section,
// "Your questions" included, once the page was given the hide's removedAt.

import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { provideRouter, Router } from '@angular/router';
import { BehaviorSubject, map, of } from 'rxjs';
import { SneatApiService } from '@sneat/api';
import { QNASTAGE_TEST_QUESTION_BOOSTS } from './question-boost.component';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FollowUpSource } from '../follow-up/follow-up-source';
import { QNASTAGE_APP_HOME } from '../app-home';
import type {
  BoardEntry,
  ListAnswer,
  LiveAnswer,
  PageAnswer,
  StampAnswer,
} from '../board/board-answers';
import { QNASTAGE_SUPPORT_EMAIL } from '../report/report-link';
import {
  QNASTAGE_BROADCAST_CONSENT_SOURCE,
  type BroadcastConsentSource,
} from '../call-in/broadcast-consent-source';
import {
  QNASTAGE_CALL_IN_PROMPT_SOURCE,
  type CallInPromptSource,
} from '../call-in/call-in-prompt-source';
import {
  QNASTAGE_CALL_IN_TURN_SOURCE,
  type CallInTurnAnswer,
  type CallInTurnSource,
} from '../call-in/call-in-turn-source';
import { SneatRoomAdmissionSource } from '../room/room-admission-source';
import { ShowRoomPanelComponent } from '../room/show-room-panel.component';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/extension-meetingus-ui';
import { FakeMeetingMediaAdapter } from '@sneat/extension-meetingus-ui/testing';
import {
  QNASTAGE_CALL_IN_CONSENT,
  QNASTAGE_CALL_IN_SOURCE,
  type CallInSource,
  type CallInStatus,
} from '../call-in/call-in-source';
import { TabDraftStore } from '../preshow/preshow';
import {
  QNASTAGE_TAB_DRAFTS,
  type PreShowFields,
} from '../preshow/preshow-source';
import { AudiencePageComponent } from './audience-page.component';
import {
  QNASTAGE_AUDIENCE_SOURCE,
  QNASTAGE_AUDIENCE_VIEWER,
  type AudienceSource,
  type MyQuestionsAnswer,
  type StampDelivery,
  type SubmitQuestionBody,
  type WithdrawBody,
} from './audience-source';

/** A tiny server: versions, approvals, hides, and the viewer's own question. */
class Server {
  v = 0;
  removedAt = 0;
  entries: BoardEntry[] = [];
  /** list snapshots by version, for stale cached copies. */
  readonly history = new Map<number, ListAnswer>();
  mineStatus:
    'none' | 'pending' | 'approved' | 'hidden' | 'withdrawn' | 'rejected' =
    'none';
  readonly withdrawals: WithdrawBody[] = [];
  /** What withdraw_question answers for a waiting question (#15). */
  withdrawAnswer = 'withdrawn' as const;
  myQuestionsCalls = 0;
  mineText = '';
  readonly submits: SubmitQuestionBody[] = [];
  stamp?: (s: StampAnswer, d: StampDelivery) => void;
  liveExtra: Partial<LiveAnswer> & { preShow?: PreShowFields } = {};
  readonly lists: { v: number; resolve: (a: ListAnswer) => void }[] = [];

  constructor() {
    this.snapshot();
  }

  private snapshot(): void {
    this.history.set(this.v, {
      v: this.v,
      removedAt: this.removedAt,
      entries: this.entries.filter((e) => !e.hidden).map((e) => ({ ...e })),
      pageChangedAt: {},
    });
  }

  bump(strip = false): StampAnswer {
    this.v++;
    if (strip) this.removedAt = this.v;
    this.snapshot();
    return {
      v: this.v,
      removedAt: this.removedAt,
      state: 'live',
      submissions: 'open',
      mode: 'listen',
    };
  }

  approve(id: string, text: string, name: string): StampAnswer {
    this.entries.push({ id, n: this.entries.length + 1, text, name });
    return this.bump();
  }

  hide(id: string): StampAnswer {
    this.entries = this.entries.map((e) =>
      e.id === id ? { id: e.id, n: e.n, hidden: true } : e,
    );
    return this.bump(true);
  }

  source(): AudienceSource {
    const live: LiveAnswer = {
      v: 0,
      removedAt: 0,
      header: { code: 'k7f2xm', title: 'Test show' },
      state: 'live',
      submissions: 'open',
      mode: 'listen',
      stampID: 'st1',
      counts: {},
      asOf: new Date().toISOString(),
      pollSeconds: 5,
    };
    return {
      board: () => ({
        // Only the first counts answer arrives; the stamp carries the rest.
        live: (() => {
          let first = true;
          return () =>
            first
              ? ((first = false),
                Promise.resolve({ ...live, ...this.liveExtra }))
              : new Promise<LiveAnswer>(() => undefined);
        })(),
        list: (v: number) =>
          new Promise<ListAnswer>((resolve) => this.lists.push({ v, resolve })),
        page: () => new Promise<PageAnswer>(() => undefined),
      }),
      watchStamp: (_id, onStamp) => {
        this.stamp = onStamp;
        return () => undefined;
      },
      submitQuestion: async (body) => {
        this.submits.push(body);
        this.mineStatus = 'pending';
        this.mineText = body.text;
        return { id: 'mine' };
      },
      vote: async () => ({ voted: true }),
      withdrawQuestion: async (body) => {
        this.withdrawals.push(body);
        if (this.mineStatus === 'pending')
          this.mineStatus = this.withdrawAnswer;
        return {
          status: this.mineStatus === 'none' ? 'withdrawn' : this.mineStatus,
        };
      },
      myQuestions: async (): Promise<MyQuestionsAnswer> =>
        (this.myQuestionsCalls++, this.mineStatus === 'none')
          ? { questions: [] }
          : {
              questions: [
                {
                  id: 'mine',
                  status: this.mineStatus,
                  ...(this.mineStatus === 'pending'
                    ? { text: this.mineText }
                    : {}),
                },
              ],
            },
    };
  }
}

let server: Server;
let user: BehaviorSubject<string | undefined>;
let drafts: TabDraftStore;
let tab: Map<string, string>;
const consentRead = vi.fn<BroadcastConsentSource['read']>();
const consentWithdraw = vi.fn<BroadcastConsentSource['withdraw']>();

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, resolve, reject };
}

async function mount() {
  const fixture = TestBed.createComponent(AudiencePageComponent);
  fixture.componentRef.setInput('code', 'k7f2xm');
  const render = async (ms = 0) => {
    await vi.advanceTimersByTimeAsync(ms);
    fixture.detectChanges();
    // Effects run after change detection; their timers need a tick to fire.
    await vi.advanceTimersByTimeAsync(1);
    fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(1);
    fixture.detectChanges();
    return (fixture.nativeElement as HTMLElement).textContent ?? '';
  };
  await render(50);
  return { fixture, render };
}

/** Sets up the page's injector; a second call after a reset is a page reload. */
function configure(source: AudienceSource = server.source()) {
  TestBed.configureTestingModule({
    imports: [AudiencePageComponent],
    providers: [
      provideRouter([]),
      { provide: QNASTAGE_AUDIENCE_SOURCE, useValue: source },
      // The page's caption reads never reach the network (vitest.setup.ts).
      { provide: OnStreamSource, useValue: { lines: async () => [] } },
      {
        provide: OwnCaption,
        useValue: {
          get: () => Promise.reject(new Error('no caption in this spec')),
          forget: () => undefined,
        },
      },
      { provide: QNASTAGE_TAB_DRAFTS, useValue: drafts },
      {
        provide: QNASTAGE_BROADCAST_CONSENT_SOURCE,
        useValue: { read: consentRead, withdraw: consentWithdraw },
      },
      {
        provide: QNASTAGE_AUDIENCE_VIEWER,
        useValue: {
          signedIn: user.pipe(map((u) => !!u)),
          userID: user,
          fullAccountID: user,
          displayName: of('Viewer'),
        },
      },
    ],
  });
}

beforeEach(() => {
  vi.useFakeTimers();
  consentRead.mockReset().mockResolvedValue({ consent: 'yes' });
  consentWithdraw.mockReset();
  sessionStorage.clear();
  server = new Server();
  tab = new Map();
  drafts = new TabDraftStore({
    getItem: (k) => tab.get(k) ?? null,
    setItem: (k, v) => void tab.set(k, v),
    removeItem: (k) => void tab.delete(k),
  });
  user = new BehaviorSubject<string | undefined>('u1');
  configure();
});

afterEach(() => {
  TestBed.resetTestingModule();
  sessionStorage.clear();
  vi.useRealTimers();
});

/** The page as the tests drive it. */
type Page = {
  $text: { set(s: string): void };
  $name: { set(s: string): void };
  send(): Promise<void>;
  askWithdraw(id: string): void;
  withdraw(q: { id: string; withdrawable: boolean }): Promise<void>;
  $mine(): { id: string; withdrawable: boolean }[];
};

/** An AskStage refusal as Angular's HttpClient delivers it (goldens error_*.json). */
function refusal(
  status: number,
  code: string,
  retryAfter?: string,
): HttpErrorResponse {
  return new HttpErrorResponse({
    status,
    error: { error: { code, message: 'server wording, never shown' } },
    headers: retryAfter
      ? new HttpHeaders({ 'Retry-After': retryAfter })
      : new HttpHeaders(),
  });
}

describe('private audience call-in Offer', () => {
  const { wording, text: copy } = CALLER_BROADCAST_NOTICE;
  const sample: CallInStatus = {
    questionID: 'mine',
    requestID: 'stored-offer',
    state: 'requested',
    eligible: true,
  };

  function callIn(approved = true) {
    let saved: CallInStatus | null = null;
    const own = vi.fn<CallInSource['own']>(async () => ({
      callIn: saved,
    }));
    const offer = vi.fn<CallInSource['offer']>(async (body) => {
      saved = { ...sample, requestID: body.requestID };
      return saved;
    });
    const save = (status: CallInStatus) => {
      saved = status;
    };
    const readPrompt = vi.fn<CallInPromptSource['read']>(async () => ({
      serverTime: new Date().toISOString(),
      stageRev: 0,
      prompt: null,
    }));
    const extend = vi.fn<CallInPromptSource['send']>();
    const readTurn = vi.fn<CallInTurnSource['read']>(async () => ({
      serverTime: new Date().toISOString(),
      stageRev: 0,
      turn: null,
    }));
    const changeTurn = vi.fn<CallInTurnSource['send']>();
    const enter = vi.fn<SneatRoomAdmissionSource['enter']>();
    TestBed.configureTestingModule({
      providers: [
        { provide: QNASTAGE_CALL_IN_SOURCE, useValue: { own, offer } },
        {
          provide: QNASTAGE_CALL_IN_PROMPT_SOURCE,
          useValue: { read: readPrompt, send: extend },
        },
        {
          provide: QNASTAGE_CALL_IN_TURN_SOURCE,
          useValue: { read: readTurn, send: changeTurn },
        },
        { provide: SneatRoomAdmissionSource, useValue: { enter } },
        ...(approved
          ? [
              {
                provide: QNASTAGE_CALL_IN_CONSENT,
                useValue: { wording, text: copy },
              },
            ]
          : []),
      ],
    });
    const adapters: FakeMeetingMediaAdapter[] = [];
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
    server.mineStatus = 'approved';
    return {
      own,
      offer,
      save,
      readPrompt,
      extend,
      readTurn,
      changeTurn,
      enter,
      adapters,
    };
  }

  it('keeps the open recording form through a fresh same-show board and retires it on replacement', async () => {
    TestBed.overrideProvider(QNASTAGE_PARTICIPANT_CLIPS, {
      useValue: {
        eligible: () => true,
        uploadOrigin: 'https://uploads.test',
        aiSuggestions: false,
      },
    });
    TestBed.overrideProvider(ParticipantClipApi, { useValue: {} });
    const { fixture, render } = await mount();
    const root: HTMLElement = fixture.nativeElement;
    const board = fixture.debugElement.injector.get(AudienceBoardService);
    const live = board.$live();
    if (!live) throw new Error('Expected a live board');
    click(root, 'Record a 30-second video question');
    await render();
    const before = fixture.debugElement.query(
      By.directive(ParticipantClipComponent),
    );
    expect(before).toBeTruthy();
    board.$live.set({ ...live, counts: { q: 2 } });
    await render();
    expect(
      fixture.debugElement.query(By.directive(ParticipantClipComponent))
        ?.componentInstance,
    ).toBe(before.componentInstance);
    board.$live.set({ ...live, stampID: live.stampID + '-different' });
    await render();
    expect(root.querySelector('qnastage-participant-clip')).toBeNull();
  });

  function click(root: HTMLElement, label: string) {
    const button = [
      ...root.querySelectorAll<HTMLElement>('ion-button,button'),
    ].find((el) => el.textContent?.trim() === label);
    expect(button, label).toBeDefined();
    button?.click();
  }

  it('stays dormant without approved consent and sends no request', async () => {
    const source = callIn(false);
    const { render } = await mount();
    expect(await render()).not.toMatch(/Offer to call in|Your call-in offer/);
    expect(source.own).not.toHaveBeenCalled();
    expect(source.offer).not.toHaveBeenCalled();
    expect(source.readPrompt).not.toHaveBeenCalled();
    expect(source.extend).not.toHaveBeenCalled();
    expect(source.readTurn).not.toHaveBeenCalled();
    expect(source.changeTurn).not.toHaveBeenCalled();
    expect(source.enter).not.toHaveBeenCalled();
  });

  it('reads cold consent and saves withdrawal on an ended show without affirmative wording', async () => {
    server.liveExtra = { state: 'ended', submissions: 'closed' };
    const source = callIn(false);
    const cold = deferred<unknown>();
    consentRead.mockReturnValueOnce(cold.promise);
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    expect(root.textContent).toContain('Your broadcast consent');
    expect(root.textContent).not.toMatch(
      /Withdraw broadcast consent|Offer to call in/,
    );
    expect(consentRead).toHaveBeenCalledExactlyOnceWith(
      'k7f2xm',
      expect.any(AbortSignal),
    );
    cold.resolve({ consent: 'yes' });
    expect(await page.render()).toContain('Broadcast consent is recorded');
    consentWithdraw.mockResolvedValueOnce({
      consent: 'withdrawn',
      cleanup: { scope: 'current_call_in', state: 'pending' },
    });
    click(root, 'Withdraw broadcast consent');
    const text = await page.render();
    expect(text).toContain('Your broadcast consent is withdrawn.');
    expect(text).toContain('Current call-in cleanup is still pending.');
    expect(text).not.toContain('Offer to call in');
    expect(source.own).not.toHaveBeenCalled();
    expect(source.changeTurn).not.toHaveBeenCalled();
    expect(consentWithdraw).toHaveBeenCalledExactlyOnceWith(
      'k7f2xm',
      expect.any(AbortSignal),
    );
  });

  it.each(['account', 'show'] as const)(
    'drops a delayed withdrawal reply after a %s switch',
    async (change) => {
      callIn(false);
      const pending = deferred<unknown>();
      consentWithdraw.mockReturnValueOnce(pending.promise);
      const page = await mount();
      const root: HTMLElement = page.fixture.nativeElement;
      click(root, 'Withdraw broadcast consent');
      const oldSignal = consentWithdraw.mock.calls[0][1];
      consentRead.mockResolvedValue({ consent: 'absent' });
      if (change === 'account') {
        user.next('u2');
      } else {
        server.liveExtra = {
          header: { code: 'bcdf23', title: 'Another show' },
        };
        page.fixture.componentRef.setInput('code', 'bcdf23');
      }
      expect(await page.render(25)).toContain(
        'No broadcast consent is recorded',
      );
      const nextCode = change === 'account' ? 'k7f2xm' : 'bcdf23';
      expect(consentRead).toHaveBeenLastCalledWith(
        nextCode,
        expect.any(AbortSignal),
      );
      expect(oldSignal.aborted).toBe(true);
      pending.resolve({
        consent: 'withdrawn',
        cleanup: { scope: 'current_call_in', state: 'complete' },
      });
      expect(await page.render()).not.toMatch(
        /consent is withdrawn|cleanup is complete/,
      );
      expect(consentWithdraw).toHaveBeenCalledTimes(1);
    },
  );

  it('releases the active room before calling withdrawal and keeps old entry fenced after a lost write', async () => {
    const source = callIn();
    source.save({ ...sample, state: 'accepted', eligible: false });
    const turn: CallInTurnAnswer = {
      serverTime: new Date().toISOString(),
      stageRev: 5,
      turn: {
        questionID: 'mine',
        promptID: 'private-turn-invite',
        endsAt: new Date(Date.now() + 120000).toISOString(),
        expired: false,
      },
    };
    source.readTurn.mockResolvedValue(turn);
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    click(root, 'Open video room');
    await page.render();
    const panel = page.fixture.debugElement.query(
      By.directive(ShowRoomPanelComponent),
    );
    expect(panel).not.toBeNull();
    source.enter.mockResolvedValueOnce({
      outcome: 'admitted',
      token: 'private-fixture-pass',
      roomURL: 'https://example.invalid/room',
      expiresAt: new Date(Date.now() + 60000).toISOString(),
    });
    click(root, 'Join');
    await page.render(50);
    expect(source.enter).toHaveBeenCalledTimes(1);
    const staleEntry = panel.componentInstance.requestEntry();
    const pending = deferred<unknown>();
    let panelAtWithdrawal: Element | null | undefined;
    consentWithdraw.mockImplementationOnce(() => {
      panelAtWithdrawal = root.querySelector('qnastage-show-room-panel');
      return pending.promise;
    });
    click(root, 'Withdraw broadcast consent');
    expect(consentWithdraw).toHaveBeenCalledTimes(1);
    expect(panelAtWithdrawal).toBeNull();
    await page.render();
    expect(source.adapters[0].destroyCount).toBe(1);
    await expect(
      staleEntry(new AbortController().signal),
    ).rejects.toMatchObject({ name: 'AbortError' });
    pending.reject(refusal(503, 'unavailable'));
    expect(await page.render()).toContain(
      'Could not confirm that withdrawal was saved.',
    );
    expect(root.textContent).not.toMatch(
      /consent is withdrawn|cleanup is complete|Open video room/,
    );
    click(root, 'Check broadcast consent');
    expect(await page.render()).toContain('Broadcast consent is recorded');
    expect(root.textContent).not.toMatch(/Open video room|Accept invitation/);
    expect(root.textContent).toContain(
      'Current call-in cleanup has not been confirmed.',
    );
    consentRead.mockResolvedValue({ consent: 'withdrawn' });
    click(root, 'Check broadcast consent');
    expect(await page.render()).toContain(
      'Your broadcast consent is withdrawn.',
    );
    expect(root.textContent).toContain(
      'Current call-in cleanup has not been confirmed.',
    );
    expect(source.changeTurn).not.toHaveBeenCalled();
    expect(source.enter).toHaveBeenCalledTimes(1);
    expect(consentWithdraw).toHaveBeenCalledTimes(1);
  });

  it('ignores an Accept result that arrives after explicit withdrawal', async () => {
    const source = callIn();
    source.save({ ...sample, state: 'prompted', eligible: false });
    const serverTime = new Date().toISOString();
    source.readPrompt.mockResolvedValue({
      serverTime,
      stageRev: 4,
      prompt: {
        questionID: 'mine',
        promptID: 'old-invite',
        expiresAt: new Date(Date.now() + 30000).toISOString(),
        extended: false,
        expired: false,
      },
    });
    source.readTurn.mockResolvedValue({ serverTime, stageRev: 4, turn: null });
    const accept = deferred<CallInTurnAnswer>();
    source.changeTurn.mockReturnValueOnce(accept.promise);
    const withdrawal = deferred<unknown>();
    consentWithdraw.mockReturnValueOnce(withdrawal.promise);
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    click(root, 'Accept invitation');
    await page.render();
    expect(source.changeTurn).toHaveBeenCalledTimes(1);
    const acceptSignal = source.changeTurn.mock.calls[0][2];
    click(root, 'Withdraw broadcast consent');
    expect(acceptSignal.aborted).toBe(true);
    accept.resolve({
      serverTime,
      stageRev: 5,
      turn: {
        questionID: 'mine',
        promptID: 'old-invite',
        endsAt: new Date(Date.now() + 120000).toISOString(),
        expired: false,
      },
    });
    expect(await page.render()).not.toMatch(
      /Accept invitation|Open video room|Your call-in turn is active/,
    );
    withdrawal.resolve({
      consent: 'withdrawn',
      cleanup: { scope: 'current_call_in', state: 'superseded' },
    });
    const text = await page.render();
    expect(text).toContain('Your broadcast consent is withdrawn.');
    expect(text).toContain(
      'The current call-in changed before cleanup could be completed.',
    );
    expect(text).not.toContain('Current call-in cleanup is complete.');
    expect(source.enter).not.toHaveBeenCalled();
  });

  it('requires deliberate affirmative Offer and fresh own consent before restoring call-in after withdrawal', async () => {
    const source = callIn();
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    consentWithdraw.mockResolvedValueOnce({
      consent: 'withdrawn',
      cleanup: { scope: 'current_call_in', state: 'not_needed' },
    });
    click(root, 'Withdraw broadcast consent');
    expect(await page.render()).toContain(
      'Your broadcast consent is withdrawn.',
    );
    click(root, 'Offer to call in');
    expect(await page.render()).toContain(copy);
    expect(source.offer).not.toHaveBeenCalled();
    consentRead.mockRejectedValueOnce(refusal(503, 'unavailable'));
    click(root, 'Agree and offer');
    expect(await page.render()).toContain(
      'Could not check your broadcast consent.',
    );
    expect(source.offer).toHaveBeenCalledTimes(1);
    expect(source.readTurn).not.toHaveBeenCalled();
    click(root, 'Check broadcast consent');
    expect(await page.render()).toContain('Waiting for the host.');
    expect(source.readTurn).toHaveBeenCalledTimes(1);
    expect(source.offer).toHaveBeenCalledTimes(1);
    expect(consentWithdraw).toHaveBeenCalledTimes(1);
  });

  it('accepts a current invitation, enters through explicit Open and Join, and leaves the turn', async () => {
    const source = callIn();
    source.save({ ...sample, state: 'prompted', eligible: false });
    const prompt = {
      questionID: 'mine',
      promptID: 'private-turn-invite',
      expiresAt: new Date(Date.now() + 30000).toISOString(),
      extended: false,
      expired: false,
    };
    const serverTime = new Date().toISOString();
    const accepted: CallInTurnAnswer = {
      serverTime,
      stageRev: 5,
      turn: {
        questionID: 'mine',
        promptID: prompt.promptID,
        endsAt: new Date(Date.now() + 120000).toISOString(),
        expired: false,
      },
    };
    source.readPrompt.mockResolvedValueOnce({
      serverTime,
      stageRev: 4,
      prompt,
    });
    source.readTurn.mockResolvedValueOnce({
      serverTime,
      stageRev: 4,
      turn: null,
    });
    source.changeTurn.mockResolvedValueOnce(accepted);
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    expect(root.textContent).toContain('Accept invitation');
    expect(source.changeTurn).not.toHaveBeenCalled();
    click(root, 'Accept invitation');
    expect(await page.render()).toContain('Your call-in turn is active.');
    expect(source.changeTurn).toHaveBeenCalledExactlyOnceWith(
      'accept',
      { code: 'k7f2xm', questionID: 'mine', promptID: prompt.promptID, rev: 4 },
      expect.any(AbortSignal),
    );
    expect(source.enter).not.toHaveBeenCalled();
    expect(root.querySelector('qnastage-show-room-panel')).toBeNull();
    source.readTurn.mockResolvedValueOnce(accepted);
    click(root, 'Open video room');
    await page.render(50);
    const panel = page.fixture.debugElement.query(
      By.directive(ShowRoomPanelComponent),
    );
    expect(panel).not.toBeNull();
    expect(source.enter).not.toHaveBeenCalled();
    source.enter.mockResolvedValueOnce({
      outcome: 'admitted',
      token: 'private-fixture-pass',
      roomURL: 'https://example.invalid/room',
      expiresAt: new Date(Date.now() + 60000).toISOString(),
    });
    click(root, 'Join');
    await page.render(50);
    expect(source.enter).toHaveBeenCalledExactlyOnceWith(
      { code: 'k7f2xm', requestID: expect.any(String) },
      expect.any(AbortSignal),
    );
    expect(root.textContent).not.toContain('private-fixture-pass');
    const staleEntry = panel.componentInstance.requestEntry();
    source.changeTurn.mockResolvedValueOnce({
      serverTime,
      stageRev: 6,
      turn: null,
    });
    click(root, 'Leave call-in turn');
    expect(await page.render()).toContain('The call-in turn ended.');
    expect(source.changeTurn).toHaveBeenLastCalledWith(
      'leave',
      { code: 'k7f2xm', questionID: 'mine', promptID: prompt.promptID, rev: 5 },
      expect.any(AbortSignal),
    );
    expect(root.querySelector('qnastage-show-room-panel')).toBeNull();
    await expect(
      staleEntry(new AbortController().signal),
    ).rejects.toMatchObject({ name: 'AbortError' });
    expect(source.enter).toHaveBeenCalledTimes(1);
  });

  it('keeps Open and Join separate and rechecks own authority before mounting the room', async () => {
    const source = callIn();
    source.save({ ...sample, state: 'accepted', eligible: false });
    source.readTurn.mockResolvedValueOnce({
      serverTime: new Date().toISOString(),
      stageRev: 5,
      turn: {
        questionID: 'mine',
        promptID: 'restored',
        endsAt: new Date(Date.now() + 60000).toISOString(),
        expired: false,
      },
    });
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    expect(root.textContent).toContain('Open video room');
    source.readTurn.mockRejectedValueOnce(refusal(403, 'forbidden'));
    click(root, 'Open video room');
    expect(await page.render()).toContain(
      'Call-in access is no longer available to you.',
    );
    expect(root.querySelector('qnastage-show-room-panel')).toBeNull();
    expect(root.textContent).not.toContain('Leave call-in turn');
    expect(source.enter).not.toHaveBeenCalled();
    expect(source.changeTurn).not.toHaveBeenCalled();
  });

  it.each([
    [403, 'forbidden', 'Call-in access is no longer available to you.'],
    [409, 'invalid_state', 'This is not possible right now.'],
  ] as const)(
    'retires a still-positive invitation after own-turn HTTP %s',
    async (status, code, message) => {
      const source = callIn();
      source.save({ ...sample, state: 'prompted', eligible: false });
      const serverTime = new Date().toISOString();
      const prompt = {
        questionID: 'mine',
        promptID: 'synthetic-still-positive',
        expiresAt: new Date(Date.now() + 30000).toISOString(),
        extended: false,
        expired: false,
      };
      source.readPrompt.mockResolvedValue({ serverTime, stageRev: 7, prompt });
      source.readTurn.mockResolvedValue({
        serverTime,
        stageRev: 7,
        turn: null,
      });
      const page = await mount();
      const root: HTMLElement = page.fixture.nativeElement;
      const cachedExtension = [
        ...root.querySelectorAll<HTMLElement>('ion-button'),
      ].find((button) => button.textContent?.trim() === 'I need a moment');
      expect(cachedExtension).toBeDefined();
      expect(root.textContent).toContain('Accept invitation');

      source.readTurn.mockRejectedValueOnce(refusal(status, code));
      await vi.advanceTimersByTimeAsync(5000);
      expect(source.readPrompt).toHaveBeenCalledTimes(2);
      expect(source.readTurn).toHaveBeenCalledTimes(2);
      cachedExtension?.click();
      const rendered = await page.render();
      expect(rendered).toContain(message);
      expect(rendered).not.toMatch(
        /Your call-in invitation|The host has invited you|Accept invitation|I need a moment/,
      );
      expect(source.extend).not.toHaveBeenCalled();
      expect(source.changeTurn).not.toHaveBeenCalled();
    },
  );

  it('shows a private invitation in an open live view and allows only one explicit extension', async () => {
    const source = callIn();
    source.save({ ...sample, state: 'prompted', eligible: false });
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    const invitation = () => root.querySelector('qnastage-caller-prompt');
    expect(invitation()?.textContent?.trim()).toBe('');
    const serverTime = new Date().toISOString();
    const prompt = {
      questionID: 'mine',
      promptID: 'synthetic-invite',
      expiresAt: new Date(Date.now() + 30000).toISOString(),
      extended: false,
      expired: false,
    };
    source.readPrompt.mockResolvedValueOnce({
      serverTime,
      stageRev: 7,
      prompt,
    });
    await page.render(5000);
    expect(invitation()?.textContent).toContain(
      'The host has invited you to call in',
    );
    expect(invitation()?.textContent).toContain(
      'Accept to go on air on the creator’s channels.',
    );
    expect(invitation()?.textContent).not.toContain(prompt.promptID);
    expect(root.querySelector('main')?.textContent).not.toContain(
      'Your call-in invitation',
    );
    expect(source.extend).not.toHaveBeenCalled();
    source.extend.mockResolvedValueOnce({
      serverTime,
      stageRev: 8,
      prompt: {
        ...prompt,
        expiresAt: new Date(Date.now() + 55000).toISOString(),
        extended: true,
      },
    });
    click(root, 'I need a moment');
    expect(await page.render()).toContain(
      'Extra time added. The host can see the extension.',
    );
    expect(source.extend).toHaveBeenCalledExactlyOnceWith(
      'caller',
      { code: 'k7f2xm', questionID: 'mine', promptID: prompt.promptID, rev: 7 },
      expect.any(AbortSignal),
    );
    expect(invitation()?.textContent).not.toMatch(
      /I need a moment|Retry extra time|Join/,
    );
    page.fixture.componentInstance.ionViewWillLeave();
    expect(await page.render()).not.toContain('Your call-in invitation');
  });

  it('requires the signed-in, approved own question and one deliberate consent, then restores the private status on reload', async () => {
    const source = callIn();
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    const opener = () =>
      root.querySelector<HTMLButtonElement>('button.call-in-toggle');
    const trigger = opener();
    expect(trigger?.getAttribute('aria-expanded')).toBe('false');
    click(root, 'Offer to call in');
    expect(await page.render()).toContain(copy);
    const agree = Array.from(root.querySelectorAll('ion-button')).find(
      (button) => button.textContent?.trim() === 'Agree and offer',
    );
    const consentID = agree
      ?.closest('[role="group"]')
      ?.getAttribute('aria-describedby');
    expect(consentID).toBe('call-in-consent-mine');
    const description = root.querySelector(`[id="${consentID}"]`)?.textContent;
    expect(description).toContain('creator’s public channels');
    expect(description).toContain('permanent recording for public replay');
    expect(description).toContain('creator manages the replay');
    expect(description).toContain('withdraw consent for future broadcast');
    expect(description).toContain(
      'AskStage cannot remove what has already aired',
    );
    expect(description).toContain(copy);
    expect(opener()).toBe(trigger);
    expect(trigger?.getAttribute('aria-expanded')).toBe('true');
    expect(source.offer).not.toHaveBeenCalled();
    click(root, 'Cancel');
    expect(await page.render()).not.toContain(copy);
    expect(trigger?.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(trigger);
    click(root, 'Offer to call in');
    await page.render();
    click(root, 'Agree and offer');
    expect(await page.render()).toContain('Waiting for the host.');
    expect(source.offer).toHaveBeenCalledExactlyOnceWith(
      {
        code: 'k7f2xm',
        questionID: 'mine',
        requestID: expect.any(String),
        wording,
      },
      expect.any(AbortSignal),
    );
    expect(root.querySelector('main')?.textContent).not.toMatch(
      /Waiting for the host|Synthetic consent/,
    );
    page.fixture.destroy();
    const reloaded = await mount();
    expect(await reloaded.render()).toContain('Waiting for the host.');
    expect(source.offer).toHaveBeenCalledTimes(1);
  });

  it('does not offer while signed out, for a waiting question, or after a previous offer became ineligible', async () => {
    const source = callIn();
    user.next(undefined);
    const page = await mount();
    expect(await page.render()).not.toContain('Offer to call in');
    expect(source.own).not.toHaveBeenCalled();
    server.mineStatus = 'pending';
    user.next('u1');
    expect(await page.render(20)).not.toContain('Offer to call in');
    source.save({ ...sample, eligible: false });
    page.fixture.destroy();
    const reloaded = await mount();
    const text = await reloaded.render();
    expect(text).toContain('Your call-in offer is no longer waiting.');
    expect(text).not.toMatch(/Waiting for the host|Offer to call in/);
  });

  it('preserves the deliberate re-Offer until its delayed receipt despite an early consent check', async () => {
    const source = callIn();
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    consentWithdraw.mockResolvedValueOnce({
      consent: 'withdrawn',
      cleanup: { scope: 'current_call_in', state: 'not_needed' },
    });
    click(root, 'Withdraw broadcast consent');
    await page.render();
    click(root, 'Offer to call in');
    await page.render();
    const delayed = deferred<CallInStatus>();
    source.offer.mockReturnValueOnce(delayed.promise);
    click(root, 'Agree and offer');
    await page.render();
    const [body, signal] = source.offer.mock.calls[0];
    consentRead.mockResolvedValue({ consent: 'yes' });
    const before = consentRead.mock.calls.length;
    const check = [
      ...root.querySelectorAll<HTMLButtonElement>('ion-button'),
    ].find((item) => item.textContent?.trim() === 'Check broadcast consent');
    expect.soft(check?.disabled).toBe(true);
    check?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await page.render();
    expect.soft(consentRead).toHaveBeenCalledTimes(before);
    expect.soft(signal.aborted).toBe(false);
    expect(source.readTurn).not.toHaveBeenCalled();

    delayed.resolve({ ...sample, requestID: body.requestID });
    expect(await page.render()).toContain('Waiting for the host.');
    expect(consentRead).toHaveBeenCalledTimes(before + 1);
    expect(source.readTurn).toHaveBeenCalledTimes(1);
    expect(source.offer).toHaveBeenCalledTimes(1);
  });

  it.each([true, false])(
    'reconciles a structured 503 and only confirms an exact private offer match (%s)',
    async (matches) => {
      const source = callIn();
      const page = await mount();
      const root: HTMLElement = page.fixture.nativeElement;
      consentWithdraw.mockResolvedValueOnce({
        consent: 'withdrawn',
        cleanup: { scope: 'current_call_in', state: 'not_needed' },
      });
      click(root, 'Withdraw broadcast consent');
      await page.render();
      click(root, 'Offer to call in');
      await page.render();
      const ownCalls = source.own.mock.calls.length;
      const consentCalls = consentRead.mock.calls.length;

      source.offer.mockImplementationOnce(async (body) => {
        source.save({
          ...sample,
          requestID: matches ? body.requestID : 'some-other-request',
        });
        throw refusal(503, 'unavailable');
      });
      source.own.mockRejectedValueOnce(refusal(503, 'unavailable'));
      consentRead.mockResolvedValue({ consent: 'yes' });
      click(root, 'Agree and offer');
      expect(await page.render()).not.toContain('Waiting for the host.');
      expect.soft(source.own).toHaveBeenCalledTimes(ownCalls + 1);
      expect(source.offer).toHaveBeenCalledTimes(1);

      click(root, 'Check status');
      const text = await page.render();
      expect(text).toContain('Waiting for the host.');
      expect(text.includes('Showing an existing offer.')).toBe(!matches);
      expect(consentRead).toHaveBeenCalledTimes(consentCalls + Number(matches));
      expect(source.readTurn).toHaveBeenCalledTimes(Number(matches));
      expect(source.offer).toHaveBeenCalledTimes(1);
    },
  );

  it('withdraws during a delayed re-Offer and treats the saved answer as a point-in-time receipt', async () => {
    const source = callIn();
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    consentWithdraw.mockResolvedValueOnce({
      consent: 'withdrawn',
      cleanup: { scope: 'current_call_in', state: 'not_needed' },
    });
    click(root, 'Withdraw broadcast consent');
    await page.render();
    click(root, 'Offer to call in');
    await page.render();
    const delayedOffer = deferred<CallInStatus>();
    source.offer.mockReturnValueOnce(delayedOffer.promise);
    click(root, 'Agree and offer');
    await page.render();
    const [body, offerSignal] = source.offer.mock.calls[0];

    const pendingWithdrawal = deferred<unknown>();
    consentWithdraw.mockReturnValueOnce(pendingWithdrawal.promise);
    click(root, 'Retry broadcast withdrawal');
    expect(offerSignal.aborted).toBe(true);
    expect(consentWithdraw).toHaveBeenCalledTimes(2);
    pendingWithdrawal.resolve({
      consent: 'absent',
      cleanup: { scope: 'current_call_in', state: 'not_needed' },
    });
    const receipt = await page.render();
    expect(receipt).toContain(
      'No broadcast consent was recorded when this withdrawal was processed.',
    );
    expect(receipt).toContain('An earlier offer was unresolved.');
    expect(receipt).toContain('Retry broadcast withdrawal');
    expect(receipt).not.toContain(
      'No broadcast consent is recorded for you on this show.',
    );

    const existing = { ...sample, requestID: body.requestID };
    source.save(existing);
    delayedOffer.resolve(existing);
    consentRead.mockResolvedValue({ consent: 'yes' });
    await page.render();
    click(root, 'Check broadcast consent');
    const checked = await page.render();
    expect(checked).toContain('Broadcast consent is recorded for this show.');
    expect(checked).not.toMatch(/Accept invitation|Open video room|Join/);
    expect(source.readTurn).not.toHaveBeenCalled();
    expect(source.offer).toHaveBeenCalledTimes(1);
    expect(consentWithdraw).toHaveBeenCalledTimes(2);
  });

  it('allows withdrawal from last-known absent consent when the attempted Offer and its own read are both unavailable', async () => {
    const source = callIn();
    consentRead.mockResolvedValue({ consent: 'absent' });
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    expect(root.textContent).not.toContain('Withdraw broadcast consent');
    click(root, 'Offer to call in');
    await page.render();
    source.offer.mockRejectedValueOnce(refusal(503, 'unavailable'));
    source.own.mockRejectedValueOnce(refusal(503, 'unavailable'));
    click(root, 'Agree and offer');
    expect(await page.render()).toContain('not available right now');
    expect(source.offer).toHaveBeenCalledTimes(1);

    consentWithdraw.mockRejectedValueOnce(refusal(503, 'unavailable'));
    click(root, 'Withdraw broadcast consent');
    const unknown = await page.render();
    expect(unknown).toContain('Could not confirm that withdrawal was saved.');
    expect(unknown).not.toMatch(/consent is withdrawn|cleanup is complete/);
    expect(source.readTurn).not.toHaveBeenCalled();
    expect(source.offer).toHaveBeenCalledTimes(1);
    expect(consentWithdraw).toHaveBeenCalledTimes(1);
    consentWithdraw.mockResolvedValueOnce({
      consent: 'withdrawn',
      cleanup: { scope: 'current_call_in', state: 'complete' },
    });
    click(root, 'Retry broadcast withdrawal');
    const confirmed = await page.render();
    expect(confirmed).toContain(
      'Broadcast consent was withdrawn when this request was processed.',
    );
    expect(confirmed).toContain('Current call-in cleanup is complete.');
    expect(source.offer).toHaveBeenCalledTimes(1);
    expect(consentWithdraw).toHaveBeenCalledTimes(2);
  });

  it.each(['withdraw', 'absent', 'withdrawn', 'account', 'show'] as const)(
    'keeps only current exact Offer evidence after its consent read fails (%s)',
    async (next) => {
      const source = callIn();
      consentRead.mockResolvedValue({ consent: 'absent' });
      const page = await mount();
      const root: HTMLElement = page.fixture.nativeElement;
      expect(root.textContent).not.toContain('Withdraw broadcast consent');
      click(root, 'Offer to call in');
      await page.render();
      consentRead.mockRejectedValueOnce(refusal(503, 'unavailable'));
      click(root, 'Agree and offer');
      const uncertain = await page.render();
      expect(uncertain).toContain('Could not check your broadcast consent.');
      expect(uncertain).not.toMatch(
        /Broadcast consent is recorded for this show|Accept invitation|Open video room|Join/,
      );
      expect(uncertain).toContain('Withdraw broadcast consent');
      expect(source.offer).toHaveBeenCalledTimes(1);
      expect(source.readTurn).not.toHaveBeenCalled();

      switch (next) {
        case 'withdraw':
          consentWithdraw.mockResolvedValueOnce({
            consent: 'withdrawn',
            cleanup: { scope: 'current_call_in', state: 'complete' },
          });
          click(root, 'Withdraw broadcast consent');
          expect(await page.render()).toContain(
            'Your broadcast consent is withdrawn.',
          );
          expect(consentWithdraw).toHaveBeenCalledExactlyOnceWith(
            'k7f2xm',
            expect.any(AbortSignal),
          );
          return;
        case 'account':
          user.next('u2');
          consentRead.mockRejectedValueOnce(refusal(503, 'unavailable'));
          break;
        case 'show':
          server.liveExtra = {
            header: { code: 'bcdf23', title: 'Another show' },
          };
          page.fixture.componentRef.setInput('code', 'bcdf23');
          consentRead.mockRejectedValueOnce(refusal(503, 'unavailable'));
          break;
        default:
          consentRead.mockResolvedValue({ consent: next });
          click(root, 'Check broadcast consent');
      }
      expect(await page.render(25)).not.toMatch(
        /Withdraw broadcast consent|Open video room/,
      );
      expect(source.readTurn).not.toHaveBeenCalled();
      expect(consentWithdraw).not.toHaveBeenCalled();
    },
  );

  it.each(['withdraw', 'absent', 'withdrawn'] as const)(
    'keeps withdrawal available for a returning viewer after a failed consent refresh (%s)',
    async (next) => {
      server.liveExtra = { state: 'ended', submissions: 'closed' };
      const source = callIn(false);
      const page = await mount();
      const root: HTMLElement = page.fixture.nativeElement;
      expect(root.textContent).toContain(
        'Broadcast consent is recorded for this show.',
      );
      expect(root.textContent).toContain('Withdraw broadcast consent');
      consentRead.mockRejectedValueOnce(refusal(503, 'unavailable'));
      click(root, 'Check broadcast consent');
      const uncertain = await page.render();
      expect(uncertain).toContain('Could not check your broadcast consent.');
      expect(uncertain).not.toMatch(
        /Broadcast consent is recorded for this show|Accept invitation|Open video room|Join/,
      );
      expect(uncertain).toContain('Withdraw broadcast consent');
      expect(consentRead).toHaveBeenCalledTimes(2);
      expect(source.offer).not.toHaveBeenCalled();
      expect(source.readTurn).not.toHaveBeenCalled();

      if (next === 'withdraw') {
        consentWithdraw.mockResolvedValueOnce({
          consent: 'withdrawn',
          cleanup: { scope: 'current_call_in', state: 'complete' },
        });
        click(root, 'Withdraw broadcast consent');
        expect(await page.render()).toContain(
          'Your broadcast consent is withdrawn.',
        );
        expect(consentWithdraw).toHaveBeenCalledExactlyOnceWith(
          'k7f2xm',
          expect.any(AbortSignal),
        );
        return;
      }

      consentRead.mockResolvedValueOnce({ consent: next });
      click(root, 'Check broadcast consent');
      expect(await page.render()).not.toContain('Withdraw broadcast consent');
      consentRead.mockRejectedValueOnce(refusal(503, 'unavailable'));
      click(root, 'Check broadcast consent');
      expect(await page.render()).not.toContain('Withdraw broadcast consent');
      expect(consentWithdraw).not.toHaveBeenCalled();
    },
  );

  it('does not enable withdrawal or room entry on a cold failed consent read', async () => {
    const source = callIn();
    consentRead.mockRejectedValueOnce(refusal(503, 'unavailable'));
    const { render } = await mount();
    const text = await render();
    expect(text).toContain('Could not check your broadcast consent.');
    expect(text).not.toMatch(
      /Broadcast consent is recorded for this show|Withdraw broadcast consent|Offer to call in|Open video room/,
    );
    expect(source.offer).not.toHaveBeenCalled();
    expect(source.readTurn).not.toHaveBeenCalled();
    expect(consentWithdraw).not.toHaveBeenCalled();
  });

  it('does not reconcile or replay a definitive unauthenticated Offer refusal', async () => {
    const source = callIn();
    source.offer.mockRejectedValueOnce(refusal(401, 'unauthenticated'));
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    click(root, 'Offer to call in');
    await page.render();
    click(root, 'Agree and offer');
    const text = await page.render(3000);
    expect(text).not.toMatch(/Waiting for the host|Retry offer/);
    expect(text).toContain('Sign in to do this.');
    expect(source.offer).toHaveBeenCalledTimes(1);
    expect(source.own).toHaveBeenCalledTimes(1);
  });

  it('reconciles a lost response through the private read without replaying it', async () => {
    const source = callIn();
    source.offer.mockImplementationOnce(async (body) => {
      source.save({ ...sample, requestID: body.requestID });
      throw new HttpErrorResponse({ status: 0 });
    });
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    click(root, 'Offer to call in');
    await page.render();
    click(root, 'Agree and offer');
    expect(await page.render()).toContain('Waiting for the host.');
    expect(source.offer).toHaveBeenCalledTimes(1);
    expect(source.own).toHaveBeenCalledTimes(2);
  });

  it.each(['questionID', 'requestID'] as const)(
    'shows an existing offer without confirming a lost request with a different %s',
    async (different) => {
      const source = callIn();
      source.offer.mockImplementationOnce(async (body) => {
        const existing = {
          ...sample,
          questionID: body.questionID,
          requestID: body.requestID,
        };
        existing[different] = 'different-' + different;
        source.save(existing);
        throw new HttpErrorResponse({ status: 0 });
      });
      const page = await mount();
      const root: HTMLElement = page.fixture.nativeElement;
      click(root, 'Offer to call in');
      await page.render();
      click(root, 'Agree and offer');
      const text = await page.render();
      expect(text).toContain('Showing an existing offer.');
      expect(text).toContain('We could not confirm the request you just sent.');
      expect(text).toContain('Waiting for the host.');
      expect(text).not.toContain('Retry offer');
      expect(source.offer).toHaveBeenCalledTimes(1);
      expect(source.own).toHaveBeenCalledTimes(2);
    },
  );

  it('retires the visible offer on withdrawal and ignores an in-flight active read', async () => {
    const source = callIn();
    source.save(sample);
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    expect(await page.render()).toContain('Waiting for the host.');
    let resolve!: (answer: { callIn: CallInStatus }) => void;
    source.own.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    click(root, 'Check status');
    await page.render();
    click(root, 'Withdraw');
    await page.render();
    click(root, 'Yes, withdraw');
    const withdrawn = await page.render();
    expect(server.withdrawals).toHaveLength(1);
    expect(withdrawn).not.toContain('Waiting for the host.');
    expect(withdrawn).toContain('Your call-in offer is no longer waiting.');
    expect(source.own).toHaveBeenCalledTimes(2);

    resolve({ callIn: sample });
    const reconciled = await page.render();
    expect(source.own).toHaveBeenCalledTimes(3);
    expect(reconciled).not.toMatch(
      /Waiting for the host|Offer to call in|Retry offer/,
    );
    expect(reconciled).toContain('Your call-in offer is no longer waiting.');
    expect(source.offer).not.toHaveBeenCalled();
  });

  it('lets the visitor explicitly retry after throttling and keeps the original request ID', async () => {
    const source = callIn();
    source.offer.mockRejectedValueOnce(refusal(429, 'too_fast'));
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    click(root, 'Offer to call in');
    await page.render();
    click(root, 'Agree and offer');
    const refused = await page.render(3000);
    expect(refused).toContain('Wait a moment');
    expect(refused).not.toContain('Waiting for the host.');
    expect(source.offer).toHaveBeenCalledTimes(1);
    click(root, 'Retry offer');
    expect(await page.render()).toContain('Waiting for the host.');
    expect(source.own).toHaveBeenCalledTimes(2);
    expect(source.offer.mock.calls[1][0]).toEqual(
      source.offer.mock.calls[0][0],
    );
  });

  it('clears consent and drops private responses on identity change and cached leave', async () => {
    const source = callIn();
    const page = await mount();
    const root: HTMLElement = page.fixture.nativeElement;
    click(root, 'Offer to call in');
    expect(await page.render()).toContain(copy);
    user.next('u2');
    user.next('u1');
    click(root, 'Agree and offer');
    expect(await page.render()).not.toContain(copy);
    expect(source.offer).not.toHaveBeenCalled();

    let resolve!: (answer: { callIn: CallInStatus | null }) => void;
    source.own.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    user.next('u3');
    await page.render();
    const calls = source.own.mock.calls;
    const current = calls[calls.length - 1][1];
    page.fixture.componentInstance.ionViewWillLeave();
    expect(current.aborted).toBe(true);
    resolve({ callIn: sample });
    expect(await page.render()).not.toMatch(
      /Waiting for the host|Offer to call in/,
    );
  });

  it('rekeys the private read for a different show with the same viewer', async () => {
    const source = callIn();
    let resolve!: (answer: { callIn: CallInStatus | null }) => void;
    source.own.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    const page = await mount();
    const initial = source.own.mock.calls[0][1];
    server.liveExtra = { header: { code: 'bcdf23', title: 'Another show' } };
    page.fixture.componentRef.setInput('code', 'bcdf23');
    await page.render(20);
    expect(initial.aborted).toBe(true);
    expect(source.own).toHaveBeenLastCalledWith(
      'bcdf23',
      expect.any(AbortSignal),
    );
    resolve({ callIn: sample });
    const text = await page.render();
    expect(text).not.toContain('Waiting for the host.');
    expect(text).toContain('Offer to call in');
  });
});

/** Answers the newest list request with the server's current list. */
function answerList() {
  const req = server.lists[server.lists.length - 1];
  req.resolve(server.history.get(server.v) as ListAnswer);
}

describe('AudiencePageComponent: credits reserved on a question the host hid', () => {
  it('offers Release, and no Reserve or Buy, for the hidden question', async () => {
    // The real lists strip hidden entries; the server names the viewer's own
    // reserved hidden questions in question_boost_hidden instead.
    server.approve('qh', 'Hidden later?', 'Ann');
    server.approve('qs', 'Still shown?', 'Bob');
    server.hide('qh');
    const lot = {
      orderID: 'order-1',
      state: 'funded',
      available: 10,
      reserved: 3,
      units: 3,
      reservationState: 'reserved',
      requestID: 'req-1',
    };
    const post = vi.fn((path: string) => {
      if (path.endsWith('_offer'))
        return of({ available: false, releaseOnly: true });
      if (path.endsWith('question_boost_hidden'))
        return of({ questions: [{ id: 'qh', n: 1 }] });
      if (path.endsWith('_lots')) return of({ lots: [lot] });
      if (path.includes('release_question'))
        return of({ ...lot, reservationState: 'released' });
      throw Error(path);
    });
    TestBed.configureTestingModule({
      providers: [
        { provide: SneatApiService, useValue: { post } },
        { provide: QNASTAGE_TEST_QUESTION_BOOSTS, useValue: true },
      ],
    });
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    await render(10);
    const el = fixture.nativeElement as HTMLElement;
    expect(el.textContent).not.toContain('Hidden later?');
    const select = el.querySelector<HTMLSelectElement>(
      'qnastage-question-boost select',
    );
    expect(select?.options.length).toBe(3); // placeholder, the shown question, the hidden one
    if (!select) throw new Error('no boost select');
    select.value = 'qh';
    select.dispatchEvent(new Event('change'));
    await render(10);
    const buttons = Array.from(
      el.querySelectorAll<HTMLElement>('qnastage-question-boost ion-button'),
    ).map((b) => b.textContent?.trim() ?? '');
    expect(buttons.some((b) => b.startsWith('Release 3'))).toBe(true);
    expect(buttons.some((b) => /^(Reserve|Buy)/.test(b))).toBe(false);
  });
});

describe('AudiencePageComponent: privacy on the rendered page', () => {
  it("B1: the visitor's own question is not shown again after approve → hide", async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as {
      $text: { set(s: string): void };
      $name: { set(s: string): void };
      send(): Promise<void>;
    };
    c.$text.set('SECRET QUESTION TEXT');
    c.$name.set('Secret Name');
    await c.send();
    let dom = await render(10);
    expect(dom).toContain('SECRET QUESTION TEXT'); // pending: the author sees it, from the server
    expect(dom).toContain('Waiting for approval');

    // Approved at v1, then hidden at v2.
    server.mineStatus = 'approved';
    server.stamp?.(
      server.approve('mine', 'SECRET QUESTION TEXT', 'Secret Name'),
      { fromCache: false },
    );
    await render(3000);
    answerList();
    dom = await render(3000);
    expect(dom).toContain('Approved: on the list');
    expect(dom).not.toContain('Waiting for approval');

    server.mineStatus = 'hidden';
    server.stamp?.(server.hide('mine'), { fromCache: false });
    dom = await render();
    expect(dom).not.toContain('SECRET QUESTION TEXT');
    expect(dom).not.toContain('Secret Name');
    await render(3000);
    answerList();
    dom = await render(3000);
    expect(dom).not.toContain('SECRET QUESTION TEXT');
    expect(dom).not.toContain('Secret Name');
    expect(dom).toContain('Not picked for this show');
    expect(dom).not.toContain('Hidden');
  });

  it('M5: a retried submit sends the same request ID and payload', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    const fail = vi
      .spyOn(src, 'submitQuestion')
      .mockRejectedValueOnce(new Error('lost'));
    const c = fixture.componentInstance as unknown as {
      $text: { set(s: string): void };
      $name: { set(s: string): void };
      send(): Promise<void>;
    };
    c.$text.set('Q');
    c.$name.set('N');
    await c.send();
    expect(await render()).toContain('it will not be posted twice');
    const firstID = fail.mock.calls[0][0].requestID;
    fail.mockRestore();
    await c.send();
    expect(server.submits).toHaveLength(1);
    expect(server.submits[0].requestID).toBe(firstID);
    // A new question gets a new ID.
    c.$text.set('Q2');
    await c.send();
    expect(server.submits[1].requestID).not.toBe(server.submits[0].requestID);
  });

  it('m8: a "try again" answer is repeated by itself after 1–3 s with the same request ID', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    const spy = vi
      .spyOn(src, 'submitQuestion')
      .mockRejectedValueOnce({ status: 503 });
    const c = fixture.componentInstance as unknown as {
      $text: { set(s: string): void };
      $name: { set(s: string): void };
      send(): Promise<void>;
    };
    c.$text.set('Q');
    c.$name.set('N');
    const sending = c.send();
    await vi.advanceTimersByTimeAsync(3000);
    await sending;
    expect(spy).toHaveBeenCalledTimes(2);
    expect(spy.mock.calls[0][0].requestID).toBe(spy.mock.calls[1][0].requestID);
    expect(await render()).toContain('Sent.');
  });

  it('private state is reset when the viewer changes', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as {
      $text: { set(s: string): void };
      $name: { set(s: string): void };
      send(): Promise<void>;
    };
    c.$text.set('OWN TEXT');
    c.$name.set('N');
    await c.send();
    expect(await render()).toContain('OWN TEXT');
    server.mineStatus = 'none';
    user.next('u2');
    expect(await render(100)).not.toContain('OWN TEXT');
  });

  // A seeded schedule at component level: approvals and hides of public
  // questions, stamps delivered at once, list answers delivered late or
  // stale. After every step the DOM must hold no text or name of a question
  // hidden at a version the page was given.
  it.each(Array.from({ length: 12 }, (_, i) => i + 1))(
    'random schedule %i: no hidden text or name is rendered',
    async (seed) => {
      let a = seed * 9301 + 49297;
      const rnd = () => (a = (a * 9301 + 49297) % 233280) / 233280;
      const { render } = await mount();
      answerList();
      await render();
      const hiddenAt = new Map<string, number>();
      let given = 0;
      let n = 0;
      for (let step = 0; step < 25; step++) {
        const x = rnd();
        let s: StampAnswer | undefined;
        const visible = server.entries.filter((e) => !e.hidden);
        if (x < 0.5 || !visible.length) {
          n++;
          s = server.approve(`q${n}`, `TEXT-q${n}-END`, `NAME-q${n}-END`);
        } else if (x < 0.85) {
          const e = visible[Math.floor(rnd() * visible.length)];
          s = server.hide(e.id);
          hiddenAt.set(e.id, server.v);
        }
        if (s) {
          server.stamp?.(s, { fromCache: false });
          given = Math.max(given, s.removedAt);
        }
        // Answer some outstanding list requests, sometimes with a stale copy.
        for (const req of server.lists.splice(0)) {
          if (rnd() < 0.3) {
            server.lists.push(req); // still in flight
            continue;
          }
          const w = req.v + Math.floor(rnd() * (server.v - req.v + 1));
          const ans = server.history.get(Math.min(w, server.v)) as ListAnswer;
          given = Math.max(given, ans.removedAt);
          req.resolve(ans);
        }
        const dom = await render(Math.floor(rnd() * 4000));
        for (const [id, R] of hiddenAt) {
          if (R <= given) {
            expect(
              dom,
              `seed ${seed} step ${step}: ${id} hidden at ${R}`,
            ).not.toContain(`TEXT-${id}-END`);
            expect(
              dom,
              `seed ${seed} step ${step}: ${id} hidden at ${R}`,
            ).not.toContain(`NAME-${id}-END`);
          }
        }
      }
    },
  );
});

type PreshowPage = {
  $text: { set(s: string): void };
  $name: { set(s: string): void };
  send(): Promise<void>;
};

const scheduled = (
  preShow: PreShowFields = {},
): Partial<LiveAnswer> & { preShow: PreShowFields } => ({
  state: 'scheduled',
  header: {
    code: 'k7f2xm',
    title: 'Test show',
    start: new Date(Date.now() + 2 * 86_400_000 + 3_723_000).toISOString(),
  },
  preShow: {
    description: 'AGENDA LINE ONE\nAGENDA LINE TWO',
    people: [
      { name: 'Host Person', role: 'host' },
      {
        name: 'Guest Speaker',
        role: 'speaker',
        pictureURL: 'https://example.invalid/p.png',
      },
    ],
    ...preShow,
  },
});

describe('AudiencePageComponent: before the show', () => {
  it('shows date, countdown, agenda, people and the calendar file, and no Subscribe', async () => {
    user.next(undefined);
    server.liveExtra = scheduled();
    const { fixture, render } = await mount();
    const dom = await render(1000);
    expect(dom).toContain('When');
    expect(dom).toContain('Starts in');
    expect(dom).toMatch(/2 days 01:02:0\d/);
    expect(dom).toContain('AGENDA LINE ONE');
    expect(dom).toContain('Host Person');
    expect(dom).toContain('Speaker');
    expect(dom).not.toContain('Subscribe');
    expect(dom).not.toContain('people subscribed');
    const el = fixture.nativeElement as HTMLElement;
    const ics = el.querySelector('ion-item[download]') as HTMLElement | null;
    expect(ics?.getAttribute('download')).toBe('qnastage-k7f2xm.ics');
    expect(el.querySelector('img')?.getAttribute('alt')).toBe('Guest Speaker');
    // Ask and vote are open in advance, signed out too.
    expect(el.querySelector('ion-textarea')).not.toBeNull();
    expect(dom).toContain('Sign in and send');
  });

  it('a typed draft survives a sign-in from the header too, without sending', async () => {
    user.next(undefined);
    server.liveExtra = scheduled();
    const first = await mount();
    const fixture = first.fixture;
    let render = first.render;
    await render(10);
    const c = fixture.componentInstance as unknown as PreshowPage & {
      onText(e: Event): void;
    };
    c.onText(new CustomEvent('ionInput', { detail: { value: 'TYPED ONLY' } }));
    fixture.destroy();
    user.next('u1');
    ({ render } = await mount());
    await render(50);
    expect(server.submits).toHaveLength(0);
    // Kept, and now the signed-in viewer's own (round 3, item 2).
    expect(drafts.draft('k7f2xm', 'u1')?.text).toBe('TYPED ONLY');
  });

  it('anonymous questions on: a signed-out visitor sends without sign-in', async () => {
    user.next(undefined);
    server.liveExtra = scheduled({ anonymousQuestions: true });
    const { fixture, render } = await mount();
    await render(10);
    const c = fixture.componentInstance as unknown as PreshowPage;
    c.$text.set('ANON Q');
    c.$name.set('Anon');
    await c.send();
    expect(server.submits).toHaveLength(1);
    expect(await render()).toContain('Send question');
  });

  it('planning: a private preview with no date, no Subscribe and no advance questions', async () => {
    server.liveExtra = {
      state: 'planning',
      header: { code: 'k7f2xm', title: 'Test show' },
      preShow: { preview: true },
    };
    const { fixture, render } = await mount();
    const dom = await render(10);
    expect(dom).toContain('Preview. Only the host, organisers and moderators');
    expect(dom).toContain('Date not set yet');
    expect(dom).not.toContain('Subscribe');
    expect(dom).toContain('Questions open when the show is published');
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('ion-textarea'),
    ).toBeNull();
  });

  it('cancelled: says so, with no composer, no Subscribe and no own waiting questions', async () => {
    server.mineStatus = 'pending';
    server.mineText = 'MY PENDING';
    server.liveExtra = { state: 'cancelled', submissions: 'closed' };
    const { fixture, render } = await mount();
    const dom = await render(10);
    expect(dom).toContain('This show was cancelled');
    expect(dom).not.toContain('MY PENDING');
    expect(dom).not.toContain('Get one reminder');
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('ion-textarea'),
    ).toBeNull();
  });

  it('scheduled past its start: says it is starting soon', async () => {
    server.liveExtra = scheduled();
    (server.liveExtra.header as { start: string }).start = new Date(
      Date.now() - 60_000,
    ).toISOString();
    const { render } = await mount();
    expect(await render(10)).toContain('Starting soon');
  });
});

describe('N1: a signed-out visitor types and signs in at Submit', () => {
  it('an explicit sign-out clears the kept question: the next visitor neither sees nor sends it (review #6 m3)', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    // A question kept from a sign-in that did not come back to this page.
    drafts.saveDraft('k7f2xm', {
      text: 'LEFT BEHIND',
      name: 'Guest',
      pressedSend: true,
    });
    user.next(undefined); // sign-out
    await render(10);
    expect(drafts.draft('k7f2xm')).toBeUndefined();
    expect(
      (fixture.componentInstance as unknown as { $text(): string }).$text(),
    ).toBe('');
    user.next('u2'); // the next visitor signs in
    const dom = await render(50);
    expect(server.submits).toHaveLength(0);
    expect(dom).not.toContain('LEFT BEHIND');
  });

  it('says so when the question cannot be kept for the sign-in, and stays on the page (review #6 m4)', async () => {
    TestBed.overrideProvider(QNASTAGE_TAB_DRAFTS, {
      useValue: new TabDraftStore({
        getItem: () => null,
        setItem: () => {
          throw new Error('blocked');
        },
        removeItem: () => undefined,
      }),
    });
    user.next(undefined);
    const { fixture, render } = await mount();
    answerList();
    await render();
    const nav = vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);
    const c = fixture.componentInstance as unknown as Page;
    c.$text.set('NOT KEPT');
    c.$name.set('Guest');
    await c.send();
    const dom = await render();
    expect(nav).not.toHaveBeenCalled();
    expect(dom).toContain('This browser cannot keep your question');
    // The typed question is still in the composer.
    expect(
      (fixture.componentInstance as unknown as { $text(): string }).$text(),
    ).toBe('NOT KEPT');
    expect(server.submits).toHaveLength(0);
  });
});

describe('N2: refusals by code, Retry-After honoured', () => {
  it('shows the text for the refusal code, not the "unknown outcome" text or the server message', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    vi.spyOn(
      TestBed.inject(QNASTAGE_AUDIENCE_SOURCE),
      'submitQuestion',
    ).mockRejectedValueOnce(refusal(409, 'too_many_waiting'));
    const c = fixture.componentInstance as unknown as Page;
    c.$text.set('Q');
    c.$name.set('N');
    await c.send();
    const dom = await render();
    expect(dom).toContain('You already have 3 questions waiting');
    expect(dom).not.toContain('it will not be posted twice');
    expect(dom).not.toContain('server wording');
  });

  it('repeats too_fast after the server Retry-After, with the same request ID', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const spy = vi
      .spyOn(TestBed.inject(QNASTAGE_AUDIENCE_SOURCE), 'submitQuestion')
      .mockRejectedValueOnce(refusal(503, 'try_again', '2'));
    const c = fixture.componentInstance as unknown as Page;
    c.$text.set('Q');
    c.$name.set('N');
    const sending = c.send();
    await vi.advanceTimersByTimeAsync(1999);
    expect(spy).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    await sending;
    expect(spy).toHaveBeenCalledTimes(2);
    expect(spy.mock.calls[1][0].requestID).toBe(spy.mock.calls[0][0].requestID);
    expect(await render()).toContain('Sent.');
  });

  it('a vote refusal shows its code text', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    vi.spyOn(
      TestBed.inject(QNASTAGE_AUDIENCE_SOURCE),
      'vote',
    ).mockRejectedValueOnce(refusal(409, 'not_votable'));
    const c = fixture.componentInstance as unknown as {
      vote(r: { id: string }): Promise<void>;
    };
    await c.vote({ id: 'q1' });
    expect(await render()).toContain('This question is not open for votes.');
  });
});

describe('N3: withdraw', () => {
  it.each(['withdrawn'] as const)(
    'withdraws a waiting question; the server answers %s and the row reads "Withdrawn" without text',
    async (answer) => {
      server.withdrawAnswer = answer;
      const { fixture, render } = await mount();
      answerList();
      await render();
      const c = fixture.componentInstance as unknown as Page;
      c.$text.set('WAITING TEXT');
      c.$name.set('N');
      await c.send();
      let dom = await render(10);
      expect(dom).toContain('WAITING TEXT');
      expect(dom).toContain('Withdraw');
      const row = c.$mine()[0];
      c.askWithdraw(row.id);
      dom = await render();
      expect(dom).toContain('Withdraw this question?');
      await c.withdraw(row);
      expect(server.withdrawals).toEqual([
        { code: 'k7f2xm', questionID: 'mine' },
      ]);
      dom = await render(10);
      expect(dom).not.toContain('WAITING TEXT');
      expect(dom).toContain('Withdrawn');
      expect(dom).not.toContain('Not picked for this show');
      expect(c.$mine()[0].withdrawable).toBe(false);
    },
  );

  it('a question a moderator declined (rejected) reads "Not picked for this show", never "Withdrawn"', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as Page;
    c.$text.set('DECLINED TEXT');
    c.$name.set('N');
    await c.send();
    expect(await render(10)).toContain('DECLINED TEXT');
    server.mineStatus = 'rejected';
    // The board moves (any approval): "your questions" is read again.
    server.stamp?.(server.approve('x1', 'T', 'N'), { fromCache: false });
    const dom = await render(3100);
    expect(dom).toContain('Not picked for this show');
    expect(dom).not.toContain('Withdrawn');
    expect(dom).not.toContain('DECLINED TEXT');
  });

  it('a withdrawal refusal shows its code text', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as Page;
    c.$text.set('Q');
    c.$name.set('N');
    await c.send();
    await render(10);
    vi.spyOn(
      TestBed.inject(QNASTAGE_AUDIENCE_SOURCE),
      'withdrawQuestion',
    ).mockRejectedValueOnce(refusal(404, 'question_not_found'));
    await c.withdraw(c.$mine()[0]);
    expect(await render()).toContain('This question is no longer in the show.');
  });
});

describe('"Your questions" after a hide', () => {
  it('a read asked for while one is in flight follows at once, not 30 s later', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as Page;
    c.$text.set('Q');
    c.$name.set('N');
    await c.send();
    await render(10);
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    const real = src.myQuestions.bind(src);
    let release: () => void = () => undefined;
    const slow = vi.spyOn(src, 'myQuestions').mockImplementationOnce(
      (code) =>
        new Promise((resolve) => {
          release = () => resolve(real(code));
        }),
    );
    // The board moves: a read is due in 3 s; it hangs.
    server.stamp?.(server.approve('x1', 'T', 'N'), { fromCache: false });
    await render(3000);
    expect(slow).toHaveBeenCalledTimes(1);
    // The question is hidden while that read hangs: a second read is asked for.
    server.mineStatus = 'hidden';
    server.stamp?.(server.hide('mine'), { fromCache: false });
    await render(3000);
    expect(slow).toHaveBeenCalledTimes(1);
    release();
    const dom = await render(100);
    expect(slow).toHaveBeenCalledTimes(2);
    expect(dom).toContain('Not picked for this show');
  });
});

describe('#12 review (Gemini): viewer isolation, kept state, accessibility', () => {
  type Review = PreshowPage & {
    onText(e: Event): void;
    $text(): string;
    $name(): string;
  };
  const typed = (c: Review, value: string) =>
    c.onText(new CustomEvent('ionInput', { detail: { value } }));

  it('1: a direct switch u1 → u2 forgets u1’s draft, name and kept question', async () => {
    server.liveExtra = scheduled();
    const { fixture, render } = await mount();
    await render(10);
    const c = fixture.componentInstance as unknown as Review;
    c.$name.set('U1 NAME');
    typed(c, 'U1 DRAFT');
    user.next('u2');
    const dom = await render(50);
    expect(c.$text()).toBe('');
    expect(c.$name()).not.toBe('U1 NAME');
    expect(drafts.draft('k7f2xm')).toBeUndefined();
    expect(server.submits).toHaveLength(0);
    expect(dom).not.toContain('U1 DRAFT');
  });

  it('2: a late "sent" for u1 does not clear u2’s composer or say "Sent."', async () => {
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    let release: () => void = () => undefined;
    vi.spyOn(src, 'submitQuestion').mockImplementationOnce(
      () => new Promise((r) => (release = () => r({ id: 'q' }))),
    );
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as Review;
    c.$text.set('U1 Q');
    c.$name.set('N');
    const sending = c.send();
    await render();
    user.next('u2');
    await render(10);
    c.$text.set('U2 TYPING');
    release();
    await sending;
    const dom = await render(10);
    expect(c.$text()).toBe('U2 TYPING');
    expect(dom).not.toContain('Sent.');
  });

  it('5: after an unknown outcome and a reload, Send reuses the same request ID', async () => {
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    const spy = vi
      .spyOn(src, 'submitQuestion')
      .mockRejectedValueOnce(new Error('lost'));
    const first = await mount();
    answerList();
    await first.render();
    const c = first.fixture.componentInstance as unknown as Review;
    c.$name.set('N');
    typed(c, 'SAME Q');
    await c.send();
    const firstID = spy.mock.calls[0][0].requestID;
    // Reload: a new injector; only the tab's storage is left.
    first.fixture.destroy();
    TestBed.resetTestingModule();
    configure();
    const again = await mount();
    answerList();
    await again.render();
    const c2 = again.fixture.componentInstance as unknown as Review;
    expect(c2.$text()).toBe('SAME Q');
    await c2.send();
    expect(server.submits.map((b) => b.requestID)).toEqual([firstID]);
  });

  it('5: an empty kept name does not overwrite the signed-in name', async () => {
    user.next(undefined);
    server.liveExtra = scheduled();
    const first = await mount();
    await first.render(10);
    const c = first.fixture.componentInstance as unknown as Review;
    c.$name.set('');
    typed(c, 'TEXT ONLY');
    expect(drafts.draft('k7f2xm')?.name).toBe('');
    first.fixture.destroy();
    user.next('u1');
    const again = await mount();
    await again.render(50);
    expect((again.fixture.componentInstance as unknown as Review).$name()).toBe(
      'Viewer',
    );
  });

  it('7: over the limit is said in words and marked invalid, not by colour only', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as Review;
    c.$text.set('a'.repeat(301));
    const dom = await render();
    const el = fixture.nativeElement as HTMLElement;
    const area = el.querySelector('ion-textarea');
    expect(area?.getAttribute('aria-invalid')).toBe('true');
    // Ionic moves a static aria-* attribute from the host to its native field.
    expect(
      el.querySelector(
        'ion-textarea[aria-describedby="ask-text-count"], ion-textarea [aria-describedby="ask-text-count"]',
      ),
    ).not.toBeNull();
    expect(el.querySelector('#ask-text-count')?.textContent).toContain(
      'Too long',
    );
    expect(dom).toContain('Too long: shorten it to 300 characters');
    c.$text.set('ok');
    await render();
    expect(area?.getAttribute('aria-invalid')).toBe('false');
  });
});

describe('#12 review round 2 (Gemini)', () => {
  type Review = PreshowPage & {
    onText(e: Event): void;
    $text(): string;
    vote(r: { id: string }): Promise<void>;
    scrollToAsk(): void;
  };
  const typed = (c: Review, value: string) =>
    c.onText(new CustomEvent('ionInput', { detail: { value } }));
  /** A reload: a new injector and page; only the tab's storage is left. */
  async function reload(
    prev: { fixture: { destroy(): void } },
    viewer: string | undefined,
  ) {
    prev.fixture.destroy();
    TestBed.resetTestingModule();
    user = new BehaviorSubject<string | undefined>(viewer);
    configure();
    const m = await mount();
    return m;
  }

  it('B1: a try_again repeat is dropped when the viewer changed during the wait (send)', async () => {
    const spy = vi
      .spyOn(TestBed.inject(QNASTAGE_AUDIENCE_SOURCE), 'submitQuestion')
      .mockRejectedValueOnce(refusal(503, 'try_again', '2'));
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as Review;
    c.$text.set('U1 Q');
    c.$name.set('N');
    const sending = c.send();
    await vi.advanceTimersByTimeAsync(500);
    user.next('u2');
    await vi.advanceTimersByTimeAsync(3000);
    await sending;
    expect(spy).toHaveBeenCalledTimes(1);
    expect(server.submits).toHaveLength(0);
  });

  it('B1: a try_again repeat is dropped when the viewer changed during the wait (vote)', async () => {
    const spy = vi
      .spyOn(TestBed.inject(QNASTAGE_AUDIENCE_SOURCE), 'vote')
      .mockRejectedValueOnce(refusal(429, 'too_fast', '1'));
    const { fixture, render } = await mount();
    answerList();
    await render();
    const voting = (fixture.componentInstance as unknown as Review).vote({
      id: 'q1',
    });
    await vi.advanceTimersByTimeAsync(200);
    user.next(undefined);
    await vi.advanceTimersByTimeAsync(2000);
    await voting;
    expect(spy).toHaveBeenCalledTimes(1);
  });

  it('B2: a signed-in draft is not shown after a reload signed out, is to its owner, and is gone for another viewer', async () => {
    let m = await mount();
    await m.render(10);
    typed(m.fixture.componentInstance as unknown as Review, 'U1 OWN DRAFT');
    // Signed out in another tab: this page never saw it; then a reload.
    m = await reload(m, undefined);
    await m.render(10);
    expect((m.fixture.componentInstance as unknown as Review).$text()).toBe('');
    m = await reload(m, 'u1');
    await m.render(10);
    expect((m.fixture.componentInstance as unknown as Review).$text()).toBe(
      'U1 OWN DRAFT',
    );
    m = await reload(m, 'u2');
    await m.render(10);
    expect((m.fixture.componentInstance as unknown as Review).$text()).toBe('');
    // A known other viewer: the draft is deleted, not just hidden (round 3, item 5).
    expect(drafts.draft('k7f2xm', 'u1')).toBeUndefined();
  });

  it('M3: anonymous questions, signed out: a reload after an unknown outcome reuses the request ID', async () => {
    user.next(undefined);
    server.liveExtra = scheduled({ anonymousQuestions: true });
    const spy = vi
      .spyOn(TestBed.inject(QNASTAGE_AUDIENCE_SOURCE), 'submitQuestion')
      .mockRejectedValueOnce(new Error('lost'));
    let m = await mount();
    await m.render(10);
    const c = m.fixture.componentInstance as unknown as Review;
    c.$name.set('Anon');
    typed(c, 'ANON SAME');
    await c.send();
    const firstID = spy.mock.calls[0][0].requestID;
    m = await reload(m, undefined);
    await m.render(10);
    const c2 = m.fixture.componentInstance as unknown as Review;
    expect(c2.$text()).toBe('ANON SAME');
    await c2.send();
    expect(server.submits.map((b) => b.requestID)).toEqual([firstID]);
  });

  it('round 1 item 8: "Ask a question" moves focus to the question field', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const el = fixture.nativeElement as HTMLElement;
    document.body.appendChild(el);
    const field = el.querySelector('#ask ion-textarea') as HTMLElement & {
      setFocus?: () => Promise<void>;
    };
    expect(field).not.toBeNull();
    field.setFocus = vi.fn(async () => undefined);
    (document.getElementById('ask') as HTMLElement).scrollIntoView = vi.fn();
    (fixture.componentInstance as unknown as Review).scrollToAsk();
    expect(field.setFocus).toHaveBeenCalledTimes(1);
    el.remove();
  });
});

describe('#14 review: <head> and landmarks', () => {
  const head = () => document.head;
  const meta = (sel: string) =>
    head().querySelector(`meta[${sel}]`)?.getAttribute('content') ?? null;

  it('an unlisted show page is noindex with no canonical link; leaving it restores the defaults', async () => {
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    src.showPage = vi.fn(async (code: string) => ({
      show: {
        code,
        slug: '2026-12-20',
        askHandle: 'alex',
        title: 'T',
        state: 'live',
        visibility: 'unlisted' as const,
      },
    }));
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    expect(meta('property="og:url"')).toBe(
      'https://askstage.tv/ask/alex/2026-12-20',
    );
    expect(meta('name="robots"')).toBe('noindex');
    expect(head().querySelector('link[rel="canonical"]')).toBeNull();
    fixture.destroy();
    expect(meta('name="robots"')).toBeNull();
    expect(document.title).toBe('AskStage.TV');
    expect(meta('name="description"')).toContain('Ask and upvote questions');
    expect(meta('property="og:title"')).toBe('AskStage.TV');
    expect(meta('property="og:description"')).toContain(
      'Ask and upvote questions',
    );
    expect(meta('property="og:url"')).toBeNull();
    expect(head().querySelector('link[rel="canonical"]')).toBeNull();
  });

  it('a public show is indexable with a canonical /ask/{handle}/{slug} link', async () => {
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    const showPage = vi.fn(async (code: string) => ({
      show: {
        code,
        slug: '2026-12-20',
        askHandle: 'alex',
        title: 'T',
        state: 'live',
        visibility: 'public' as const,
      },
    }));
    src.showPage = showPage;
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    expect(showPage).toHaveBeenCalledWith('k7f2xm');
    expect(meta('name="robots"')).toBeNull();
    expect(
      head().querySelector<HTMLLinkElement>('link[rel="canonical"]')?.href,
    ).toBe('https://askstage.tv/ask/alex/2026-12-20');
    fixture.destroy();
    expect(head().querySelector('link[rel="canonical"]')).toBeNull();
  });

  it('uses the public read for the title while the live board has not answered', async () => {
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    src.showPage = vi.fn(async (code: string) => ({
      show: {
        code,
        askHandle: 'alex',
        slug: '2026-12-20',
        title: 'Friday Q&A',
        description: 'Ask me anything.',
        state: 'live',
        visibility: 'public' as const,
      },
    }));
    vi.spyOn(src, 'board').mockReturnValue({
      live: () => new Promise<never>(() => undefined),
      list: () => new Promise<ListAnswer>(() => undefined),
      page: () => new Promise<PageAnswer>(() => undefined),
    });
    const { fixture, render } = await mount();
    await render(10);
    expect(document.title).toBe('Friday Q&A · AskStage.TV');
    expect(meta('name="description"')).toBe('Live now. Ask me anything.');
    expect(meta('name="robots"')).toBeNull();
    fixture.destroy();
  });

  it('keeps the head the edge rendered while the public read is pending, and an in-app move is noindex at once', async () => {
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    const reads: Record<string, (v: 'public' | 'unlisted') => void> = {};
    src.showPage = vi.fn(
      (code: string) =>
        new Promise<PublicShowAnswer>((resolve) => {
          reads[code] = (visibility) =>
            resolve({
              show: {
                code,
                askHandle: 'alex',
                slug: '2026-12-20',
                title: 'T ' + code,
                state: 'live',
                visibility,
              },
            });
        }),
    );
    const link = document.createElement('link');
    link.rel = 'canonical';
    link.href = 'https://askstage.tv/show/k7f2xm';
    head().appendChild(link);
    document.title = 'Edge title · AskStage.TV';
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    // The first code's read is pending: the edge's head stands.
    expect(document.title).toBe('Edge title · AskStage.TV');
    expect(
      head().querySelector<HTMLLinkElement>('link[rel="canonical"]')?.href,
    ).toBe(link.href);
    expect(meta('name="robots"')).toBeNull();
    reads['k7f2xm']('public');
    await render(10);
    expect(meta('name="robots"')).toBeNull();
    // An in-app move: noindex and no canonical until the new code is read.
    fixture.componentRef.setInput('code', 'bcdfgh');
    await render(10);
    expect(meta('name="robots"')).toBe('noindex');
    expect(head().querySelector('link[rel="canonical"]')).toBeNull();
    reads['bcdfgh']('public');
    await render(10);
    expect(meta('name="robots"')).toBeNull();
    // Back to the first show: the edge's head is gone, so noindex until read.
    fixture.componentRef.setInput('code', 'k7f2xm');
    await render(10);
    expect(meta('name="robots"')).toBe('noindex');
    expect(head().querySelector('link[rel="canonical"]')).toBeNull();
    fixture.destroy();
  });

  it('keeps the show agenda once the live board answers (header.description)', async () => {
    server.liveExtra = {
      header: {
        code: 'k7f2xm',
        title: 'Test show',
        description: 'The agenda.',
      },
    };
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    src.showPage = vi.fn(async (code: string) => ({
      show: {
        code,
        title: 'Test show',
        description: 'Public read.',
        state: 'live',
        visibility: 'public' as const,
      },
    }));
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    expect(meta('name="description"')).toBe('Live now. The agenda.');
    fixture.destroy();
  });

  it('stays noindex when public_page/{code} cannot be read', async () => {
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    src.showPage = vi.fn(async () => Promise.reject({ status: 0 }));
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    expect(meta('name="robots"')).toBe('noindex');
    expect(head().querySelector('link[rel="canonical"]')).toBeNull();
    fixture.destroy();
  });

  it.each([undefined, '/app'])(
    'renders the error recovery home link for %s',
    async (home) => {
      if (home) TestBed.overrideProvider(QNASTAGE_APP_HOME, { useValue: home });
      const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
      vi.spyOn(src, 'board').mockReturnValue({
        live: () => Promise.reject({ status: 404 }),
        list: () => new Promise<ListAnswer>(() => undefined),
        page: () => new Promise<PageAnswer>(() => undefined),
      });
      const { fixture, render } = await mount();
      await render(100);
      const recovery = [
        ...(fixture.nativeElement as HTMLElement).querySelectorAll(
          'ion-button',
        ),
      ].find((button) => button.textContent?.includes('Browse shows'));
      expect(recovery?.getAttribute('href')).toBe(home ?? '/');
      fixture.destroy();
    },
  );

  it('an unknown code gets noindex and no canonical link', async () => {
    const src = TestBed.inject(QNASTAGE_AUDIENCE_SOURCE);
    vi.spyOn(src, 'board').mockReturnValue({
      live: () => Promise.reject({ status: 404 }),
      list: () => new Promise<ListAnswer>(() => undefined),
      page: () => new Promise<PageAnswer>(() => undefined),
    });
    const { fixture, render } = await mount();
    await render(100);
    expect(meta('name="robots"')).toBe('noindex');
    expect(head().querySelector('link[rel="canonical"]')).toBeNull();
    fixture.destroy();
  });

  it('the show header is a labelled section, not a second banner landmark', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('header')).toBeNull();
    expect(el.querySelector('section.show')?.getAttribute('aria-label')).toBe(
      'Show',
    );
  });
});

describe('#12 review round 3 (Gemini)', () => {
  type Review = PreshowPage & {
    onText(e: Event): void;
    $text(): string;
    withdraw(q: { id: string; withdrawable: boolean }): Promise<void>;
    $mine(): { id: string; withdrawable: boolean }[];
  };
  const typed = (c: Review, value: string) =>
    c.onText(new CustomEvent('ionInput', { detail: { value } }));

  it('1: a withdraw refusal for u1 is not shown to u2', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as Review;
    c.$text.set('Q');
    c.$name.set('N');
    await c.send();
    await render(10);
    let fail: (e: unknown) => void = () => undefined;
    vi.spyOn(
      TestBed.inject(QNASTAGE_AUDIENCE_SOURCE),
      'withdrawQuestion',
    ).mockImplementationOnce(() => new Promise((_r, rej) => (fail = rej)));
    const w = c.withdraw(c.$mine()[0]);
    user.next('u2');
    await render(10);
    fail(refusal(404, 'question_not_found'));
    await w;
    expect(await render()).not.toContain(
      'This question is no longer in the show.',
    );
  });

  it('2: a draft typed signed out becomes the signed-in viewer’s own', async () => {
    user.next(undefined);
    server.liveExtra = scheduled();
    const { fixture, render } = await mount();
    await render(10);
    typed(fixture.componentInstance as unknown as Review, 'MINE NOW');
    expect(drafts.draft('k7f2xm')?.uid).toBeUndefined();
    user.next('u1'); // signed in from the header
    await render(10);
    expect(drafts.draft('k7f2xm', 'u1')).toMatchObject({
      text: 'MINE NOW',
      uid: 'u1',
    });
    // …so it is no longer anyone's to pick up.
    expect(drafts.draft('k7f2xm')).toBeUndefined();
  });
});

describe('#12 round 5: after a sign-in the draft is kept and one tap sends it', () => {
  type Review = PreshowPage & {
    onText(e: Event): void;
    $text(): string;
  };
  const typed = (c: Review, value: string) =>
    c.onText(new CustomEvent('ionInput', { detail: { value } }));
  async function reload(
    prev: { fixture: { destroy(): void } },
    viewer: string | undefined,
  ) {
    prev.fixture.destroy();
    TestBed.resetTestingModule();
    user = new BehaviorSubject<string | undefined>(viewer);
    configure();
    return mount();
  }
  const focused = () =>
    vi
      .spyOn(HTMLElement.prototype, 'focus')
      .mockImplementation(() => undefined);

  it('Send signed out → sign-in → back: the draft is there, nothing is sent, focus is on Send; one tap makes one question', async () => {
    user.next(undefined);
    const nav = vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);
    let m = await mount();
    answerList();
    await m.render();
    const c = m.fixture.componentInstance as unknown as Review;
    c.$name.set('Guest');
    typed(c, 'KEPT FOR ONE TAP');
    await c.send();
    expect(nav).toHaveBeenCalledTimes(1);
    expect(server.submits).toHaveLength(0);
    const focus = focused();
    m = await reload(m, 'u1'); // the redirect sign-in reloads the page
    answerList();
    const dom = await m.render(50);
    const c2 = m.fixture.componentInstance as unknown as Review;
    expect(server.submits).toHaveLength(0);
    expect(c2.$text()).toBe('KEPT FOR ONE TAP');
    expect(dom).toContain("You're signed in. Tap Send to post your question.");
    const hint = [
      ...(m.fixture.nativeElement as HTMLElement).querySelectorAll(
        '[role="status"]',
      ),
    ].find((e) => e.textContent?.includes('Tap Send'));
    expect(hint?.getAttribute('aria-live')).toBe('polite');
    expect(
      focus.mock.contexts.some((el) =>
        (el as HTMLElement).classList?.contains('send-button'),
      ),
    ).toBe(true);
    focus.mockRestore();
    await c2.send();
    await c2.send(); // a second tap after "Sent." posts nothing new
    expect(server.submits).toHaveLength(1);
    expect(server.submits[0]).toMatchObject({ text: 'KEPT FOR ONE TAP' });
    expect(await m.render(10)).not.toContain('Tap Send to post');
  });

  it('A abandons, B signs in: A’s own signed-in draft is not shown; a signed-out draft is shown but never sent', async () => {
    // A, signed in, types and leaves without signing out (shared device).
    let m = await mount();
    await m.render(10);
    typed(m.fixture.componentInstance as unknown as Review, 'A SIGNED IN');
    m = await reload(m, 'u2');
    answerList();
    await m.render(50);
    expect((m.fixture.componentInstance as unknown as Review).$text()).toBe('');
    // A, signed out, types and presses Send, then walks away; B signs in.
    m = await reload(m, undefined);
    answerList();
    await m.render();
    vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const c = m.fixture.componentInstance as unknown as Review;
    c.$name.set('A');
    typed(c, 'A SIGNED OUT');
    await c.send();
    m = await reload(m, 'u2');
    answerList();
    await m.render(50);
    expect((m.fixture.componentInstance as unknown as Review).$text()).toBe(
      'A SIGNED OUT',
    );
    expect(server.submits).toHaveLength(0);
  });

  it('a /login?redirect link to the show triggers nothing', async () => {
    user.next(undefined);
    vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    let m = await mount();
    answerList();
    await m.render();
    const c = m.fixture.componentInstance as unknown as Review;
    c.$name.set('N');
    typed(c, 'TYPED, NOT SENT');
    await c.send();
    // Arriving signed in from any login link, e.g. /login?redirect=/k7f2xm.
    m = await reload(m, 'u1');
    answerList();
    await m.render(50);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(server.submits).toHaveLength(0);
  });
});

describe('#12 round 5 minors (folded into #14)', () => {
  type Review = PreshowPage & {
    $text(): string;
    $mine(): { id: string; withdrawable: boolean }[];
    withdraw(q: { id: string; withdrawable: boolean }): Promise<void>;
  };

  it('B1: a try_again repeat is dropped when the viewer changed during the wait (withdraw)', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as Review;
    c.$text.set('Q');
    c.$name.set('N');
    await c.send();
    await render(10);
    const spy = vi
      .spyOn(TestBed.inject(QNASTAGE_AUDIENCE_SOURCE), 'withdrawQuestion')
      .mockRejectedValueOnce(refusal(503, 'try_again', '2'));
    const w = c.withdraw(c.$mine()[0]);
    await vi.advanceTimersByTimeAsync(500);
    user.next('u2');
    await vi.advanceTimersByTimeAsync(3000);
    await w;
    expect(spy).toHaveBeenCalledTimes(1);
    expect(server.withdrawals).toHaveLength(0);
  });
});

describe('D22: report links', () => {
  const links = (el: HTMLElement, id: string) =>
    Array.from(el.querySelectorAll(`[data-testid="${id}"]`)).map((a) =>
      a.getAttribute('href'),
    );

  it('puts a report link on the show page and on every question when an inbox is set', async () => {
    TestBed.configureTestingModule({
      providers: [
        { provide: QNASTAGE_SUPPORT_EMAIL, useValue: 'help@example.test' },
      ],
    });
    server.approve('q1', 'First question', 'Ann');
    server.approve('q2', 'Second question', 'Bo');
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    const el = fixture.nativeElement as HTMLElement;
    expect(links(el, 'report-show')).toEqual([
      'mailto:help@example.test?subject=Report%3A%20show%20k7f2xm',
    ]);
    expect(links(el, 'report-question').sort()).toEqual([
      'mailto:help@example.test?subject=Report%3A%20question%20q1%20on%20show%20k7f2xm',
      'mailto:help@example.test?subject=Report%3A%20question%20q2%20on%20show%20k7f2xm',
    ]);
    expect(el.textContent).not.toMatch(/\bspace\b/i);
  });

  it('shows no report link while no inbox is configured (off by default)', async () => {
    server.approve('q1', 'First question', 'Ann');
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    const el = fixture.nativeElement as HTMLElement;
    expect(el.textContent).toContain('First question');
    expect(el.querySelector('.report')).toBeNull();
  });
});

describe('caller follow-up tab memory', () => {
  it.each([
    { callerTurnEnded: true, ownOnAir: false },
    { callerTurnEnded: true, ownOnAir: false, canTransfer: true },
    { invitation: { roomID: 'room1', name: 'Maple' } },
  ])(
    'restores the signed caller’s closing without tab memory: %o',
    async (proof) => {
      const status = vi.fn().mockResolvedValue({
        stageVersion: 1,
        placementVersion: 0,
        onAir: [],
        rooms: [],
        ...proof,
        liveFollowUp: true,
        thankYouMessage: 'Thank you for sharing.',
      });
      TestBed.overrideProvider(FollowUpSource, { useValue: { status } });
      const { fixture, render } = await mount();
      answerList();
      expect(await render(20)).toContain('Thank you for sharing.');
      const page = fixture.nativeElement as HTMLElement;
      expect(page.textContent?.includes('It opens below, on')).toBe(
        'invitation' in proof,
      );
      // The room opens on this page (A2): never a link to another address.
      const links = Array.from(page.querySelectorAll('a')).map((a) =>
        a.getAttribute('href'),
      );
      expect(links.some((h) => h?.includes('follow-up'))).toBe(false);
      expect(!!page.querySelector('[data-test="follow-up-embed"]')).toBe(
        'canTransfer' in proof || 'invitation' in proof,
      );
      status.mockResolvedValue({
        ownOnAir: false,
        thankYouMessage: 'Private text',
      });
      user.next('unrelated-viewer');
      await render();
      expect(page.querySelector('qnastage-caller-follow-up')).toBeNull();
      expect(page.textContent).not.toContain('Thank you for sharing.');
      expect(page.textContent).not.toContain('Private text');
      const readCount = status.mock.calls.length;
      await render(20000);
      expect(status.mock.calls).toHaveLength(readCount);
    },
  );

  it('migrates only the matching user/show marker and never mounts a caller panel for another visitor', async () => {
    const status = vi
      .fn()
      .mockResolvedValue({ ownOnAir: true, thankYouMessage: '' });
    TestBed.overrideProvider(FollowUpSource, { useValue: { status } });
    const digest = vi.fn(
      async (_algorithm: string, bytes: Uint8Array) =>
        new Uint8Array(32).fill(
          new TextDecoder().decode(bytes).includes('"u1"') ? 3 : 4,
        ).buffer,
    );
    const native = globalThis.crypto;
    vi.stubGlobal('crypto', {
      subtle: { digest },
      randomUUID: () => native.randomUUID(),
    });
    try {
      const legacy = 'qnastage.turn.' + JSON.stringify(['u1', 'k7f2xm']);
      sessionStorage.setItem(legacy, '1');
      const { fixture, render } = await mount();
      const ui = fixture.componentInstance;
      expect(digest.mock.calls[0][0]).toBe('SHA-256');
      expect(new TextDecoder().decode(digest.mock.calls[0][1])).toBe(
        JSON.stringify(['u1', 'k7f2xm']),
      );
      expect(ui['$followUpScopes']()).toHaveLength(1);
      expect(sessionStorage.getItem(legacy)).toBeNull();
      expect(sessionStorage.getItem('qnastage.turn.' + '03'.repeat(32))).toBe(
        '1',
      );
      user.next('u2');
      await render();
      expect(ui['$followUpScopes']()).toEqual([]);
      expect(
        sessionStorage.getItem('qnastage.turn.' + '04'.repeat(32)),
      ).toBeNull();
      ui['rememberTurn']('own-question');
      await render();
      expect(sessionStorage.getItem('qnastage.turn.' + '04'.repeat(32))).toBe(
        '1',
      );
      expect(
        Object.keys(sessionStorage).some(
          (k) => k.includes('u2') || k.includes('k7f2xm'),
        ),
      ).toBe(false);
      ui.ionViewWillLeave();
      await render();
      expect(ui['$followUpScopes']()).toEqual([]);
      user.next(undefined);
      ui.ionViewWillEnter();
      await render();
      expect(ui['$followUpScopes']()).toEqual([]);
    } finally {
      vi.unstubAllGlobals();
    }
  });
});
