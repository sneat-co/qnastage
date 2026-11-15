// Component-level tests of the audience page (Claude review M4, B1): the real
// AudiencePageComponent, AudienceBoardService, BoardSync and LivePoller,
// rendered to the DOM, against a fake source. Privacy is checked on the
// rendered text: no hidden question's text OR name, in any section,
// "Your questions" included, once the page was given the hide's removedAt.

import { TestBed } from '@angular/core/testing';
import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { provideRouter, Router } from '@angular/router';
import { BehaviorSubject, map, of } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  BoardEntry,
  ListAnswer,
  LiveAnswer,
  PageAnswer,
  StampAnswer,
} from '../board/board-answers';
import { TabDraftStore } from '../preshow/preshow';
import {
  ASKSTAGE_PRESHOW_SOURCE,
  ASKSTAGE_TAB_DRAFTS,
  type PreShowFields,
  type PreShowSource,
} from '../preshow/preshow-source';
import { AudiencePageComponent } from './audience-page.component';
import {
  ASKSTAGE_AUDIENCE_SOURCE,
  ASKSTAGE_AUDIENCE_VIEWER,
  type AudienceSource,
  type MyQuestionsAnswer,
  type StampDelivery,
  type SubmitQuestionBody,
  type WithdrawBody,
} from './audience-source';
import {
  PENDING_SUBMIT_KEY,
  SIGN_IN_FOR_KEY,
  SIGN_IN_FOR_MAX_MS,
} from './pending-submit';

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
  subscribed = false;
  readonly subscribeCalls: { on: boolean; requestID: string }[] = [];

  preShowSource(): PreShowSource {
    return {
      subscription: async () => ({ subscribed: this.subscribed }),
      subscribe: async (_code, requestID) => {
        this.subscribeCalls.push({ on: true, requestID });
        return { subscribed: (this.subscribed = true) };
      },
      unsubscribe: async (_code, requestID) => {
        this.subscribeCalls.push({ on: false, requestID });
        return { subscribed: (this.subscribed = false) };
      },
    };
  }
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
      { provide: ASKSTAGE_AUDIENCE_SOURCE, useValue: source },
      { provide: ASKSTAGE_PRESHOW_SOURCE, useValue: server.preShowSource() },
      { provide: ASKSTAGE_TAB_DRAFTS, useValue: drafts },
      {
        provide: ASKSTAGE_AUDIENCE_VIEWER,
        useValue: {
          signedIn: user.pipe(map((u) => !!u)),
          userID: user,
          displayName: of('Viewer'),
        },
      },
    ],
  });
}

beforeEach(() => {
  vi.useFakeTimers();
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

/** Answers the newest list request with the server's current list. */
function answerList() {
  const req = server.lists[server.lists.length - 1];
  req.resolve(server.history.get(server.v) as ListAnswer);
}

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
    const src = TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE);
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
    const src = TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE);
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
  subscribeTap(): void;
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
    subscribers: 128,
    ...preShow,
  },
});

describe('AudiencePageComponent: before the show', () => {
  it('shows date, countdown, agenda, people, Subscribe, the calendar file and the count (≥ 10)', async () => {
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
    expect(dom).toContain('Subscribe');
    expect(dom).toContain('128 people subscribed');
    const el = fixture.nativeElement as HTMLElement;
    const ics = el.querySelector('ion-item[download]') as HTMLElement | null;
    expect(ics?.getAttribute('download')).toBe('askstage-k7f2xm.ics');
    expect(el.querySelector('img')?.getAttribute('alt')).toBe('Guest Speaker');
    // Ask and vote are open in advance, signed out too.
    expect(el.querySelector('ion-textarea')).not.toBeNull();
    expect(dom).toContain('Sign in and send');
  });

  it('hides the count below 10 and when the host switches it off', async () => {
    server.liveExtra = scheduled({ subscribers: 9 });
    let { render } = await mount();
    expect(await render(10)).not.toContain('people subscribed');
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      imports: [AudiencePageComponent],
      providers: [
        provideRouter([]),
        { provide: ASKSTAGE_AUDIENCE_SOURCE, useValue: server.source() },
        { provide: ASKSTAGE_PRESHOW_SOURCE, useValue: server.preShowSource() },
        { provide: ASKSTAGE_TAB_DRAFTS, useValue: drafts },
        {
          provide: ASKSTAGE_AUDIENCE_VIEWER,
          useValue: {
            signedIn: of(true),
            userID: of('u1'),
            displayName: of('V'),
          },
        },
      ],
    });
    server.liveExtra = scheduled({
      subscribers: 500,
      hideSubscriberCount: true,
    });
    ({ render } = await mount());
    expect(await render(10)).not.toContain('people subscribed');
  });

  it('sign-in at submit: the draft survives the round trip and the submit continues with the SAME request ID', async () => {
    user.next(undefined);
    server.liveExtra = scheduled();
    const router = TestBed.inject(Router);
    const nav = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    const first = await mount();
    const fixture = first.fixture;
    let render = first.render;
    await render(10);
    const c = fixture.componentInstance as unknown as PreshowPage;
    c.$text.set('MY DRAFT QUESTION');
    c.$name.set('Draft Name');
    await c.send();
    expect(nav).toHaveBeenCalledTimes(1);
    expect(server.submits).toHaveLength(0);
    const kept = drafts.draft('k7f2xm');
    expect(kept).toMatchObject({
      text: 'MY DRAFT QUESTION',
      name: 'Draft Name',
    });
    expect(kept?.requestID).toMatch(/^[a-z0-9]{16}$/);

    // Back from sign-in: a new page load in the same tab, now signed in.
    fixture.destroy();
    user.next('u1');
    ({ render } = await mount());
    const dom = await render(50);
    expect(server.submits).toEqual([
      {
        code: 'k7f2xm',
        requestID: kept?.requestID,
        text: 'MY DRAFT QUESTION',
        displayName: 'Draft Name',
      },
    ]);
    expect(dom).toContain('Sent.');
    expect(drafts.draft('k7f2xm')).toBeUndefined();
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

  it('Subscribe signed out: sign in, then the subscribed state; Unsubscribe', async () => {
    user.next(undefined);
    server.liveExtra = scheduled();
    const router = TestBed.inject(Router);
    vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
    let { fixture, render } = await mount();
    await render(10);
    (fixture.componentInstance as unknown as PreshowPage).subscribeTap();
    const intent = drafts.subscribeIntent('k7f2xm');
    expect(intent?.requestID).toBeDefined();
    expect(server.subscribeCalls).toHaveLength(0);
    fixture.destroy();
    user.next('u1');
    ({ fixture, render } = await mount());
    let dom = await render(50);
    expect(server.subscribeCalls).toEqual([
      { on: true, requestID: intent?.requestID },
    ]);
    expect(dom).toContain('You are subscribed');
    expect(dom).toContain('Unsubscribe');
    expect(drafts.subscribeIntent('k7f2xm')).toBeUndefined();
    (fixture.componentInstance as unknown as PreshowPage).subscribeTap();
    dom = await render(50);
    expect(server.subscribeCalls[1].on).toBe(false);
    expect(dom).not.toContain('You are subscribed');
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
    sessionStorage.setItem(
      PENDING_SUBMIT_KEY,
      JSON.stringify({
        code: 'k7f2xm',
        requestID: 'left0000000000aa',
        text: 'LEFT BEHIND',
        displayName: 'Guest',
      }),
    );
    user.next(undefined); // sign-out
    await render(10);
    expect(sessionStorage.getItem(PENDING_SUBMIT_KEY)).toBeNull();
    expect(
      (fixture.componentInstance as unknown as { $text(): string }).$text(),
    ).toBe('');
    user.next('u2'); // the next visitor signs in
    const dom = await render(50);
    expect(server.submits).toHaveLength(0);
    expect(dom).not.toContain('LEFT BEHIND');
  });

  it('says so when the question cannot be kept for the sign-in, and stays on the page (review #6 m4)', async () => {
    user.next(undefined);
    const { fixture, render } = await mount();
    answerList();
    await render();
    const nav = vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);
    const set = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(() => {
        throw new Error('blocked');
      });
    const c = fixture.componentInstance as unknown as Page;
    c.$text.set('NOT KEPT');
    c.$name.set('Guest');
    await c.send();
    set.mockRestore();
    const dom = await render();
    expect(nav).not.toHaveBeenCalled();
    expect(dom).toContain('This browser cannot keep your question');
    // The typed question is still in the composer.
    expect(
      (fixture.componentInstance as unknown as { $text(): string }).$text(),
    ).toBe('NOT KEPT');
    expect(server.submits).toHaveLength(0);
  });

  it('keeps the draft and request ID across a sign-in that reloads the page, then sends it once', async () => {
    user.next(undefined);
    const { fixture, render } = await mount();
    answerList();
    let dom = await render();
    // The composer is there while signed out.
    expect(dom).toContain('Your question');
    expect(dom).toContain('Sign in and send');
    expect(dom).not.toContain('Sign in to ask and vote');
    const nav = vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);
    const c = fixture.componentInstance as unknown as Page;
    c.$text.set('TYPED BEFORE SIGN-IN');
    c.$name.set('Guest');
    await c.send();
    expect(server.submits).toHaveLength(0);
    expect(nav).toHaveBeenCalledTimes(1);
    expect(String(nav.mock.calls[0][0])).toContain('login');
    const kept = JSON.parse(sessionStorage.getItem(PENDING_SUBMIT_KEY) ?? '{}');
    expect(kept).toMatchObject({
      code: 'k7f2xm',
      text: 'TYPED BEFORE SIGN-IN',
      displayName: 'Guest',
    });
    expect(kept.requestID).toMatch(/^[a-z0-9]{16}$/);

    // The redirect sign-in reloads the page: a new injector, a new page,
    // nothing in memory; only the tab's sessionStorage is left.
    fixture.destroy();
    TestBed.resetTestingModule();
    user = new BehaviorSubject<string | undefined>('u1');
    configure();
    const again = await mount();
    answerList();
    dom = await again.render(10);
    expect(server.submits).toEqual([
      {
        code: 'k7f2xm',
        requestID: kept.requestID,
        text: 'TYPED BEFORE SIGN-IN',
        displayName: 'Guest',
      },
    ]);
    expect(sessionStorage.getItem(PENDING_SUBMIT_KEY)).toBeNull();
    expect(dom).toContain('Sent.');
    // Not sent twice by a later viewer event.
    await again.render(5000);
    expect(server.submits).toHaveLength(1);
  });

  it('continues the same submit with the same request ID after a sign-in without reload', async () => {
    user.next(undefined);
    const { fixture, render } = await mount();
    answerList();
    await render();
    vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const c = fixture.componentInstance as unknown as Page;
    c.$text.set('Q');
    c.$name.set('N');
    await c.send();
    const kept = JSON.parse(sessionStorage.getItem(PENDING_SUBMIT_KEY) ?? '{}');
    user.next('u1');
    const dom = await render(10);
    expect(server.submits.map((b) => b.requestID)).toEqual([kept.requestID]);
    expect(dom).toContain('Sent.');
    expect(sessionStorage.getItem(PENDING_SUBMIT_KEY)).toBeNull();
  });

  it('puts a kept draft back in the composer for a visitor still signed out, and keeps its ID', async () => {
    sessionStorage.setItem(
      PENDING_SUBMIT_KEY,
      JSON.stringify({
        code: 'k7f2xm',
        requestID: 'keptid0000000000',
        text: 'KEPT DRAFT',
        displayName: 'Guest',
      }),
    );
    user.next(undefined);
    const { fixture, render } = await mount();
    answerList();
    await render();
    const c = fixture.componentInstance as unknown as {
      $text(): string;
      send(): Promise<void>;
    };
    expect(c.$text()).toBe('KEPT DRAFT');
    expect(server.submits).toHaveLength(0);
    vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    await c.send();
    expect(
      JSON.parse(sessionStorage.getItem(PENDING_SUBMIT_KEY) ?? '{}').requestID,
    ).toBe('keptid0000000000');
  });

  it('a draft kept for another show is not sent here', async () => {
    sessionStorage.setItem(
      PENDING_SUBMIT_KEY,
      JSON.stringify({
        code: 'bcdfgh',
        requestID: 'other00000000000',
        text: 'OTHER SHOW',
        displayName: 'Guest',
      }),
    );
    const { render } = await mount();
    answerList();
    const dom = await render(10);
    expect(server.submits).toHaveLength(0);
    expect(dom).not.toContain('OTHER SHOW');
  });
});

describe('N2: refusals by code, Retry-After honoured', () => {
  it('shows the text for the refusal code, not the "unknown outcome" text or the server message', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render();
    vi.spyOn(
      TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE),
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
      .spyOn(TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE), 'submitQuestion')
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
      TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE),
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
      TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE),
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
    const src = TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE);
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

  it('1: a direct switch u1 → u2 forgets u1’s draft, name, Subscribe tap and kept question', async () => {
    server.liveExtra = scheduled();
    const { fixture, render } = await mount();
    await render(10);
    const c = fixture.componentInstance as unknown as Review;
    c.$name.set('U1 NAME');
    typed(c, 'U1 DRAFT');
    drafts.saveSubscribeIntent('k7f2xm', { requestID: 'u1sub0000000000a' });
    sessionStorage.setItem(
      PENDING_SUBMIT_KEY,
      JSON.stringify({
        code: 'k7f2xm',
        requestID: 'u1pend000000000a',
        text: 'U1 DRAFT',
        displayName: 'U1 NAME',
      }),
    );
    user.next('u2');
    const dom = await render(50);
    expect(c.$text()).toBe('');
    expect(c.$name()).not.toBe('U1 NAME');
    expect(drafts.draft('k7f2xm')).toBeUndefined();
    expect(drafts.subscribeIntent('k7f2xm')).toBeUndefined();
    expect(sessionStorage.getItem(PENDING_SUBMIT_KEY)).toBeNull();
    expect(server.submits).toHaveLength(0);
    expect(server.subscribeCalls).toHaveLength(0);
    expect(dom).not.toContain('U1 DRAFT');
  });

  it('2: a late subscription answer for u1 is not applied to u2', async () => {
    server.liveExtra = scheduled();
    const src = TestBed.inject(ASKSTAGE_PRESHOW_SOURCE);
    let release: () => void = () => undefined;
    vi.spyOn(src, 'subscription')
      .mockImplementationOnce(
        () => new Promise((r) => (release = () => r({ subscribed: true }))),
      )
      .mockImplementation(async () => ({ subscribed: false }));
    const { render } = await mount();
    await render(10);
    user.next('u2');
    await render(10);
    release();
    const dom = await render(10);
    expect(dom).not.toContain('You are subscribed');
  });

  it('2: a late "sent" for u1 does not clear u2’s composer or say "Sent."', async () => {
    const src = TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE);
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

  it('3: a Subscribe tap that cannot be kept for the sign-in says so and stays', async () => {
    TestBed.overrideProvider(ASKSTAGE_TAB_DRAFTS, {
      useValue: new TabDraftStore({
        getItem: () => null,
        setItem: () => {
          throw new Error('blocked');
        },
        removeItem: () => undefined,
      }),
    });
    user.next(undefined);
    server.liveExtra = scheduled();
    const nav = vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);
    const { fixture, render } = await mount();
    await render(10);
    (fixture.componentInstance as unknown as Review).subscribeTap();
    const dom = await render();
    expect(nav).not.toHaveBeenCalled();
    expect(dom).toContain('cannot keep your Subscribe tap');
  });

  it('5: after an unknown outcome and a reload, Send reuses the same request ID', async () => {
    const src = TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE);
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

  it('6: the Subscribe button keeps an accessible name while it is busy', async () => {
    server.liveExtra = scheduled();
    const src = TestBed.inject(ASKSTAGE_PRESHOW_SOURCE);
    vi.spyOn(src, 'subscribe').mockImplementation(
      () => new Promise(() => undefined),
    );
    const { fixture, render } = await mount();
    await render(10);
    (fixture.componentInstance as unknown as Review).subscribeTap();
    await render();
    const btn = (fixture.nativeElement as HTMLElement).querySelector(
      'ion-item.subscribe ion-button',
    );
    expect(btn?.getAttribute('aria-label')).toBe('Updating your subscription');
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
      .spyOn(TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE), 'submitQuestion')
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
      .spyOn(TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE), 'vote')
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
      .spyOn(TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE), 'submitQuestion')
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

  it('round 1 item 8: the subscription text is a polite live region', async () => {
    server.liveExtra = scheduled();
    const { fixture, render } = await mount();
    await render(10);
    const label = (fixture.nativeElement as HTMLElement).querySelector(
      'ion-item.subscribe ion-label',
    );
    expect(label?.getAttribute('role')).toBe('status');
    expect(label?.getAttribute('aria-live')).toBe('polite');
  });
});

describe('#14 review: <head> and landmarks', () => {
  const head = () => document.head;
  const meta = (sel: string) =>
    head().querySelector(`meta[${sel}]`)?.getAttribute('content') ?? null;

  it('leaving the show page restores the defaults and drops og:url and the canonical link', async () => {
    const { fixture, render } = await mount();
    answerList();
    await render(10);
    expect(meta('property="og:url"')).toBe('https://askstage.tv/k7f2xm');
    expect(head().querySelector('link[rel="canonical"]')).not.toBeNull();
    fixture.destroy();
    expect(document.title).toBe('AskStage.tv');
    expect(meta('name="description"')).toContain('Ask and upvote questions');
    expect(meta('property="og:title"')).toBe('AskStage.tv');
    expect(meta('property="og:description"')).toContain(
      'Ask and upvote questions',
    );
    expect(meta('property="og:url"')).toBeNull();
    expect(head().querySelector('link[rel="canonical"]')).toBeNull();
  });

  it('an unknown code gets noindex and no canonical link', async () => {
    const src = TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE);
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
  const nav = () =>
    vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);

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
      TestBed.inject(ASKSTAGE_AUDIENCE_SOURCE),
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

  it('3: a failed Subscribe after the sign-in leaves no tap to run again', async () => {
    user.next(undefined);
    server.liveExtra = scheduled();
    nav();
    let m = await mount();
    await m.render(10);
    (m.fixture.componentInstance as unknown as Review).subscribeTap();
    expect(drafts.subscribeIntent('k7f2xm')).toBeDefined();
    vi.spyOn(
      TestBed.inject(ASKSTAGE_PRESHOW_SOURCE),
      'subscribe',
    ).mockRejectedValue(new Error('lost'));
    m.fixture.destroy();
    user.next('u1');
    m = await mount();
    await m.render(50);
    expect(drafts.subscribeIntent('k7f2xm')).toBeUndefined();
  });

  it('4: an abandoned signed-out Submit is not sent for the next person who signs in later', async () => {
    user.next(undefined);
    nav();
    let m = await mount();
    answerList();
    await m.render();
    const c = m.fixture.componentInstance as unknown as Review;
    c.$name.set('Person A');
    typed(c, 'A LEFT THIS');
    await c.send(); // A is sent to sign in… and walks away
    await vi.advanceTimersByTimeAsync(6 * 60_000);
    m = await reload(m, 'u2'); // B signs in on the same device
    answerList();
    const dom = await m.render(50);
    expect(server.submits).toHaveLength(0);
    expect(sessionStorage.getItem(PENDING_SUBMIT_KEY)).toBeNull();
    // B sees it as a draft and may send it as a new question.
    expect(dom).not.toContain('Sent.');
    const c2 = m.fixture.componentInstance as unknown as Review;
    expect(c2.$text()).toBe('A LEFT THIS');
    await c2.send();
    expect(server.submits).toHaveLength(1);
  });

  it('4: a kept Submit not started by its own sign-in here is never sent by itself', async () => {
    sessionStorage.setItem(
      PENDING_SUBMIT_KEY,
      JSON.stringify({
        code: 'k7f2xm',
        requestID: 'nomarker00000000',
        text: 'NO MARKER',
        displayName: 'Guest',
      }),
    );
    const { render } = await mount(); // signed in as u1, no sign-in started here
    answerList();
    await render(50);
    expect(server.submits).toHaveLength(0);
  });

  it('4: an abandoned signed-out Subscribe tap is not done for the next person', async () => {
    user.next(undefined);
    server.liveExtra = scheduled();
    nav();
    let m = await mount();
    await m.render(10);
    (m.fixture.componentInstance as unknown as Review).subscribeTap();
    await vi.advanceTimersByTimeAsync(6 * 60_000);
    m = await reload(m, 'u2');
    await m.render(50);
    expect(server.subscribeCalls).toHaveLength(0);
    expect(drafts.subscribeIntent('k7f2xm')).toBeUndefined();
  });

  it('4: the Submit that started the sign-in still goes through right after it', async () => {
    user.next(undefined);
    nav();
    let m = await mount();
    answerList();
    await m.render();
    const c = m.fixture.componentInstance as unknown as Review;
    c.$name.set('N');
    typed(c, 'RIGHT AWAY');
    await c.send();
    const kept = JSON.parse(sessionStorage.getItem(PENDING_SUBMIT_KEY) ?? '{}');
    await vi.advanceTimersByTimeAsync(60_000); // a minute at the sign-in page
    m = await reload(m, 'u1');
    answerList();
    await m.render(50);
    expect(server.submits.map((b) => b.requestID)).toEqual([kept.requestID]);
  });
});

describe('#12 review round 4 (Gemini): the sign-in note', () => {
  type Review = PreshowPage & {
    onText(e: Event): void;
    $text(): string;
    signIn(): void;
    vote(r: { id: string }): Promise<void>;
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
  async function pressSendSignedOut(text: string) {
    user.next(undefined);
    vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const m = await mount();
    answerList();
    await m.render();
    const c = m.fixture.componentInstance as unknown as Review;
    c.$name.set('N');
    typed(c, text);
    await c.send();
    expect(sessionStorage.getItem(SIGN_IN_FOR_KEY)).not.toBeNull();
    return { m, c };
  }

  it('1: a sign-in from the header clears the note; the text stays a draft and is not sent', async () => {
    const { m, c } = await pressSendSignedOut('HEADER LATER');
    c.signIn();
    expect(sessionStorage.getItem(SIGN_IN_FOR_KEY)).toBeNull();
    const again = await reload(m, 'u1');
    answerList();
    await again.render(50);
    expect(server.submits).toHaveLength(0);
    expect((again.fixture.componentInstance as unknown as Review).$text()).toBe(
      'HEADER LATER',
    );
  });

  it('1: a sign-in from Vote clears the note too', async () => {
    const { c } = await pressSendSignedOut('VOTE LATER');
    await c.vote({ id: 'q1' });
    expect(sessionStorage.getItem(SIGN_IN_FOR_KEY)).toBeNull();
  });

  it('3: editing the text signed out drops the kept Submit and its note; the edit is never replaced by the old text', async () => {
    const { m, c } = await pressSendSignedOut('OLD TEXT');
    typed(c, 'NEW TEXT');
    expect(sessionStorage.getItem(PENDING_SUBMIT_KEY)).toBeNull();
    expect(sessionStorage.getItem(SIGN_IN_FOR_KEY)).toBeNull();
    const again = await reload(m, 'u1');
    answerList();
    await again.render(50);
    expect(server.submits).toHaveLength(0);
    expect((again.fixture.componentInstance as unknown as Review).$text()).toBe(
      'NEW TEXT',
    );
  });

  it('4: if the note cannot be written, the kept Submit is not left behind', async () => {
    user.next(undefined);
    const nav = vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);
    const m = await mount();
    answerList();
    await m.render();
    const real = Storage.prototype.setItem;
    const set = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(function (this: Storage, k: string, v: string) {
        if (k === SIGN_IN_FOR_KEY) throw new Error('full');
        real.call(this, k, v);
      });
    const c = m.fixture.componentInstance as unknown as Review;
    c.$name.set('N');
    typed(c, 'HALF KEPT');
    await c.send();
    set.mockRestore();
    expect(nav).not.toHaveBeenCalled();
    expect(sessionStorage.getItem(PENDING_SUBMIT_KEY)).toBeNull();
    expect(await m.render()).toContain(
      'This browser cannot keep your question',
    );
  });

  it('5: the window is 5 minutes', async () => {
    expect(SIGN_IN_FOR_MAX_MS).toBe(5 * 60_000);
    const { m } = await pressSendSignedOut('JUST IN TIME');
    await vi.advanceTimersByTimeAsync(4 * 60_000);
    const again = await reload(m, 'u1');
    answerList();
    await again.render(50);
    expect(server.submits).toHaveLength(1);
  });
});
