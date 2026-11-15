// Component-level tests of the audience page (Claude review M4, B1): the real
// AudiencePageComponent, AudienceBoardService, BoardSync and LivePoller,
// rendered to the DOM, against a fake source. Privacy is checked on the
// rendered text: no hidden question's text OR name, in any section,
// "Your questions" included, once the page was given the hide's removedAt.

import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { BehaviorSubject, of } from 'rxjs';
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
} from './audience-source';

/** A tiny server: versions, approvals, hides, and the viewer's own question. */
class Server {
  v = 0;
  removedAt = 0;
  entries: BoardEntry[] = [];
  /** list snapshots by version, for stale cached copies. */
  readonly history = new Map<number, ListAnswer>();
  mineStatus: 'none' | 'pending' | 'approved' | 'hidden' = 'none';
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
      vote: async () => ({}),
      myQuestions: async (): Promise<MyQuestionsAnswer> =>
        this.mineStatus === 'none'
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

beforeEach(() => {
  vi.useFakeTimers();
  server = new Server();
  user = new BehaviorSubject<string | undefined>('u1');
  TestBed.configureTestingModule({
    imports: [AudiencePageComponent],
    providers: [
      provideRouter([]),
      { provide: ASKSTAGE_AUDIENCE_SOURCE, useValue: server.source() },
      {
        provide: ASKSTAGE_AUDIENCE_VIEWER,
        useValue: {
          signedIn: of(true),
          userID: user,
          displayName: of('Viewer'),
        },
      },
    ],
  });
});

afterEach(() => {
  TestBed.resetTestingModule();
  vi.useRealTimers();
});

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
