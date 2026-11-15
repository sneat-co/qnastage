// An in-memory show for local preview and screenshots, used only on
// localhost with ?demo in the address (e.g. http://localhost:4341/k7f2xm?demo).
// It answers in the board answer shapes, so the real page logic (BoardSync,
// P0–P6) runs on it. It is a STUB for the board routes and the two write
// endpoints that slice 2 wires; it stores nothing.
//
// ?demo=live (default) | empty | scheduled | presubs (scheduled, 4 subscribers)
//       | planning | cancelled | paused | ended | notfound | hiding
// &as=member: a signed-in viewer (no real sign-in; for the composer's screens)

import type { Provider } from '@angular/core';
import { of } from 'rxjs';
import {
  ASKSTAGE_AUDIENCE_SOURCE,
  ASKSTAGE_AUDIENCE_VIEWER,
  type AudienceSource,
  type BoardEntry,
  type ListAnswer,
  type LiveAnswer,
  ASKSTAGE_PRESHOW_SOURCE,
  type MyQuestion,
  type MyQuestionsAnswer,
  type MyQuestionStatus,
  type PageAnswer,
  type SubscriptionAnswer,
  type ShowState,
  type Submissions,
} from '@sneat/extension-askstage';

const QUESTIONS: [string, string][] = [
  ['How do you plan a week of dinners for under €40?', 'Viewer 1'],
  ['What’s one pantry staple you’d never skip?', 'Viewer 2'],
  ['Can you freeze cooked rice safely?', 'Viewer 3'],
  ['Best knife for a beginner under €30?', 'Viewer 4'],
  ['How do you keep herbs fresh for more than a few days?', 'Viewer 5'],
  ['A vegetarian protein that isn’t tofu?', 'Viewer 6'],
  ['What was the first dish you cooked on this channel?', 'Viewer 7'],
  ['Cast iron or non-stick for a first pan?', 'Viewer 8'],
];

export class DemoAudienceSource implements AudienceSource {
  private v = 7;
  private removedAt = 0;
  private entries: BoardEntry[];
  private statusOf: Record<string, string> = {};
  private readonly counts: Record<string, number> = {};
  private current?: string;
  private state: ShowState = 'live';
  private submissions: Submissions = 'open';
  private seq = 0;
  /** Fixed when the demo starts, so the countdown runs. */
  private readonly startAt = Date.now();
  private stale = false;

  constructor(private readonly scenario: string) {
    this.entries =
      scenario === 'empty'
        ? []
        : QUESTIONS.map(([text, name], i) => ({
            id: `q${i + 1}`,
            n: i + 1,
            text,
            name,
          }));
    const votes = [128, 86, 64, 41, 37, 22, 58, 49];
    this.entries.forEach((e, i) => (this.counts[e.id] = votes[i]));
    if (this.entries.length) {
      this.current = 'q1';
      this.statusOf['q1'] = 'p';
      this.statusOf['q7'] = 'f';
      this.statusOf['q8'] = 'f';
    }
    if (scenario === 'scheduled' || scenario === 'presubs') {
      // Before the show: questions asked and approved in advance, none answered.
      this.state = 'scheduled';
      this.current = undefined;
      this.statusOf = {};
      this.entries = this.entries.slice(0, 4);
    }
    if (scenario === 'planning') {
      this.state = 'planning';
      this.current = undefined;
      this.statusOf = {};
      this.entries = [];
    }
    if (scenario === 'cancelled') {
      this.state = 'cancelled';
      this.submissions = 'closed';
      this.current = undefined;
      this.statusOf = {};
      this.entries = this.entries.slice(0, 3);
    }
    if (scenario === 'paused') this.submissions = 'paused';
    if (scenario === 'ended') {
      this.state = 'ended';
      this.submissions = 'closed';
      this.current = undefined;
      this.statusOf['q1'] = 'f';
    }
    if (scenario === 'hiding') {
      // 2 s after opening, a hide commits at version 8 (removedAt 8), but the
      // list answers stay a stale copy at version 7, so the page withholds all
      // question text (P1), drops the stale copies (P3) and keeps asking.
      setTimeout(() => {
        this.v = 8;
        this.removedAt = 8;
        this.stale = true;
      }, 2000);
    }
  }

  private labels() {
    return { v: this.v, removedAt: this.removedAt };
  }

  board() {
    const later = <T>(a: () => T) =>
      new Promise<T>((resolve, reject) =>
        setTimeout(() => {
          try {
            resolve(a());
          } catch (e) {
            reject(e);
          }
        }, 150),
      );
    return {
      live: () =>
        later<LiveAnswer>(() => {
          if (this.scenario === 'notfound') throw new Error('show not found');
          return {
            ...this.labels(),
            header: {
              code: 'k7f2xm',
              title: 'Cooking on a budget: ask me anything',
              ...(this.state === 'planning'
                ? {}
                : {
                    start: new Date(
                      this.state === 'scheduled'
                        ? this.startAt + (2 * 24 + 3) * 3_600_000 + 17 * 60_000
                        : this.startAt + 30 * 60_000,
                    ).toISOString(),
                  }),
            },
            // STUB fields (preshow-source.ts): agenda, host and speakers, subscribers.
            preShow: {
              description:
                'A live hour on cooking well for less.\n\n1. A week of dinners for under €40\n2. Pantry staples worth buying\n3. Your questions, by votes',
              people: [
                { name: 'Demo host', role: 'host' },
                { name: 'Guest speaker', role: 'speaker' },
              ],
              subscribers: this.scenario === 'presubs' ? 4 : 128,
              hideSubscriberCount: false,
              anonymousQuestions: false,
              preview: this.state === 'planning',
            },
            state: this.state,
            submissions: this.submissions,
            current: this.current,
            mode: 'poll',
            stampID: 'demo',
            counts: { ...this.counts },
            asOf: new Date().toISOString(),
            pollSeconds: this.state === 'ended' ? 0 : 5,
          };
        }),
      list: (version: number) =>
        later<ListAnswer>(() => {
          if (this.v < version) return { ...this.labels(), notYet: true };
          return {
            ...(this.stale ? { v: 7, removedAt: 0 } : this.labels()),
            current: this.current,
            entries: this.entries,
            statusOf: { ...this.statusOf },
            pageChangedAt: {},
          };
        }),
      page: () =>
        later<PageAnswer>(() => ({ ...this.labels(), notFound: true })),
    };
  }

  private mine: MyQuestion[] = [];

  submitQuestion(body: { requestID: string; text: string }) {
    return new Promise<{ id: string }>((resolve) =>
      setTimeout(() => {
        // The same request ID finds the same question (T1).
        const id = `mine-${body.requestID}`;
        if (!this.mine.some((q) => q.id === id)) {
          this.mine.push({ id, status: 'pending', text: body.text });
          this.seq++;
        }
        resolve({ id });
      }, 400),
    );
  }

  private subscribed = false;

  subscription(): Promise<SubscriptionAnswer> {
    return new Promise((resolve) =>
      setTimeout(() => resolve({ subscribed: this.subscribed }), 150),
    );
  }

  subscribe(): Promise<SubscriptionAnswer> {
    return new Promise((resolve) =>
      setTimeout(() => resolve({ subscribed: (this.subscribed = true) }), 300),
    );
  }

  unsubscribe(): Promise<SubscriptionAnswer> {
    return new Promise((resolve) =>
      setTimeout(() => resolve({ subscribed: (this.subscribed = false) }), 300),
    );
  }

  myQuestions(): Promise<MyQuestionsAnswer> {
    return new Promise((resolve) =>
      setTimeout(() => resolve({ questions: [...this.mine] }), 150),
    );
  }

  vote(body: { questionID: string }) {
    return new Promise<{ voted: boolean }>((resolve) =>
      setTimeout(() => {
        this.counts[body.questionID] = (this.counts[body.questionID] ?? 0) + 1;
        resolve({ voted: true });
      }, 300),
    );
  }

  withdrawQuestion(body: { questionID: string }) {
    return new Promise<{ status: MyQuestionStatus }>((resolve) =>
      setTimeout(() => {
        // A waiting question becomes withdrawn, without text (#15).
        let status: MyQuestionStatus = 'withdrawn';
        this.mine = this.mine.map((q) => {
          if (q.id !== body.questionID) return q;
          status = q.status === 'pending' ? 'withdrawn' : q.status;
          return { id: q.id, status };
        });
        resolve({ status });
      }, 300),
    );
  }
}

/** Provides the demo source on localhost when the address has ?demo. */
export function provideDemoAudienceSourceIfAsked(
  location: Pick<Location, 'hostname' | 'search'> | undefined,
): Provider[] {
  if (!location || !['localhost', '127.0.0.1'].includes(location.hostname))
    return [];
  const demo = new URLSearchParams(location.search).get('demo');
  if (demo === null) return [];
  const source = new DemoAudienceSource(demo || 'live');
  const providers: Provider[] = [
    {
      provide: ASKSTAGE_AUDIENCE_SOURCE,
      useValue: source,
    },
    { provide: ASKSTAGE_PRESHOW_SOURCE, useValue: source },
  ];
  if (new URLSearchParams(location.search).get('as') === 'member') {
    providers.push({
      provide: ASKSTAGE_AUDIENCE_VIEWER,
      useValue: {
        signedIn: of(true),
        userID: of('demo-viewer'),
        displayName: of('Demo viewer'),
      },
    });
  }
  return providers;
}
