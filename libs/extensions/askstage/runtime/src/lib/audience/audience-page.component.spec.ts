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
import { PENDING_SUBMIT_KEY } from './pending-submit';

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
              ? ((first = false), Promise.resolve(live))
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

describe('N1: a signed-out visitor types and signs in at Submit', () => {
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
